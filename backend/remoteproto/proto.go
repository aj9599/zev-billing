// Package remoteproto holds what the mein-zev.ch portal and a ZEV Billing Pi
// share: the JSON messages they exchange and the signed tokens that prove who
// is talking.
//
// Every paired Pi has a random device secret that only the portal and that Pi
// know. Two kinds of HS256 tokens are signed with it:
//
//   - device tokens: the Pi proves to the portal that it is the paired device
//     (heartbeat, unpair).
//   - tickets: the portal tells the Pi "this signed-in person may open you now".
//     A ticket lives 60 seconds and is accepted once.
package remoteproto

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// GatewayPort is the localhost port the Pi's remote gateway listens on. The
// portal points every device tunnel at http://localhost:GatewayPort.
const GatewayPort = 8090

// GatewayPrefix is the path prefix the Pi gateway keeps for itself.
const GatewayPrefix = "/__mein-zev/"

// TicketTTL is how long a ticket from the portal may be used.
const TicketTTL = 60 * time.Second

// NewSecret returns 32 random bytes, hex encoded.
func NewSecret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// RandomID returns n random bytes as URL-safe base64.
func RandomID(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// ---------------------------------------------------------------------------
// Device tokens (Pi -> portal)
// ---------------------------------------------------------------------------

// SignDeviceToken signs a short-lived token the Pi sends as Bearer to the portal.
func SignDeviceToken(secret, deviceID string) (string, error) {
	now := time.Now()
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"typ": "device",
		"sub": deviceID,
		"iat": now.Unix(),
		"exp": now.Add(5 * time.Minute).Unix(),
	})
	return t.SignedString([]byte(secret))
}

// VerifyDeviceToken checks a device token. lookup returns the secret for a
// device id (ok=false if the device is unknown).
func VerifyDeviceToken(token string, lookup func(deviceID string) (secret string, ok bool)) (string, error) {
	var deviceID string
	parsed, err := jwt.Parse(token, func(t *jwt.Token) (interface{}, error) {
		claims, _ := t.Claims.(jwt.MapClaims)
		sub, _ := claims["sub"].(string)
		if sub == "" {
			return nil, errors.New("no subject")
		}
		secret, ok := lookup(sub)
		if !ok {
			return nil, ErrUnknownDevice
		}
		deviceID = sub
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil {
		if errors.Is(err, ErrUnknownDevice) {
			return "", ErrUnknownDevice
		}
		return "", err
	}
	claims, _ := parsed.Claims.(jwt.MapClaims)
	if typ, _ := claims["typ"].(string); typ != "device" {
		return "", errors.New("wrong token type")
	}
	return deviceID, nil
}

// ErrUnknownDevice means the portal does not know (any more) the device id.
var ErrUnknownDevice = errors.New("unknown device")

// ---------------------------------------------------------------------------
// Tickets (portal -> Pi, carried by the browser)
// ---------------------------------------------------------------------------

// ScopeTenant marks a ticket or session that only opens the tenant portal
// (/portal) of one tenant. An empty scope means full app access.
const ScopeTenant = "tenant"

// Ticket is what the portal vouches for when someone opens a device.
type Ticket struct {
	DeviceID string
	UID      string // Firebase user id
	Email    string
	Name     string
	Scope    string // "" = app access, ScopeTenant = tenant portal only
	TenantID int    // users.id on the Pi when Scope == ScopeTenant
	JTI      string
	Expires  time.Time
}

// SignTicket signs a one-time ticket for deviceID.
func SignTicket(secret string, tk Ticket) (string, error) {
	if tk.JTI == "" {
		tk.JTI = RandomID(12)
	}
	if tk.Expires.IsZero() {
		tk.Expires = time.Now().Add(TicketTTL)
	}
	claims := jwt.MapClaims{
		"typ":   "ticket",
		"aud":   tk.DeviceID,
		"sub":   tk.UID,
		"email": tk.Email,
		"name":  tk.Name,
		"jti":   tk.JTI,
		"exp":   tk.Expires.Unix(),
	}
	if tk.Scope != "" {
		claims["scope"] = tk.Scope
		claims["tid"] = tk.TenantID
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return t.SignedString([]byte(secret))
}

// VerifyTicket checks signature, type, audience and expiry of a ticket.
// Replay protection (jti seen before) is up to the caller.
func VerifyTicket(secret, deviceID, token string) (Ticket, error) {
	parsed, err := jwt.Parse(token, func(t *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithAudience(deviceID))
	if err != nil {
		return Ticket{}, err
	}
	c, _ := parsed.Claims.(jwt.MapClaims)
	if typ, _ := c["typ"].(string); typ != "ticket" {
		return Ticket{}, errors.New("wrong token type")
	}
	tk := Ticket{DeviceID: deviceID}
	tk.UID, _ = c["sub"].(string)
	tk.Email, _ = c["email"].(string)
	tk.Name, _ = c["name"].(string)
	tk.JTI, _ = c["jti"].(string)
	tk.Scope, _ = c["scope"].(string)
	if tid, ok := c["tid"].(float64); ok {
		tk.TenantID = int(tid)
	}
	if tk.Scope != "" && (tk.Scope != ScopeTenant || tk.TenantID <= 0 || tk.Email == "") {
		return Ticket{}, errors.New("bad ticket scope")
	}
	if exp, err := c.GetExpirationTime(); err == nil && exp != nil {
		tk.Expires = exp.Time
	}
	if tk.UID == "" || tk.JTI == "" {
		return Ticket{}, errors.New("incomplete ticket")
	}
	if time.Until(tk.Expires) > 2*TicketTTL {
		return Ticket{}, errors.New("ticket lives too long")
	}
	return tk, nil
}

// ---------------------------------------------------------------------------
// Gateway session cookie (set by the Pi after a ticket was redeemed)
// ---------------------------------------------------------------------------

// Session is the content of the Pi gateway cookie.
type Session struct {
	UID      string `json:"u"`
	Email    string `json:"e"`
	Expires  int64  `json:"x"`
	Issued   int64  `json:"i,omitempty"` // first sign-in via the portal; caps renewals
	Scope    string `json:"s,omitempty"` // ScopeTenant = tenant portal only
	TenantID int    `json:"t,omitempty"`
}

// SignSession encodes and HMACs a session for the gateway cookie.
func SignSession(secret string, s Session) string {
	raw, _ := json.Marshal(s)
	p := base64.RawURLEncoding.EncodeToString(raw)
	return p + "." + mac(secret, p)
}

// VerifySession checks a gateway cookie value.
func VerifySession(secret, value string, now time.Time) (Session, error) {
	p, sig, ok := strings.Cut(value, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(mac(secret, p))) {
		return Session{}, errors.New("bad session signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(p)
	if err != nil {
		return Session{}, err
	}
	var s Session
	if err := json.Unmarshal(raw, &s); err != nil {
		return Session{}, err
	}
	if now.Unix() >= s.Expires {
		return Session{}, errors.New("session expired")
	}
	return s, nil
}

func mac(secret, msg string) string {
	h := hmac.New(sha256.New, []byte("session:"+secret))
	h.Write([]byte(msg))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

// ---------------------------------------------------------------------------
// Messages
// ---------------------------------------------------------------------------

// DeviceInfo describes a Pi while pairing.
type DeviceInfo struct {
	InstallID  string `json:"install_id"`
	Hostname   string `json:"hostname"`
	Version    string `json:"version"`
	Name       string `json:"name"` // suggestion, e.g. first building name
	Buildings  int    `json:"buildings"`
	Apartments int    `json:"apartments"`
}

// PairStartResponse answers POST /api/device/pair/start.
type PairStartResponse struct {
	Code      string    `json:"code"`
	PollToken string    `json:"poll_token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// PairPollResponse answers POST /api/device/pair/poll.
type PairPollResponse struct {
	Status       string `json:"status"` // pending | paired | expired
	DeviceID     string `json:"device_id,omitempty"`
	DeviceSecret string `json:"device_secret,omitempty"`
	TunnelToken  string `json:"tunnel_token,omitempty"`
	Hostname     string `json:"hostname,omitempty"` // e.g. bachmatt.mein-zev.ch
	Name         string `json:"name,omitempty"`
}

// Heartbeat is what a Pi reports every minute.
type Heartbeat struct {
	Version       string   `json:"version"`
	Hostname      string   `json:"hostname"`
	LiveOK        bool     `json:"live_ok"`
	SolarKW       float64  `json:"solar_kw"`
	ConsumptionKW float64  `json:"consumption_kw"`
	GridKW        float64  `json:"grid_kw"`
	Buildings     int      `json:"buildings"`
	Apartments    int      `json:"apartments"`
	Meters        int      `json:"meters"`
	Chargers      int      `json:"chargers"`
	OpenInvoices  int      `json:"open_invoices"`
	OpenAmount    float64  `json:"open_amount"`
	Currency      string   `json:"currency"`
	TunnelState   string   `json:"tunnel_state"`
	Warnings      []string `json:"warnings,omitempty"`
	// Tenants who may open their tenant portal through mein-zev.ch once they
	// sign in there with the e-mail stored on the Pi. Only a hash of the
	// e-mail leaves the Pi.
	Tenants []TenantRef `json:"tenants,omitempty"`
	// Meters without a reading for longer than OfflineAfterMin minutes (set in
	// the app, default 60). The portal sends a push notification when a meter
	// joins or leaves this list.
	OfflineMeters   []OfflineMeterRef `json:"offline_meters,omitempty"`
	OfflineAfterMin int               `json:"offline_after_min,omitempty"`
}

// OfflineMeterRef is one offline meter in a heartbeat.
type OfflineMeterRef struct {
	ID       int        `json:"id"`
	Name     string     `json:"name"`
	Building string     `json:"building,omitempty"`
	Since    *time.Time `json:"since,omitempty"` // newest reading; nil = never reported
}

// MaxOfflineMeters caps the offline list of one heartbeat.
const MaxOfflineMeters = 50

// TenantRef is one tenant in a heartbeat.
type TenantRef struct {
	ID        int    `json:"id"`         // users.id on the Pi
	EmailHash string `json:"email_hash"` // TenantEmailHash(users.email)
	Label     string `json:"label"`      // e.g. "Sonnenhalde · Wohnung 2"
}

// MaxTenants caps the tenant list of one heartbeat.
const MaxTenants = 500

// TenantEmailHash is how portal and Pi compare a tenant's e-mail without the
// Pi sending the address itself.
func TenantEmailHash(email string) string {
	sum := sha256.Sum256([]byte("mein-zev-tenant:" + strings.ToLower(strings.TrimSpace(email))))
	return hex.EncodeToString(sum[:])
}

// HeartbeatResponse tells the Pi who may currently open it.
type HeartbeatResponse struct {
	Name        string   `json:"name"`
	Hostname    string   `json:"hostname"`
	AllowedUIDs []string `json:"allowed_uids"`
	TunnelToken string   `json:"tunnel_token,omitempty"` // only when it changed
}

// PairingCodeAlphabet avoids look-alikes (0/O, 1/I/L).
const PairingCodeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// NewPairingCode returns a code like "K7Q-4M2".
func NewPairingCode() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	out := make([]byte, 0, 7)
	for i, v := range b {
		if i == 3 {
			out = append(out, '-')
		}
		out = append(out, PairingCodeAlphabet[int(v)%len(PairingCodeAlphabet)])
	}
	return string(out)
}

// NormalizeCode upper-cases a typed code and puts the dash back.
func NormalizeCode(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if strings.ContainsRune(PairingCodeAlphabet, r) {
			b.WriteRune(r)
		}
	}
	c := b.String()
	if len(c) != 6 {
		return c
	}
	return fmt.Sprintf("%s-%s", c[:3], c[3:])
}

// ---------------------------------------------------------------------------
// Mail relay (Pi -> portal -> mailbox of the portal, e.g. info@mein-zev.ch)
// ---------------------------------------------------------------------------

// MailPath is where a paired Pi posts a MailRequest (device token as Bearer).
const MailPath = "/api/device/mail"

// MailStatusPath answers whether the portal can send mail for devices.
const MailStatusPath = "/api/device/mail/status"

// MaxMailBytes caps one MailRequest body (JSON, attachments base64 encoded).
const MaxMailBytes = 12 << 20

// MailRequest is one e-mail a Pi asks the portal to send. The portal sets the
// From address itself (its own mailbox); the Pi only suggests a display name
// and the address replies should go to.
type MailRequest struct {
	To          string           `json:"to"`
	ReplyTo     string           `json:"reply_to,omitempty"`
	FromName    string           `json:"from_name,omitempty"`
	Subject     string           `json:"subject"`
	HTML        string           `json:"html"`
	Attachments []MailAttachment `json:"attachments,omitempty"`
}

// MailAttachment is a file sent with a MailRequest.
type MailAttachment struct {
	Name        string `json:"name"`
	ContentType string `json:"content_type,omitempty"`
	Data        []byte `json:"data"` // base64 in JSON
}

// MailStatus answers MailStatusPath.
type MailStatus struct {
	Available bool   `json:"available"`
	From      string `json:"from,omitempty"` // e.g. info@mein-zev.ch
}

// ---------------------------------------------------------------------------
// Push notifications through the app on the device address
// (<slug>.mein-zev.ch). The browser subscribes there with the portal's public
// key, the Pi passes the subscription on, and the portal sends: so it can also
// report a Pi that stopped calling in.
// ---------------------------------------------------------------------------

const (
	PushKeyPath         = "/api/device/push/key"         // -> PushKey
	PushSubscribePath   = "/api/device/push/subscribe"   // DevicePushSub
	PushUnsubscribePath = "/api/device/push/unsubscribe" // PushEndpoint
	PushListPath        = "/api/device/push/list"        // -> PushList
	PushTestPath        = "/api/device/push/test"        // PushEndpoint (empty: all) -> PushTestResult
)

// PushKey is the portal's VAPID public key (applicationServerKey).
type PushKey struct {
	PublicKey string `json:"public_key"`
}

// PushPrefs are the choices of one subscribed browser.
type PushPrefs struct {
	Meters         bool `json:"meters"`           // meter sends no values
	Device         bool `json:"device"`           // Pi does not call in
	Recovery       bool `json:"recovery"`         // all clear
	DeviceAfterMin int  `json:"device_after_min"` // minutes until «nicht erreichbar»
}

// DevicePushSub is a browser that subscribed in the app of this device.
type DevicePushSub struct {
	Endpoint string    `json:"endpoint"`
	P256dh   string    `json:"p256dh"`
	Auth     string    `json:"auth"`
	Label    string    `json:"label"` // e.g. "iPhone · Home-Bildschirm"
	User     string    `json:"user"`  // who turned it on (app user name)
	Prefs    PushPrefs `json:"prefs"`
}

// DevicePushSubInfo is a subscription as the portal lists it.
type DevicePushSubInfo struct {
	Endpoint  string     `json:"endpoint"`
	Label     string     `json:"label"`
	User      string     `json:"user"`
	Prefs     PushPrefs  `json:"prefs"`
	CreatedAt time.Time  `json:"created_at"`
	LastOK    *time.Time `json:"last_ok,omitempty"`
	LastError string     `json:"last_error,omitempty"`
}

// PushList answers PushListPath.
type PushList struct {
	Subscriptions []DevicePushSubInfo `json:"subscriptions"`
	DeviceChoices []int               `json:"device_choices"`
}

// PushEndpoint names one subscription.
type PushEndpoint struct {
	Endpoint string `json:"endpoint,omitempty"`
}

// PushTestResult answers PushTestPath.
type PushTestResult struct {
	Sent   int      `json:"sent"`
	Failed int      `json:"failed"`
	Errors []string `json:"errors,omitempty"`
}
