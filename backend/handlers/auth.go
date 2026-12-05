package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/aj9599/zev-billing/backend/authtoken"
	"github.com/aj9599/zev-billing/backend/middleware"
	"github.com/aj9599/zev-billing/backend/models"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

const (
	// defaultAdminPassword is the seeded admin password. Logging in with it
	// flags the session so the UI can force a change.
	defaultAdminPassword = "admin123"

	// Login brute-force throttle: after maxLoginFails failures from one IP
	// within loginFailWindow, further attempts are blocked until the window
	// elapses from the last failure.
	maxLoginFails   = 5
	loginFailWindow = 15 * time.Minute
)

// loginLimiter is a tiny in-memory per-IP failed-login throttle. Suitable for a
// single-instance self-hosted deployment; resets on restart.
type loginLimiter struct {
	mu       sync.Mutex
	attempts map[string]*loginAttempt
}

type loginAttempt struct {
	fails   int
	last    time.Time
	blocked time.Time // zero = not blocked
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{attempts: map[string]*loginAttempt{}}
}

// retryAfter returns >0 if the IP is currently blocked, giving the wait time.
func (l *loginLimiter) retryAfter(ip string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.attempts[ip]
	if a == nil || a.blocked.IsZero() {
		return 0
	}
	if now.Before(a.blocked) {
		return a.blocked.Sub(now)
	}
	return 0
}

func (l *loginLimiter) recordFailure(ip string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	// Opportunistic prune so the map can't grow unbounded.
	for k, v := range l.attempts {
		if now.Sub(v.last) > 2*loginFailWindow {
			delete(l.attempts, k)
		}
	}
	a := l.attempts[ip]
	if a == nil {
		a = &loginAttempt{}
		l.attempts[ip] = a
	}
	// A fresh window resets the count.
	if now.Sub(a.last) > loginFailWindow {
		a.fails = 0
		a.blocked = time.Time{}
	}
	a.fails++
	a.last = now
	if a.fails >= maxLoginFails {
		a.blocked = now.Add(loginFailWindow)
	}
}

func (l *loginLimiter) reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, ip)
}

type AuthHandler struct {
	db        *sql.DB
	jwtSecret string
	limiter   *loginLimiter

	stampMu sync.Mutex
	stamps  map[int]cachedStamp // user id -> password fingerprint
}

// cachedStamp avoids a database read on every API request.
type cachedStamp struct {
	stamp  string
	exists bool
	at     time.Time
}

// stampCacheTTL bounds how long a removed user's token keeps working when the
// removal did not go through this handler (password changes clear the cache).
const stampCacheTTL = time.Minute

func NewAuthHandler(db *sql.DB, jwtSecret string) *AuthHandler {
	return &AuthHandler{db: db, jwtSecret: jwtSecret, limiter: newLoginLimiter(), stamps: map[int]cachedStamp{}}
}

// SessionValid is the admin session check for middleware.AuthMiddleware: the
// user must still exist and, for tokens that carry one, the password
// fingerprint must match the current password.
func (h *AuthHandler) SessionValid(userID int, pwv string) bool {
	now := time.Now()
	h.stampMu.Lock()
	c, ok := h.stamps[userID]
	h.stampMu.Unlock()
	if !ok || now.Sub(c.at) > stampCacheTTL {
		var hash string
		err := h.db.QueryRow("SELECT password_hash FROM admin_users WHERE id = ?", userID).Scan(&hash)
		if err != nil && err != sql.ErrNoRows {
			// Database hiccup: do not log people out over it.
			log.Printf("[AUTH] session check for user %d: %v", userID, err)
			return true
		}
		c = cachedStamp{exists: err == nil, at: now}
		if c.exists {
			c.stamp = authtoken.PasswordStamp(hash)
		}
		h.stampMu.Lock()
		h.stamps[userID] = c
		h.stampMu.Unlock()
	}
	if !c.exists {
		return false
	}
	return pwv == "" || pwv == c.stamp
}

func (h *AuthHandler) forgetStamp(userID int) {
	h.stampMu.Lock()
	delete(h.stamps, userID)
	h.stampMu.Unlock()
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type LoginResponse struct {
	Token              string           `json:"token"`
	User               models.AdminUser `json:"user"`
	MustChangePassword bool             `json:"must_change_password"`
}

type ChangePasswordRequest struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

func (h *AuthHandler) logToDatabase(action, details, ip string) {
	_, err := h.db.Exec(`
		INSERT INTO admin_logs (action, details, ip_address)
		VALUES (?, ?, ?)
	`, action, details, ip)
	if err != nil {
		log.Printf("[AUTH] Failed to write admin log: %v", err)
	}
}

func getClientIP(r *http.Request) string {
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return ip
	}
	if ip := r.Header.Get("X-Forwarded-For"); ip != "" {
		return ip
	}
	return r.RemoteAddr
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	clientIP := getClientIP(r)
	now := time.Now()

	// Brute-force throttle: reject early if this IP is currently locked out.
	if wait := h.limiter.retryAfter(clientIP, now); wait > 0 {
		secs := int(wait.Seconds()) + 1
		log.Printf("[AUTH] Login throttled for %s (%ds remaining)", clientIP, secs)
		h.logToDatabase("Login Throttled", fmt.Sprintf("Too many attempts from %s", clientIP), clientIP)
		w.Header().Set("Retry-After", fmt.Sprintf("%d", secs))
		http.Error(w, "Too many failed login attempts. Try again later.", http.StatusTooManyRequests)
		return
	}

	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	var user models.AdminUser
	err := h.db.QueryRow(`
		SELECT id, username, password_hash, created_at, updated_at
		FROM admin_users WHERE username = ?
	`, req.Username).Scan(&user.ID, &user.Username, &user.PasswordHash, &user.CreatedAt, &user.UpdatedAt)

	if err == sql.ErrNoRows {
		h.limiter.recordFailure(clientIP, now)
		log.Printf("[AUTH] Login failed: unknown user '%s' from %s", req.Username, clientIP)
		h.logToDatabase("Login Failed", fmt.Sprintf("Unknown user '%s'", req.Username), clientIP)
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	// Check password
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		h.limiter.recordFailure(clientIP, now)
		log.Printf("[AUTH] Login failed: wrong password for user '%s' from %s", req.Username, clientIP)
		h.logToDatabase("Login Failed", fmt.Sprintf("Wrong password for user '%s'", req.Username), clientIP)
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	// Successful auth — clear the failure counter for this IP.
	h.limiter.reset(clientIP)

	tokenString, err := authtoken.Issue(h.jwtSecret, user.ID, user.Username, user.PasswordHash, now, now)
	if err != nil {
		http.Error(w, "Failed to generate token", http.StatusInternalServerError)
		return
	}

	log.Printf("[AUTH] Login success: user '%s' from %s", user.Username, clientIP)
	h.logToDatabase("Login Success", fmt.Sprintf("User '%s' logged in", user.Username), clientIP)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(LoginResponse{
		Token:              tokenString,
		User:               user,
		MustChangePassword: req.Password == defaultAdminPassword,
	})
}

func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int)
	clientIP := getClientIP(r)

	var req ChangePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	// Get current password hash and username
	var currentHash, username string
	err := h.db.QueryRow("SELECT password_hash, username FROM admin_users WHERE id = ?", userID).Scan(&currentHash, &username)
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	// Verify old password
	if err := bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(req.OldPassword)); err != nil {
		log.Printf("[AUTH] Password change failed: wrong old password for user '%s'", username)
		h.logToDatabase("Password Change Failed", fmt.Sprintf("Wrong old password for user '%s'", username), clientIP)
		// 403, not 401: a typo here must not end the session.
		http.Error(w, "Invalid old password", http.StatusForbidden)
		return
	}

	// Hash new password
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "Failed to hash password", http.StatusInternalServerError)
		return
	}

	// Update password
	_, err = h.db.Exec(`
		UPDATE admin_users
		SET password_hash = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, string(newHash), userID)

	if err != nil {
		http.Error(w, "Failed to update password", http.StatusInternalServerError)
		return
	}

	h.forgetStamp(userID)
	log.Printf("[AUTH] Password changed successfully for user '%s'", username)
	h.logToDatabase("Password Changed", fmt.Sprintf("User '%s' changed password", username), clientIP)

	// Other devices are signed out by the new fingerprint; this one gets a
	// fresh token so it stays signed in.
	now := time.Now()
	tokenString, err := authtoken.Issue(h.jwtSecret, userID, username, string(newHash), now, now)
	if err != nil {
		http.Error(w, "Failed to generate token", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Password changed successfully", "token": tokenString})
}

// RefreshToken issues a new token for an authenticated user (sliding login):
// valid authtoken.IdleTTL from now, but never beyond authtoken.MaxAge after the
// original sign-in. The caller must already have a valid (non-expired) token.
func (h *AuthHandler) RefreshToken(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int)
	claims, _ := r.Context().Value(middleware.ClaimsKey).(jwt.MapClaims)

	// Verify user still exists
	var username, hash string
	err := h.db.QueryRow("SELECT username, password_hash FROM admin_users WHERE id = ?", userID).Scan(&username, &hash)
	if err != nil {
		http.Error(w, "User not found", http.StatusUnauthorized)
		return
	}

	now := time.Now()
	tokenString, err := authtoken.Issue(h.jwtSecret, userID, username, hash, authtoken.AuthTime(claims, now), now)
	if err != nil {
		http.Error(w, "Failed to generate token", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"token": tokenString})
}

// SetupRequest creates the first admin account on a fresh install.
type SetupRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// minSetupPasswordLen is the shortest password the first-time setup accepts.
const minSetupPasswordLen = 8

// setupNeeded reports whether no admin account exists yet.
func (h *AuthHandler) setupNeeded() (bool, error) {
	var count int
	if err := h.db.QueryRow("SELECT COUNT(*) FROM admin_users").Scan(&count); err != nil {
		return false, err
	}
	return count == 0, nil
}

// SetupStatus tells the login page whether to show the first-time setup
// (no admin account yet) instead of the sign-in form. Public.
func (h *AuthHandler) SetupStatus(w http.ResponseWriter, r *http.Request) {
	needed, err := h.setupNeeded()
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"needed": needed})
}

// Setup creates the first admin account and signs it in. It only works while
// no admin account exists; afterwards it answers 409, so it cannot be used to
// add or overwrite accounts. Public (there is nobody to sign in yet).
func (h *AuthHandler) Setup(w http.ResponseWriter, r *http.Request) {
	clientIP := getClientIP(r)

	var req SetupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || len(req.Username) > 64 || strings.HasPrefix(req.Username, "portal:") {
		http.Error(w, "Invalid user name", http.StatusBadRequest)
		return
	}
	if len(req.Password) < minSetupPasswordLen {
		http.Error(w, "Password too short", http.StatusBadRequest)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "Failed to hash password", http.StatusInternalServerError)
		return
	}

	// Insert only while the table is empty, in one statement, so two browsers
	// racing through the setup cannot both create an account.
	res, err := h.db.Exec(`
		INSERT INTO admin_users (username, password_hash)
		SELECT ?, ? WHERE NOT EXISTS (SELECT 1 FROM admin_users)
	`, req.Username, string(hash))
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.Error(w, "Setup already done", http.StatusConflict)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	var user models.AdminUser
	if err := h.db.QueryRow(`
		SELECT id, username, password_hash, created_at, updated_at
		FROM admin_users WHERE id = ?
	`, id).Scan(&user.ID, &user.Username, &user.PasswordHash, &user.CreatedAt, &user.UpdatedAt); err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	now := time.Now()
	tokenString, err := authtoken.Issue(h.jwtSecret, user.ID, user.Username, user.PasswordHash, now, now)
	if err != nil {
		http.Error(w, "Failed to generate token", http.StatusInternalServerError)
		return
	}

	log.Printf("[AUTH] First-time setup: admin '%s' created from %s", user.Username, clientIP)
	h.logToDatabase("Setup", fmt.Sprintf("First admin '%s' created", user.Username), clientIP)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(LoginResponse{Token: tokenString, User: user})
}
