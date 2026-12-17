package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/aj9599/zev-billing/backend/remoteproto"
)

// ErrNotPaired is returned when mail should go through mein-zev.ch but this
// Pi is not paired with the portal.
var ErrNotPaired = errors.New("this device is not paired with mein-zev.ch")

// portalMailClient has a longer timeout than the heartbeat client because a
// mail can carry a PDF of a few hundred KB over a slow uplink.
var portalMailClient = &http.Client{Timeout: 90 * time.Second}

// SendPortalMail hands one e-mail to the portal, which sends it from its own
// mailbox (info@mein-zev.ch). Works whenever the Pi is paired, also with the
// remote access switch off.
func (s *RemoteAccessService) SendPortalMail(ctx context.Context, m remoteproto.MailRequest) error {
	s.mu.Lock()
	cfg := s.cfg
	s.mu.Unlock()
	if !cfg.paired() {
		return ErrNotPaired
	}
	tok, err := remoteproto.SignDeviceToken(cfg.DeviceSecret, cfg.DeviceID)
	if err != nil {
		return err
	}
	body, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if len(body) > remoteproto.MaxMailBytes {
		return fmt.Errorf("mail is too large for mein-zev.ch (%d KB, max %d KB)", len(body)>>10, remoteproto.MaxMailBytes>>10)
	}
	return portalPost(ctx, cfg.PortalURL+remoteproto.MailPath, tok, body, nil)
}

// PortalMailStatus asks the portal whether it can send mail for this device.
func (s *RemoteAccessService) PortalMailStatus(ctx context.Context) (remoteproto.MailStatus, error) {
	var st remoteproto.MailStatus
	s.mu.Lock()
	cfg := s.cfg
	s.mu.Unlock()
	if !cfg.paired() {
		return st, ErrNotPaired
	}
	tok, err := remoteproto.SignDeviceToken(cfg.DeviceSecret, cfg.DeviceID)
	if err != nil {
		return st, err
	}
	err = portalPost(ctx, cfg.PortalURL+remoteproto.MailStatusPath, tok, []byte("{}"), &st)
	return st, err
}

func portalPost(ctx context.Context, u, bearer string, body []byte, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+bearer)
	res, err := portalMailClient.Do(req)
	if err != nil {
		return fmt.Errorf("mein-zev.ch not reachable: %v", err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode >= 300 {
		return fmt.Errorf("mein-zev.ch: %s", portalMailError(res.StatusCode, data))
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

// portalMailError turns the portal's error key into a readable reason.
func portalMailError(code int, data []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(data, &e)
	switch e.Error {
	case "mail_not_configured":
		return "mail sending is not set up on the portal yet"
	case "mail_rate_limited":
		return "too many mails from this device, try again later"
	case "bad_recipient":
		return "invalid recipient address"
	case "mail_too_large":
		return "mail is too large"
	case "mail_failed":
		return "the mail server refused the mail"
	case "push_endpoint":
		return "this browser uses an unknown push service"
	case "push_keys":
		return "the browser sent invalid push keys, please try again"
	case "push_too_many":
		return "too many devices with push for this installation, remove an old one first"
	case "too_many":
		return "too many tests, please try again later"
	case "unknown_device":
		return "this device is no longer known to the portal (pair it again)"
	}
	if e.Error != "" {
		return e.Error
	}
	return fmt.Sprintf("answered %d %s", code, strings.TrimSpace(string(data)))
}
