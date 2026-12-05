package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/aj9599/zev-billing/backend/services"
	"github.com/gorilla/mux"
)

// Tenant portal invitations.
//
// Tenants reach the tenant portal only through mein-zev.ch (or the portal
// address the device is paired with): they create an account there with the
// e-mail address stored for them, and the portal shows «Mein Verbrauch». The
// owner can mail them an invitation with the link and these steps in one
// click, from the user list or right after creating the tenant.

// inviteMailer is the part of services.EmailAlerter the invitation needs.
type inviteMailer interface {
	Ready() bool
	SendEmailWithAttachmentFrom(to, fromName, subject, htmlBody, attachmentPath string) error
}

// inviteRemote is the part of services.RemoteAccessService the invitation needs.
type inviteRemote interface {
	Status() services.RemoteAccessStatus
}

type PortalInviteHandler struct {
	db     *sql.DB
	mailer inviteMailer
	remote inviteRemote
	now    func() time.Time
}

func NewPortalInviteHandler(db *sql.DB, mailer inviteMailer, remote inviteRemote) *PortalInviteHandler {
	return &PortalInviteHandler{db: db, mailer: mailer, remote: remote, now: time.Now}
}

// Reasons why invitations cannot be sent (shown in the app).
const (
	inviteNotPaired    = "not_paired"     // device not connected to mein-zev.ch
	inviteRemoteOff    = "remote_off"     // connected, but access via mein-zev.ch is switched off
	inviteMailNotReady = "mail_not_ready" // no way to send mail set up
	inviteNoEmail      = "no_email"
	inviteNotTenant    = "not_tenant"
	inviteNoAccess     = "no_access" // inactive or moved out too long ago
)

type portalInviteStatus struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
	PortalURL string `json:"portal_url,omitempty"`
}

func (h *PortalInviteHandler) status() portalInviteStatus {
	if h.remote == nil {
		return portalInviteStatus{Reason: inviteNotPaired}
	}
	st := h.remote.Status()
	out := portalInviteStatus{PortalURL: tenantPortalURL(st.PortalURL)}
	switch {
	case !st.Paired:
		out.Reason = inviteNotPaired
	case !st.Enabled:
		out.Reason = inviteRemoteOff
	case h.mailer == nil || !h.mailer.Ready():
		out.Reason = inviteMailNotReady
	default:
		out.Available = true
	}
	return out
}

// Status tells the app whether invitations can be sent right now.
func (h *PortalInviteHandler) Status(w http.ResponseWriter, r *http.Request) {
	writePortalJSON(w, h.status())
}

// tenantPortalURL is where tenants sign in: the portal address + /portal.
func tenantPortalURL(portal string) string {
	portal = strings.TrimRight(strings.TrimSpace(portal), "/")
	if portal == "" {
		portal = services.DefaultPortalURL
	}
	return portal + "/portal/"
}

// inviteLink opens the portal on «Konto erstellen» with the address filled in.
// The address travels in the fragment, so it never reaches a server log.
func inviteLink(portalURL, email string) string {
	return portalURL + "#einladung=" + url.QueryEscape(email)
}

type inviteError struct {
	Error  string `json:"error"`
	Reason string `json:"reason"`
}

func writeInviteError(w http.ResponseWriter, code int, reason, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(inviteError{Error: msg, Reason: reason})
}

// Send mails the invitation to one tenant (POST /api/users/{id}/portal-invite).
func (h *PortalInviteHandler) Send(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}
	st := h.status()
	if !st.Available {
		writeInviteError(w, http.StatusConflict, st.Reason, "invitations are not available: "+st.Reason)
		return
	}

	var first, last, email, unit, lang, userType string
	var buildingID sql.NullInt64
	var building string
	err = h.db.QueryRow(`
		SELECT COALESCE(u.first_name,''), COALESCE(u.last_name,''), TRIM(COALESCE(u.email,'')),
		       COALESCE(u.apartment_unit,''), COALESCE(u.language,'de'), COALESCE(u.user_type,'regular'),
		       u.building_id, COALESCE(b.name,'')
		FROM users u LEFT JOIN buildings b ON b.id = u.building_id
		WHERE u.id = ?`, id).Scan(&first, &last, &email, &unit, &lang, &userType, &buildingID, &building)
	if err == sql.ErrNoRows {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("[INVITE] loading user %d: %v", id, err)
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	if userType != "regular" {
		writeInviteError(w, http.StatusBadRequest, inviteNotTenant, "only tenants can be invited")
		return
	}
	if email == "" {
		writeInviteError(w, http.StatusBadRequest, inviteNoEmail, "tenant has no e-mail address")
		return
	}
	var ok int
	if err := h.db.QueryRow(`SELECT COUNT(*) FROM users u WHERE u.id = ? AND `+services.TenantAccessSQL, id, services.TenantAccessCutoff()).Scan(&ok); err != nil || ok == 0 {
		writeInviteError(w, http.StatusBadRequest, inviteNoAccess, "tenant has no portal access (inactive or moved out)")
		return
	}

	sender := h.senderName(buildingID, building)
	subject, body := buildPortalInvite(inviteText{
		Lang:      lang,
		Name:      strings.TrimSpace(first + " " + last),
		Email:     email,
		Sender:    sender,
		Place:     placeLabel(building, unit),
		PortalURL: st.PortalURL,
	})
	if err := h.mailer.SendEmailWithAttachmentFrom(email, sender, subject, body, ""); err != nil {
		log.Printf("[INVITE] mail to tenant %d failed: %v", id, err)
		writeInviteError(w, http.StatusBadGateway, "send_failed", err.Error())
		return
	}

	now := h.now().Format(time.RFC3339)
	if _, err := h.db.Exec(`UPDATE users SET portal_invited_at = ?, portal_invited_email = ? WHERE id = ?`, now, email, id); err != nil {
		log.Printf("[INVITE] saving invite date for user %d: %v", id, err)
	}
	_, _ = h.db.Exec(`INSERT INTO admin_logs (action, details, ip_address) VALUES (?, ?, ?)`,
		"Tenant portal invite", fmt.Sprintf("User %d invited to the tenant portal", id), getClientIP(r))
	log.Printf("[INVITE] tenant %d invited to the tenant portal", id)
	writePortalJSON(w, map[string]string{"portal_invited_at": now})
}

var digitsRe = regexp.MustCompile(`\d+`)

// senderName is who the invitation comes from: the sender name of an
// auto-billing setup for the tenant's building, else «ZEV <building>».
func (h *PortalInviteHandler) senderName(buildingID sql.NullInt64, building string) string {
	if buildingID.Valid {
		rows, err := h.db.Query(`SELECT COALESCE(building_ids,''), TRIM(COALESCE(sender_name,'')) FROM auto_billing_configs
			WHERE TRIM(COALESCE(sender_name,'')) != '' ORDER BY COALESCE(is_active,1) DESC, id DESC`)
		if err == nil {
			defer rows.Close()
			want := strconv.FormatInt(buildingID.Int64, 10)
			for rows.Next() {
				var ids, name string
				if rows.Scan(&ids, &name) != nil {
					continue
				}
				for _, d := range digitsRe.FindAllString(ids, -1) {
					if d == want {
						return name
					}
				}
			}
		}
	}
	if b := strings.TrimSpace(building); b != "" {
		return "ZEV " + b
	}
	return ""
}

func placeLabel(building, unit string) string {
	building, unit = strings.TrimSpace(building), strings.TrimSpace(unit)
	switch {
	case building != "" && unit != "":
		return building + " · " + unit
	case building != "":
		return building
	default:
		return unit
	}
}

type inviteText struct {
	Lang, Name, Email, Sender, Place, PortalURL string
}

type inviteStrings struct {
	Subject, Hello, HelloAnon, Intro, IntroAnon, What, StepsTitle string
	Step1, Step2, Step3, Button, HaveAccount, Questions           string
}

var inviteLangs = map[string]inviteStrings{
	"de": {
		Subject:     "Einladung ins Mieterportal",
		Hello:       "Hallo %s",
		HelloAnon:   "Guten Tag",
		Intro:       "%s lädt Sie ins Mieterportal ein.",
		IntroAnon:   "Ihre Verwaltung lädt Sie ins Mieterportal ein.",
		What:        "Dort sehen Sie jederzeit Ihren Stromverbrauch, wie viel davon vom eigenen Solardach kommt, Ihre Rechnungen und, falls Sie eine Ladestation nutzen, Ihre Ladevorgänge.",
		StepsTitle:  "So geht es:",
		Step1:       "Öffnen Sie das Mieterportal und wählen Sie «Konto erstellen».",
		Step2:       "Verwenden Sie genau diese E-Mail-Adresse: %s. Mit Google oder Apple geht es auch, wenn das Konto dieselbe Adresse hat (bei Apple «E-Mail-Adresse teilen» wählen).",
		Step3:       "Bestätigen Sie Ihre E-Mail-Adresse mit dem Link, den Sie danach erhalten. Unter «Mein Verbrauch» erscheint dann %s.",
		Button:      "Zum Mieterportal",
		HaveAccount: "Haben Sie schon ein Konto auf %s? Dann melden Sie sich einfach an.",
		Questions:   "Bei Fragen antworten Sie einfach auf diese E-Mail.",
	},
	"fr": {
		Subject:     "Invitation au portail locataire",
		Hello:       "Bonjour %s",
		HelloAnon:   "Bonjour",
		Intro:       "%s vous invite au portail locataire.",
		IntroAnon:   "Votre gérance vous invite au portail locataire.",
		What:        "Vous y voyez à tout moment votre consommation d'électricité, la part provenant de l'installation solaire, vos factures et, si vous utilisez une borne de recharge, vos recharges.",
		StepsTitle:  "Comment faire :",
		Step1:       "Ouvrez le portail locataire et choisissez «Konto erstellen» (créer un compte).",
		Step2:       "Utilisez exactement cette adresse e-mail : %s. Google ou Apple fonctionnent aussi si le compte a la même adresse (chez Apple, choisir «Partager mon e-mail»).",
		Step3:       "Confirmez votre adresse e-mail avec le lien que vous recevrez ensuite. Sous «Mein Verbrauch» apparaît alors %s.",
		Button:      "Ouvrir le portail locataire",
		HaveAccount: "Vous avez déjà un compte sur %s ? Connectez-vous simplement.",
		Questions:   "Pour toute question, répondez simplement à cet e-mail.",
	},
	"it": {
		Subject:     "Invito al portale inquilini",
		Hello:       "Buongiorno %s",
		HelloAnon:   "Buongiorno",
		Intro:       "%s la invita al portale inquilini.",
		IntroAnon:   "La sua amministrazione la invita al portale inquilini.",
		What:        "Lì vede in ogni momento il suo consumo di elettricità, quanta parte proviene dall'impianto solare, le sue fatture e, se usa una stazione di ricarica, le sue ricariche.",
		StepsTitle:  "Come fare:",
		Step1:       "Apra il portale inquilini e scelga «Konto erstellen» (crea account).",
		Step2:       "Usi esattamente questo indirizzo e-mail: %s. Funziona anche con Google o Apple se l'account ha lo stesso indirizzo (con Apple scegliere «Condividi la mia e-mail»).",
		Step3:       "Confermi il suo indirizzo e-mail con il link che riceverà. Sotto «Mein Verbrauch» apparirà poi %s.",
		Button:      "Apri il portale inquilini",
		HaveAccount: "Ha già un account su %s? Basta accedere.",
		Questions:   "Per domande risponda semplicemente a questa e-mail.",
	},
	"en": {
		Subject:     "Invitation to the tenant portal",
		Hello:       "Hello %s",
		HelloAnon:   "Hello",
		Intro:       "%s invites you to the tenant portal.",
		IntroAnon:   "Your property manager invites you to the tenant portal.",
		What:        "There you can see your electricity use at any time, how much of it comes from the building's own solar panels, your invoices and, if you use a charging station, your charging sessions.",
		StepsTitle:  "How it works:",
		Step1:       "Open the tenant portal and choose «Konto erstellen» (create account).",
		Step2:       "Use exactly this e-mail address: %s. Google or Apple also work if the account has the same address (with Apple, choose «Share My Email»).",
		Step3:       "Confirm your e-mail address with the link you receive next. «Mein Verbrauch» will then show %s.",
		Button:      "Open the tenant portal",
		HaveAccount: "Already have an account on %s? Just sign in.",
		Questions:   "If you have questions, simply reply to this e-mail.",
	},
}

// buildPortalInvite returns subject and HTML body of an invitation.
func buildPortalInvite(t inviteText) (string, string) {
	s, ok := inviteLangs[strings.ToLower(strings.TrimSpace(t.Lang))]
	if !ok {
		s = inviteLangs["de"]
	}
	e := html.EscapeString
	link := inviteLink(t.PortalURL, t.Email)
	host := t.PortalURL
	if u, err := url.Parse(t.PortalURL); err == nil && u.Host != "" {
		host = u.Host
	}

	subject := s.Subject
	if t.Place != "" {
		subject += " – " + t.Place
	}
	hello := s.HelloAnon
	if t.Name != "" {
		hello = fmt.Sprintf(s.Hello, t.Name)
	}
	intro := s.IntroAnon
	if t.Sender != "" {
		intro = fmt.Sprintf(s.Intro, "<strong>"+e(t.Sender)+"</strong>")
	}
	place := t.Place
	if place == "" {
		place = "ZEV"
	}

	var b strings.Builder
	b.WriteString(`<html><body style="margin:0;padding:24px;background:#f4f7f8;font-family:Arial,Helvetica,sans-serif;color:#1f2937;line-height:1.6;">`)
	b.WriteString(`<div style="max-width:560px;margin:0 auto;background:#ffffff;border-radius:12px;padding:28px;">`)
	fmt.Fprintf(&b, `<p style="margin:0 0 14px;">%s,</p>`, e(hello))
	fmt.Fprintf(&b, `<p style="margin:0 0 14px;">%s</p>`, intro)
	fmt.Fprintf(&b, `<p style="margin:0 0 18px;">%s</p>`, e(s.What))
	fmt.Fprintf(&b, `<p style="margin:0 0 6px;font-weight:bold;">%s</p>`, e(s.StepsTitle))
	b.WriteString(`<ol style="margin:0 0 22px;padding-left:20px;">`)
	fmt.Fprintf(&b, `<li style="margin-bottom:6px;">%s</li>`, e(s.Step1))
	fmt.Fprintf(&b, `<li style="margin-bottom:6px;">%s</li>`, fmt.Sprintf(e(s.Step2), "<strong>"+e(t.Email)+"</strong>"))
	fmt.Fprintf(&b, `<li>%s</li>`, fmt.Sprintf(e(s.Step3), "<strong>"+e(place)+"</strong>"))
	b.WriteString(`</ol>`)
	fmt.Fprintf(&b, `<p style="margin:0 0 22px;"><a href="%s" style="display:inline-block;background:#0d6073;color:#ffffff;text-decoration:none;font-weight:bold;padding:12px 22px;border-radius:8px;">%s</a></p>`, e(link), e(s.Button))
	fmt.Fprintf(&b, `<p style="margin:0 0 6px;font-size:13px;color:#6b7280;">%s</p>`, fmt.Sprintf(e(s.HaveAccount), `<a href="`+e(link)+`" style="color:#0d6073;">`+e(host)+`</a>`))
	fmt.Fprintf(&b, `<p style="margin:0;font-size:13px;color:#6b7280;">%s</p>`, e(s.Questions))
	b.WriteString(`</div></body></html>`)
	return subject, b.String()
}
