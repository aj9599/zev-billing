package services

import (
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"os/exec"
	"strings"
	"sync"
	"time"

	mochi "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/mochi-mqtt/server/v2/packets"
	"golang.org/x/crypto/bcrypt"
)

// Built-in MQTT broker (mochi-mqtt), managed from Settings › Verbindungen.
// Mosquitto from install.sh needs root to change its users/port, which the
// app (running as a normal user) cannot do. The built-in broker keeps its
// port and users in the app database instead.

type BrokerUser struct {
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash"`
}

type BrokerSettings struct {
	Enabled        bool         `json:"enabled"`
	Port           int          `json:"port"`
	AllowAnonymous bool         `json:"allow_anonymous"`
	Users          []BrokerUser `json:"users"`
}

type MQTTBroker struct {
	db       *sql.DB
	mu       sync.Mutex
	server   *mochi.Server
	settings BrokerSettings
	running  bool
	lastErr  string
	started  time.Time
}

func NewMQTTBroker(db *sql.DB) *MQTTBroker {
	return &MQTTBroker{db: db}
}

func (b *MQTTBroker) loadSettings() BrokerSettings {
	s := BrokerSettings{Port: 1883}
	_ = GetConnSetting(b.db, "mqtt_broker", &s)
	if s.Port <= 0 || s.Port > 65535 {
		s.Port = 1883
	}
	return s
}

// Start starts the broker if it is enabled in the settings (no-op otherwise).
func (b *MQTTBroker) Start() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.startLocked()
}

func (b *MQTTBroker) startLocked() {
	b.settings = b.loadSettings()
	if !b.settings.Enabled {
		return
	}
	srv := mochi.New(&mochi.Options{
		InlineClient: true,
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err := srv.AddHook(&brokerAuthHook{broker: b}, nil); err != nil {
		b.lastErr = err.Error()
		return
	}
	tcp := listeners.NewTCP(listeners.Config{ID: "tcp", Address: fmt.Sprintf(":%d", b.settings.Port)})
	if err := srv.AddListener(tcp); err != nil {
		b.lastErr = friendlyListenError(err, b.settings.Port)
		log.Printf("MQTT broker: cannot listen on port %d: %v", b.settings.Port, err)
		return
	}
	go func() {
		if err := srv.Serve(); err != nil {
			log.Printf("MQTT broker stopped: %v", err)
		}
	}()
	b.server = srv
	b.running = true
	b.lastErr = ""
	b.started = time.Now()
	log.Printf("✓ Built-in MQTT broker listening on port %d", b.settings.Port)
}

func friendlyListenError(err error, port int) string {
	msg := err.Error()
	if strings.Contains(msg, "address already in use") {
		return fmt.Sprintf("Port %d ist schon belegt (läuft Mosquitto?)", port)
	}
	if strings.Contains(msg, "permission denied") {
		return fmt.Sprintf("Port %d ist nicht erlaubt (Ports unter 1024 brauchen root)", port)
	}
	return msg
}

func (b *MQTTBroker) stopLocked() {
	if b.server != nil {
		_ = b.server.Close()
	}
	b.server = nil
	b.running = false
}

func (b *MQTTBroker) Stop() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stopLocked()
}

// Restart applies changed settings.
func (b *MQTTBroker) Restart() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stopLocked()
	b.lastErr = ""
	// Give the OS a moment to release the port.
	time.Sleep(300 * time.Millisecond)
	b.startLocked()
}

// Server returns the running broker (nil if not running), for the monitor.
func (b *MQTTBroker) Server() *mochi.Server {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.running {
		return nil
	}
	return b.server
}

func (b *MQTTBroker) checkLogin(remote, user, pass string) bool {
	b.mu.Lock()
	s := b.settings
	b.mu.Unlock()
	// The app's own collectors and the live view connect from the Pi itself
	// (localhost); they are always let in, with or without credentials.
	if isLoopback(remote) {
		return true
	}
	if user == "" {
		return s.AllowAnonymous
	}
	for _, u := range s.Users {
		if u.Username == user {
			return bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(pass)) == nil
		}
	}
	return false
}

func isLoopback(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type BrokerStatus struct {
	Enabled        bool     `json:"enabled"`
	Port           int      `json:"port"`
	AllowAnonymous bool     `json:"allow_anonymous"`
	Users          []string `json:"users"`
	Running        bool     `json:"running"`
	Error          string   `json:"error,omitempty"`
	Clients        int      `json:"clients"`
	ClientList     []string `json:"client_list"`
	Since          string   `json:"since,omitempty"`
	Mosquitto      struct {
		Active   bool `json:"active"`
		PortOpen bool `json:"port_1883_open"`
	} `json:"mosquitto"`
}

func (b *MQTTBroker) Status() BrokerStatus {
	b.mu.Lock()
	s := b.loadSettings()
	st := BrokerStatus{Enabled: s.Enabled, Port: s.Port, AllowAnonymous: s.AllowAnonymous, Users: []string{}, ClientList: []string{}, Running: b.running, Error: b.lastErr}
	for _, u := range s.Users {
		st.Users = append(st.Users, u.Username)
	}
	if b.running && b.server != nil {
		st.Since = b.started.Format(time.RFC3339)
		for _, cl := range b.server.Clients.GetAll() {
			if cl.Net.Inline || cl.Closed() {
				continue
			}
			st.Clients++
			id := cl.ID
			if u := string(cl.Properties.Username); u != "" {
				id += " (" + u + ")"
			}
			st.ClientList = append(st.ClientList, id+" · "+cl.Net.Remote)
		}
	}
	b.mu.Unlock()
	st.Mosquitto.Active = mosquittoActive()
	if !(b.running && s.Port == 1883) {
		if c, err := net.DialTimeout("tcp", "127.0.0.1:1883", 500*time.Millisecond); err == nil {
			st.Mosquitto.PortOpen = true
			c.Close()
		}
	}
	return st
}

func mosquittoActive() bool {
	out, err := exec.Command("systemctl", "is-active", "mosquitto").Output()
	if err != nil && len(out) == 0 {
		return false
	}
	return strings.TrimSpace(string(bytes.TrimSpace(out))) == "active"
}

// UpdateSettings changes enabled/port/anonymous and restarts the broker.
func (b *MQTTBroker) UpdateSettings(enabled bool, port int, allowAnonymous bool) error {
	if port < 1024 || port > 65535 {
		return fmt.Errorf("Port muss zwischen 1024 und 65535 liegen")
	}
	b.mu.Lock()
	s := b.loadSettings()
	s.Enabled, s.Port, s.AllowAnonymous = enabled, port, allowAnonymous
	err := SetConnSetting(b.db, "mqtt_broker", s)
	b.mu.Unlock()
	if err != nil {
		return err
	}
	b.Restart()
	return nil
}

// SetUser adds a user or changes its password.
func (b *MQTTBroker) SetUser(username, password string) error {
	username = strings.TrimSpace(username)
	if username == "" || strings.ContainsAny(username, " #+/") {
		return fmt.Errorf("ungültiger Benutzername")
	}
	if len(password) < 6 {
		return fmt.Errorf("Passwort zu kurz (mind. 6 Zeichen)")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.loadSettings()
	found := false
	for i := range s.Users {
		if s.Users[i].Username == username {
			s.Users[i].PasswordHash = string(hash)
			found = true
		}
	}
	if !found {
		s.Users = append(s.Users, BrokerUser{Username: username, PasswordHash: string(hash)})
	}
	if err := SetConnSetting(b.db, "mqtt_broker", s); err != nil {
		return err
	}
	b.settings.Users = s.Users // takes effect for new connections at once
	return nil
}

func (b *MQTTBroker) DeleteUser(username string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.loadSettings()
	kept := []BrokerUser{}
	for _, u := range s.Users {
		if u.Username != username {
			kept = append(kept, u)
		}
	}
	s.Users = kept
	if err := SetConnSetting(b.db, "mqtt_broker", s); err != nil {
		return err
	}
	b.settings.Users = kept
	return nil
}

// brokerAuthHook checks username/password on connect. All authenticated
// clients may publish and subscribe to every topic.
type brokerAuthHook struct {
	mochi.HookBase
	broker *MQTTBroker
}

func (h *brokerAuthHook) ID() string { return "zev-auth" }

func (h *brokerAuthHook) Provides(bt byte) bool {
	return bt == mochi.OnConnectAuthenticate || bt == mochi.OnACLCheck
}

func (h *brokerAuthHook) OnConnectAuthenticate(cl *mochi.Client, pk packets.Packet) bool {
	ok := h.broker.checkLogin(cl.Net.Remote, string(pk.Connect.Username), string(pk.Connect.Password))
	if !ok {
		log.Printf("MQTT broker: login refused for user %q from %s", string(pk.Connect.Username), cl.Net.Remote)
	}
	return ok
}

func (h *brokerAuthHook) OnACLCheck(cl *mochi.Client, topic string, write bool) bool {
	return true
}
