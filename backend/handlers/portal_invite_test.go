package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aj9599/zev-billing/backend/services"
	"github.com/gorilla/mux"
)

type fakeInviteMailer struct {
	ready bool
	sent  []struct{ to, from, subject, body string }
}

func (m *fakeInviteMailer) Ready() bool { return m.ready }
func (m *fakeInviteMailer) SendEmailWithAttachmentFrom(to, from, subject, body, _ string) error {
	m.sent = append(m.sent, struct{ to, from, subject, body string }{to, from, subject, body})
	return nil
}

type fakeInviteRemote struct{ st services.RemoteAccessStatus }

func (r fakeInviteRemote) Status() services.RemoteAccessStatus { return r.st }

func inviteRouter(h *PortalInviteHandler) http.Handler {
	r := mux.NewRouter()
	r.HandleFunc("/api/users/{id}/portal-invite", h.Send).Methods("POST")
	r.HandleFunc("/api/portal-invite/status", h.Status).Methods("GET")
	return r
}

func TestPortalInvite(t *testing.T) {
	db, _, _ := portalTestEnv(t)
	if _, err := db.Exec(`INSERT INTO auto_billing_configs (name, building_ids, frequency, generation_day, sender_name) VALUES ('A', '[1]', 'monthly', 1, 'ZEV Sonnenhalde')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users (id, first_name, last_name, email, user_type, language) VALUES (3, 'Vera', 'Waltung', 'v@x', 'administration', 'fr')`); err != nil {
		t.Fatal(err)
	}
	// The app stores '' (not NULL) in these columns; the list scan relies on it.
	if _, err := db.Exec(`UPDATE users SET phone = '', address_street = '', address_city = '', address_zip = '', address_country = '',
		bank_name = '', bank_iban = '', bank_account_holder = '', notes = ''`); err != nil {
		t.Fatal(err)
	}
	mail := &fakeInviteMailer{ready: true}
	remote := fakeInviteRemote{services.RemoteAccessStatus{Paired: true, Enabled: true, PortalURL: "https://mein-zev.ch"}}
	h := NewPortalInviteHandler(db, mail, remote)
	h.now = func() time.Time { return time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC) }
	r := inviteRouter(h)

	post := func(id string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/api/users/"+id+"/portal-invite", nil))
		return w
	}

	// Ben (current tenant) gets the mail.
	if w := post("2"); w.Code != 200 {
		t.Fatalf("invite Ben: %d %s", w.Code, w.Body)
	}
	if len(mail.sent) != 1 {
		t.Fatalf("want 1 mail, got %d", len(mail.sent))
	}
	m := mail.sent[0]
	if m.to != "b@x" || m.from != "ZEV Sonnenhalde" {
		t.Errorf("to/from = %q/%q", m.to, m.from)
	}
	if m.subject != "Einladung ins Mieterportal – Haus · 1.OG" {
		t.Errorf("subject = %q", m.subject)
	}
	for _, want := range []string{"Hallo Ben Neu", "https://mein-zev.ch/portal/#einladung=b%40x", "<strong>b@x</strong>", "Konto erstellen"} {
		if !strings.Contains(m.body, want) {
			t.Errorf("body misses %q", want)
		}
	}
	var at, invEmail string
	db.QueryRow(`SELECT portal_invited_at, portal_invited_email FROM users WHERE id = 2`).Scan(&at, &invEmail)
	if at != "2026-12-05T15:00:00Z" || invEmail != "b@x" {
		t.Errorf("stored %q %q", at, invEmail)
	}

	// The user list shows the invitation, but not after the address changed.
	list := func() map[int]string {
		w := httptest.NewRecorder()
		NewUserHandler(db).List(w, httptest.NewRequest("GET", "/api/users?include_inactive=true", nil))
		var us []struct {
			ID      int    `json:"id"`
			Invited string `json:"portal_invited_at"`
		}
		json.Unmarshal(w.Body.Bytes(), &us)
		out := map[int]string{}
		for _, u := range us {
			out[u.ID] = u.Invited
		}
		return out
	}
	if got := list()[2]; got != "2026-12-05T15:00:00Z" {
		t.Errorf("list invited = %q", got)
	}
	db.Exec(`UPDATE users SET email = 'ben@neu' WHERE id = 2`)
	if got := list()[2]; got != "" {
		t.Errorf("after e-mail change invited = %q, want empty", got)
	}

	// Anna moved out 2026-10-31: still within 90 days, so she can be invited.
	if w := post("1"); w.Code != 200 {
		t.Errorf("invite Anna: %d %s", w.Code, w.Body)
	}
	// Administration users are not tenants.
	if w := post("3"); w.Code != 400 || !strings.Contains(w.Body.String(), inviteNotTenant) {
		t.Errorf("invite admin: %d %s", w.Code, w.Body)
	}
	// No e-mail address.
	db.Exec(`UPDATE users SET email = '' WHERE id = 1`)
	if w := post("1"); w.Code != 400 || !strings.Contains(w.Body.String(), inviteNoEmail) {
		t.Errorf("invite without e-mail: %d %s", w.Code, w.Body)
	}
	// Inactive tenant.
	db.Exec(`UPDATE users SET is_active = 0 WHERE id = 2`)
	if w := post("2"); w.Code != 400 || !strings.Contains(w.Body.String(), inviteNoAccess) {
		t.Errorf("invite inactive: %d %s", w.Code, w.Body)
	}
}

func TestPortalInviteStatus(t *testing.T) {
	db, _, _ := portalTestEnv(t)
	cases := []struct {
		st     services.RemoteAccessStatus
		ready  bool
		reason string
	}{
		{services.RemoteAccessStatus{}, true, inviteNotPaired},
		{services.RemoteAccessStatus{Paired: true}, true, inviteRemoteOff},
		{services.RemoteAccessStatus{Paired: true, Enabled: true}, false, inviteMailNotReady},
		{services.RemoteAccessStatus{Paired: true, Enabled: true}, true, ""},
	}
	for _, c := range cases {
		mail := &fakeInviteMailer{ready: c.ready}
		h := NewPortalInviteHandler(db, mail, fakeInviteRemote{c.st})
		w := httptest.NewRecorder()
		inviteRouter(h).ServeHTTP(w, httptest.NewRequest("GET", "/api/portal-invite/status", nil))
		var got portalInviteStatus
		json.Unmarshal(w.Body.Bytes(), &got)
		if got.Reason != c.reason || got.Available != (c.reason == "") {
			t.Errorf("%+v ready=%v: got %+v", c.st, c.ready, got)
		}
		if got.PortalURL != "https://mein-zev.ch/portal/" {
			t.Errorf("portal url %q", got.PortalURL)
		}
		if c.reason != "" {
			w = httptest.NewRecorder()
			inviteRouter(h).ServeHTTP(w, httptest.NewRequest("POST", "/api/users/2/portal-invite", nil))
			if w.Code != http.StatusConflict || len(mail.sent) != 0 {
				t.Errorf("send while %s: %d, %d mails", c.reason, w.Code, len(mail.sent))
			}
		}
	}
}

func TestPortalInviteLanguages(t *testing.T) {
	for lang := range inviteLangs {
		subj, body := buildPortalInvite(inviteText{Lang: lang, Name: "A <b>", Email: "a@x", Sender: "ZEV & Co", Place: "Haus", PortalURL: "https://p.example/portal/"})
		if subj == "" || strings.Contains(body, "<b>") || !strings.Contains(body, "ZEV &amp; Co") || strings.Contains(body, "%!") {
			t.Errorf("%s: bad mail %q", lang, body)
		}
	}
}
