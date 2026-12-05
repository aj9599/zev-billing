package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aj9599/zev-billing/backend/authtoken"
	"github.com/aj9599/zev-billing/backend/database"
	"github.com/aj9599/zev-billing/backend/middleware"
	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/mux"
	"golang.org/x/crypto/bcrypt"
)

func authTestEnv(t *testing.T) (*sql.DB, *AuthHandler, http.Handler) {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "a.db")+"?_foreign_keys=ON")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("geheim123"), bcrypt.MinCost)
	db.Exec(`DELETE FROM admin_users`)
	if _, err := db.Exec(`INSERT INTO admin_users (id, username, password_hash) VALUES (1, 'arno', ?)`, string(hash)); err != nil {
		t.Fatal(err)
	}
	h := NewAuthHandler(db, portalTestSecret)
	r := mux.NewRouter()
	r.HandleFunc("/api/auth/login", h.Login).Methods("POST")
	api := r.PathPrefix("/api").Subrouter()
	api.Use(middleware.AuthMiddleware(portalTestSecret, h.SessionValid))
	api.HandleFunc("/auth/refresh", h.RefreshToken).Methods("POST")
	api.HandleFunc("/auth/change-password", h.ChangePassword).Methods("POST")
	api.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }).Methods("GET")
	return db, h, r
}

func call(t *testing.T, r http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func claimsOf(t *testing.T, tok string) jwt.MapClaims {
	t.Helper()
	c := jwt.MapClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(tok, c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLoginLastsThirtyDaysAndSlides(t *testing.T) {
	_, _, r := authTestEnv(t)
	w := call(t, r, "POST", "/api/auth/login", "", `{"username":"arno","password":"geheim123"}`)
	if w.Code != 200 {
		t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	var lr LoginResponse
	json.Unmarshal(w.Body.Bytes(), &lr)
	c := claimsOf(t, lr.Token)
	exp := time.Unix(int64(c["exp"].(float64)), 0)
	if d := time.Until(exp); d < 29*24*time.Hour || d > 31*24*time.Hour {
		t.Fatalf("token lifetime %v, want ~30 days", d)
	}
	if c["pwv"] == "" || c["auth_time"] == nil {
		t.Fatalf("claims missing: %v", c)
	}

	// Refresh keeps the original sign-in time.
	w = call(t, r, "POST", "/api/auth/refresh", lr.Token, "")
	if w.Code != 200 {
		t.Fatalf("refresh: %d", w.Code)
	}
	var rr map[string]string
	json.Unmarshal(w.Body.Bytes(), &rr)
	if claimsOf(t, rr["token"])["auth_time"] != c["auth_time"] {
		t.Fatal("refresh changed auth_time")
	}
}

func TestRefreshNeverPassesMaxAge(t *testing.T) {
	db, _, r := authTestEnv(t)
	now := time.Now()
	old := now.Add(-authtoken.MaxAge + 2*time.Hour) // signed in almost 90 days ago
	tok, _ := authtoken.Issue(portalTestSecret, 1, "arno", currentHash(t, db), old, now.Add(-time.Hour))
	w := call(t, r, "POST", "/api/auth/refresh", tok, "")
	if w.Code != 200 {
		t.Fatalf("refresh: %d", w.Code)
	}
	var rr map[string]string
	json.Unmarshal(w.Body.Bytes(), &rr)
	exp := time.Unix(int64(claimsOf(t, rr["token"])["exp"].(float64)), 0)
	if exp.After(old.Add(authtoken.MaxAge).Add(time.Second)) {
		t.Fatalf("refreshed token runs past the 90 day cap: %v", exp)
	}
}

func currentHash(t *testing.T, db *sql.DB) string {
	t.Helper()
	var h string
	if err := db.QueryRow(`SELECT password_hash FROM admin_users WHERE id = 1`).Scan(&h); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestPasswordChangeEndsOtherSessions(t *testing.T) {
	_, _, r := authTestEnv(t)
	login := func() string {
		w := call(t, r, "POST", "/api/auth/login", "", `{"username":"arno","password":"geheim123"}`)
		var lr LoginResponse
		json.Unmarshal(w.Body.Bytes(), &lr)
		return lr.Token
	}
	phone, laptop := login(), login()
	if w := call(t, r, "GET", "/api/ping", phone, ""); w.Code != 204 {
		t.Fatalf("phone before: %d", w.Code)
	}
	// Wrong old password: 403, so the app does not sign the user out.
	if w := call(t, r, "POST", "/api/auth/change-password", laptop, `{"old_password":"falsch","new_password":"neu12345"}`); w.Code != http.StatusForbidden {
		t.Fatalf("wrong old password: %d", w.Code)
	}
	w := call(t, r, "POST", "/api/auth/change-password", laptop, `{"old_password":"geheim123","new_password":"neu12345"}`)
	if w.Code != 200 {
		t.Fatalf("change: %d %s", w.Code, w.Body)
	}
	var cr map[string]string
	json.Unmarshal(w.Body.Bytes(), &cr)
	if w := call(t, r, "GET", "/api/ping", phone, ""); w.Code != 401 {
		t.Fatalf("phone after password change: %d, want 401", w.Code)
	}
	if w := call(t, r, "GET", "/api/ping", laptop, ""); w.Code != 401 {
		t.Fatalf("old laptop token after password change: %d, want 401", w.Code)
	}
	if w := call(t, r, "GET", "/api/ping", cr["token"], ""); w.Code != 204 {
		t.Fatalf("new token: %d", w.Code)
	}
}

func TestLegacyTokenStillAccepted(t *testing.T) {
	_, _, r := authTestEnv(t)
	legacy, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": 1, "username": "arno", "exp": time.Now().Add(7 * 24 * time.Hour).Unix(),
	}).SignedString([]byte(portalTestSecret))
	if w := call(t, r, "GET", "/api/ping", legacy, ""); w.Code != 204 {
		t.Fatalf("token from before the update: %d", w.Code)
	}
	w := call(t, r, "POST", "/api/auth/refresh", legacy, "")
	var rr map[string]string
	json.Unmarshal(w.Body.Bytes(), &rr)
	if claimsOf(t, rr["token"])["pwv"] == nil {
		t.Fatal("refreshed legacy token has no pwv")
	}
}

func TestDeletedUserLosesAccess(t *testing.T) {
	db, h, r := authTestEnv(t)
	tok, _ := authtoken.Issue(portalTestSecret, 1, "arno", currentHash(t, db), time.Now(), time.Now())
	db.Exec(`DELETE FROM admin_users WHERE id = 1`)
	h.forgetStamp(1)
	if w := call(t, r, "GET", "/api/ping", tok, ""); w.Code != 401 {
		t.Fatalf("deleted user: %d", w.Code)
	}
}
