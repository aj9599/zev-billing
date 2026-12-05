package handlers

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/aj9599/zev-billing/backend/database"
	"github.com/aj9599/zev-billing/backend/middleware"
	"github.com/gorilla/mux"
)

func TestFirstTimeSetup(t *testing.T) {
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "s.db")+"?_foreign_keys=ON")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	// A fresh database has no admin account (no more admin / admin123).
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM admin_users`).Scan(&n)
	if n != 0 {
		t.Fatalf("fresh install has %d admin accounts, want 0", n)
	}

	h := NewAuthHandler(db, portalTestSecret)
	r := mux.NewRouter()
	r.HandleFunc("/api/auth/login", h.Login).Methods("POST")
	r.HandleFunc("/api/auth/setup", h.SetupStatus).Methods("GET")
	r.HandleFunc("/api/auth/setup", h.Setup).Methods("POST")
	api := r.PathPrefix("/api").Subrouter()
	api.Use(middleware.AuthMiddleware(portalTestSecret, h.SessionValid))

	if w := call(t, r, "GET", "/api/auth/setup", "", ""); w.Body.String() != "{\"needed\":true}\n" {
		t.Fatalf("status before setup: %s", w.Body.String())
	}
	if w := call(t, r, "POST", "/api/auth/setup", "", `{"username":"arno","password":"kurz"}`); w.Code != 400 {
		t.Fatalf("short password: %d", w.Code)
	}
	if w := call(t, r, "POST", "/api/auth/setup", "", `{"username":"portal:x@y.ch","password":"langgenug1"}`); w.Code != 400 {
		t.Fatalf("portal name: %d", w.Code)
	}
	w := call(t, r, "POST", "/api/auth/setup", "", `{"username":" arno ","password":"langgenug1"}`)
	if w.Code != 200 {
		t.Fatalf("setup: %d %s", w.Code, w.Body.String())
	}
	var resp LoginResponse
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Token == "" || resp.User.Username != "arno" {
		t.Fatalf("setup response: %+v", resp)
	}
	// Second setup is refused and does not touch the account.
	if w := call(t, r, "POST", "/api/auth/setup", "", `{"username":"evil","password":"langgenug2"}`); w.Code != 409 {
		t.Fatalf("second setup: %d", w.Code)
	}
	if w := call(t, r, "GET", "/api/auth/setup", "", ""); w.Body.String() != "{\"needed\":false}\n" {
		t.Fatalf("status after setup: %s", w.Body.String())
	}
	if w := call(t, r, "POST", "/api/auth/login", "", `{"username":"arno","password":"langgenug1"}`); w.Code != 200 {
		t.Fatalf("login after setup: %d", w.Code)
	}
	// Migrations on restart must not seed a default account again.
	if err := database.RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	db.QueryRow(`SELECT COUNT(*) FROM admin_users`).Scan(&n)
	if n != 1 {
		t.Fatalf("after restart %d accounts, want 1", n)
	}
}
