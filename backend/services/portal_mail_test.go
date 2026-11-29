package services

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aj9599/zev-billing/backend/remoteproto"
)

// Invoices and alerts go through mein-zev.ch when the transport is "portal".
func TestPortalMailTransport(t *testing.T) {
	db := newTestDB(t)
	secret := remoteproto.NewSecret()
	var got []remoteproto.MailRequest
	portal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if _, err := remoteproto.VerifyDeviceToken(tok, func(string) (string, bool) { return secret, true }); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case remoteproto.MailStatusPath:
			json.NewEncoder(w).Encode(remoteproto.MailStatus{Available: true, From: "info@mein-zev.ch"})
		case remoteproto.MailPath:
			var m remoteproto.MailRequest
			json.NewDecoder(r.Body).Decode(&m)
			if m.To == "fail@x.ch" {
				w.WriteHeader(http.StatusTooManyRequests)
				w.Write([]byte(`{"error":"mail_rate_limited"}`))
				return
			}
			got = append(got, m)
			w.Write([]byte(`{"ok":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer portal.Close()

	ra := NewRemoteAccessService(db, "jwt", t.TempDir(), func() string { return "i" }, func() string { return "v" }, nil)
	ea := NewEmailAlerter(db)
	ea.SetPortalMailer(ra)

	if _, err := db.Exec(`UPDATE email_alert_settings SET mail_transport = 'portal', alert_recipient = 'arno@x.ch',
		mail_reply_to = 'verwaltung@x.ch', smtp_host = '' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}

	// Not paired yet: clear error, nothing sent.
	if err := ea.SendEmailWithAttachmentFrom("lea@x.ch", "ZEV Test", "Rechnung", "<p>x</p>", ""); err != ErrNotPaired {
		t.Fatalf("unpaired: %v", err)
	}

	ra.mu.Lock()
	ra.cfg = remoteConfig{PortalURL: portal.URL, DeviceID: "dev_1", DeviceSecret: secret}
	ra.mu.Unlock()

	if !ea.Ready() {
		t.Fatal("portal transport should be ready without SMTP host")
	}
	st, err := ea.PortalMailStatus(t.Context())
	if err != nil || !st.Available || st.From != "info@mein-zev.ch" {
		t.Fatalf("status: %+v %v", st, err)
	}

	pdf := filepath.Join(t.TempDir(), "rechnung-7.pdf")
	os.WriteFile(pdf, []byte("%PDF-1.4 test"), 0o644)
	if err := ea.SendEmailWithAttachmentFrom("lea@x.ch", "ZEV Test", "Rechnung Oktober", "<p>Grüezi</p>", pdf); err != nil {
		t.Fatal(err)
	}
	if err := ea.SendTestEmail(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("sent %d mails", len(got))
	}
	inv := got[0]
	if inv.To != "lea@x.ch" || inv.FromName != "ZEV Test" || inv.ReplyTo != "verwaltung@x.ch" || len(inv.Attachments) != 1 ||
		inv.Attachments[0].Name != "rechnung-7.pdf" || string(inv.Attachments[0].Data) != "%PDF-1.4 test" ||
		inv.Attachments[0].ContentType != "application/pdf" {
		t.Fatalf("invoice mail: %+v", inv)
	}
	if got[1].To != "arno@x.ch" {
		t.Fatalf("test mail to %q", got[1].To)
	}

	err = ea.SendEmailWithAttachmentFrom("fail@x.ch", "", "x", "x", "")
	if err == nil || !strings.Contains(err.Error(), "too many mails") {
		t.Fatalf("portal error not passed on: %v", err)
	}

	// Back to own SMTP: without a host nothing is ready.
	db.Exec(`UPDATE email_alert_settings SET mail_transport = 'own' WHERE id = 1`)
	ea.InvalidateConfig()
	if ea.Ready() {
		t.Fatal("own transport without SMTP host must not be ready")
	}
}
