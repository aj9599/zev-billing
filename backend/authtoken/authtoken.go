// Package authtoken issues and reads the admin app's login tokens (JWT).
//
// A login stays valid while the app is used: each token lives IdleTTL and the
// app swaps it for a fresh one at least every RefreshAfter. After MaxAge from
// the original sign-in the user has to sign in again. Changing the password
// ends every other session at once (claim "pwv", checked on each request).
package authtoken

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// IdleTTL is how long a login lasts without the app being used.
	IdleTTL = 30 * 24 * time.Hour
	// MaxAge is the longest a login lasts after the password was typed (or
	// the user came in through mein-zev.ch), however often it is renewed.
	MaxAge = 90 * 24 * time.Hour
	// RefreshAfter is how old a token gets before the app renews it.
	RefreshAfter = 12 * time.Hour
)

// PasswordStamp is a short fingerprint of a password hash. It changes when the
// password changes, which invalidates all tokens issued before.
func PasswordStamp(passwordHash string) string {
	sum := sha256.Sum256([]byte("zev-pwv:" + passwordHash))
	return hex.EncodeToString(sum[:6])
}

// Issue signs an admin token. authTime is when the user originally signed in;
// the token never outlives authTime+MaxAge.
func Issue(secret string, userID int, username, passwordHash string, authTime, now time.Time) (string, error) {
	if authTime.IsZero() || authTime.After(now) {
		authTime = now
	}
	exp := now.Add(IdleTTL)
	if limit := authTime.Add(MaxAge); exp.After(limit) {
		exp = limit
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id":   userID,
		"username":  username,
		"iat":       now.Unix(),
		"exp":       exp.Unix(),
		"auth_time": authTime.Unix(),
		"pwv":       PasswordStamp(passwordHash),
	}).SignedString([]byte(secret))
}

// AuthTime reads the original sign-in time from token claims. Tokens from
// before this field existed count from now (they were at most 7 days old).
func AuthTime(claims jwt.MapClaims, now time.Time) time.Time {
	if v, ok := claims["auth_time"].(float64); ok && v > 0 {
		return time.Unix(int64(v), 0)
	}
	return now
}
