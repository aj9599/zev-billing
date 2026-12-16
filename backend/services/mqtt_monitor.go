package services

import (
	"database/sql"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	mochi "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/packets"
)

// MQTTMonitor is the live traffic view in Settings › Verbindungen › MQTT
// (like MQTT Explorer). It subscribes to "#" only while someone has the view
// open: it stops by itself 2 minutes after the last poll.

const (
	monitorMaxMessages = 300
	monitorMaxPayload  = 4096
	monitorMaxTopics   = 2000
	monitorIdleStop    = 2 * time.Minute
)

type MonitorMessage struct {
	Seq     int64  `json:"seq"`
	Time    string `json:"time"`
	Topic   string `json:"topic"`
	Payload string `json:"payload"`
	Retain  bool   `json:"retain"`
	Size    int    `json:"size"`
}

type MonitorTopic struct {
	Topic   string `json:"topic"`
	Payload string `json:"payload"`
	Count   int    `json:"count"`
	Last    string `json:"last"`
	Size    int    `json:"size"`
}

// MonitorTarget is the broker the live view connects to.
type MonitorTarget struct {
	Source   string `json:"source"` // "builtin" or "external"
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type MQTTMonitor struct {
	db     *sql.DB
	broker *MQTTBroker

	mu        sync.Mutex
	running   bool
	connected bool
	lastErr   string
	target    MonitorTarget
	client    mqtt.Client
	inlineSrv *mochi.Server
	seq       int64
	messages  []MonitorMessage
	topics    map[string]*MonitorTopic
	lastPoll  time.Time
	stopCh    chan struct{}
}

func NewMQTTMonitor(db *sql.DB, broker *MQTTBroker) *MQTTMonitor {
	return &MQTTMonitor{db: db, broker: broker, topics: map[string]*MonitorTopic{}}
}

// GetTarget returns the stored target with the password removed.
func (m *MQTTMonitor) GetTarget() (MonitorTarget, bool) {
	t := MonitorTarget{Source: "builtin", Host: "localhost", Port: 1883}
	_ = GetConnSetting(m.db, "mqtt_monitor", &t)
	hasPw := t.Password != ""
	t.Password = ""
	return t, hasPw
}

// SetTarget stores the target. An empty password keeps the stored one.
func (m *MQTTMonitor) SetTarget(t MonitorTarget) error {
	old := MonitorTarget{}
	_ = GetConnSetting(m.db, "mqtt_monitor", &old)
	if t.Password == "" {
		t.Password = old.Password
	}
	if t.Source != "external" {
		t.Source = "builtin"
	}
	if t.Port <= 0 {
		t.Port = 1883
	}
	return SetConnSetting(m.db, "mqtt_monitor", t)
}

func (m *MQTTMonitor) record(topic string, payload []byte, retain bool) {
	// The built-in broker publishes its own statistics under $SYS; they only
	// clutter the view.
	if strings.HasPrefix(topic, "$SYS") {
		return
	}
	p := payload
	if len(p) > monitorMaxPayload {
		p = p[:monitorMaxPayload]
	}
	text := string(p)
	if !utf8.ValidString(text) {
		text = fmt.Sprintf("(%d Byte binär)", len(payload))
	}
	now := time.Now().Format(time.RFC3339)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	m.messages = append(m.messages, MonitorMessage{Seq: m.seq, Time: now, Topic: topic, Payload: text, Retain: retain, Size: len(payload)})
	if len(m.messages) > monitorMaxMessages {
		m.messages = m.messages[len(m.messages)-monitorMaxMessages:]
	}
	t, ok := m.topics[topic]
	if !ok {
		if len(m.topics) >= monitorMaxTopics {
			return
		}
		t = &MonitorTopic{Topic: topic}
		m.topics[topic] = t
	}
	t.Payload, t.Last, t.Size = text, now, len(payload)
	t.Count++
}

// Start connects to the target and subscribes to "#". Restarts if running.
func (m *MQTTMonitor) Start() error {
	m.Stop()
	target := MonitorTarget{Source: "builtin", Host: "localhost", Port: 1883}
	_ = GetConnSetting(m.db, "mqtt_monitor", &target)

	m.mu.Lock()
	m.target = target
	m.messages = nil
	m.topics = map[string]*MonitorTopic{}
	m.lastErr = ""
	m.connected = false
	m.lastPoll = time.Now()
	m.stopCh = make(chan struct{})
	m.running = true
	stopCh := m.stopCh
	m.mu.Unlock()

	go m.idleWatch(stopCh)

	if target.Source == "builtin" {
		srv := m.broker.Server()
		if srv == nil {
			m.setErr("Der eingebaute Broker läuft nicht. Schalte ihn ein oder wähle «Anderer Broker».")
			return nil
		}
		err := srv.Subscribe("#", 4711, func(cl *mochi.Client, sub packets.Subscription, pk packets.Packet) {
			m.record(pk.TopicName, pk.Payload, pk.FixedHeader.Retain)
		})
		if err != nil {
			m.setErr(err.Error())
			return nil
		}
		m.mu.Lock()
		m.inlineSrv = srv
		m.connected = true
		m.mu.Unlock()
		return nil
	}

	host, hostPort := normalizeMQTTHost(target.Host)
	port := target.Port
	if hostPort > 0 {
		port = hostPort
	}
	opts := mqtt.NewClientOptions()
	opts.AddBroker(fmt.Sprintf("tcp://%s:%d", host, port))
	opts.SetClientID(fmt.Sprintf("zev-billing-monitor-%d", time.Now().UnixNano()%1000000))
	opts.SetCleanSession(true)
	opts.SetAutoReconnect(true)
	opts.SetConnectTimeout(8 * time.Second)
	if target.Username != "" {
		opts.SetUsername(target.Username)
		opts.SetPassword(target.Password)
	}
	opts.SetOnConnectHandler(func(c mqtt.Client) {
		tok := c.Subscribe("#", 0, func(_ mqtt.Client, msg mqtt.Message) {
			m.record(msg.Topic(), msg.Payload(), msg.Retained())
		})
		tok.WaitTimeout(5 * time.Second)
		m.mu.Lock()
		m.connected = tok.Error() == nil
		if tok.Error() != nil {
			m.lastErr = tok.Error().Error()
		} else {
			m.lastErr = ""
		}
		m.mu.Unlock()
	})
	opts.SetConnectionLostHandler(func(_ mqtt.Client, err error) {
		m.mu.Lock()
		m.connected = false
		if err != nil {
			m.lastErr = err.Error()
		}
		m.mu.Unlock()
	})
	client := mqtt.NewClient(opts)
	m.mu.Lock()
	m.client = client
	m.mu.Unlock()
	tok := client.Connect()
	if !tok.WaitTimeout(10 * time.Second) {
		m.setErr("Zeitüberschreitung beim Verbinden")
	} else if tok.Error() != nil {
		m.setErr(tok.Error().Error())
	}
	return nil
}

func (m *MQTTMonitor) setErr(msg string) {
	m.mu.Lock()
	m.lastErr = msg
	m.mu.Unlock()
}

func (m *MQTTMonitor) idleWatch(stopCh chan struct{}) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stopCh:
			return
		case <-t.C:
			m.mu.Lock()
			idle := time.Since(m.lastPoll) > monitorIdleStop
			m.mu.Unlock()
			if idle {
				log.Println("MQTT live view: stopped (nobody watching)")
				m.Stop()
				return
			}
		}
	}
}

func (m *MQTTMonitor) Stop() {
	m.mu.Lock()
	client, srv, stopCh := m.client, m.inlineSrv, m.stopCh
	m.client, m.inlineSrv, m.stopCh = nil, nil, nil
	m.running, m.connected = false, false
	m.mu.Unlock()
	if stopCh != nil {
		close(stopCh)
	}
	if client != nil {
		client.Disconnect(200)
	}
	if srv != nil {
		_ = srv.Unsubscribe("#", 4711)
	}
}

type MonitorSnapshot struct {
	Running   bool             `json:"running"`
	Connected bool             `json:"connected"`
	Error     string           `json:"error,omitempty"`
	Source    string           `json:"source"`
	Target    string           `json:"target"`
	Seq       int64            `json:"seq"`
	Messages  []MonitorMessage `json:"messages"`
	Topics    []MonitorTopic   `json:"topics"`
}

// Snapshot returns messages after `since` and all topics; counts as a poll.
func (m *MQTTMonitor) Snapshot(since int64) MonitorSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastPoll = time.Now()
	s := MonitorSnapshot{Running: m.running, Connected: m.connected, Error: m.lastErr, Source: m.target.Source, Seq: m.seq,
		Messages: []MonitorMessage{}, Topics: make([]MonitorTopic, 0, len(m.topics))}
	if m.target.Source == "external" {
		s.Target = fmt.Sprintf("%s:%d", m.target.Host, m.target.Port)
	} else {
		s.Target = "eingebauter Broker"
	}
	for _, msg := range m.messages {
		if msg.Seq > since {
			s.Messages = append(s.Messages, msg)
		}
	}
	for _, t := range m.topics {
		s.Topics = append(s.Topics, *t)
	}
	sort.Slice(s.Topics, func(i, j int) bool { return s.Topics[i].Topic < s.Topics[j].Topic })
	return s
}
