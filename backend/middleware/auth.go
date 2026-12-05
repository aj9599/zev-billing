package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

type contextKey string

const UserIDKey contextKey = "userID"

// ClaimsKey carries the admin token's claims (jwt.MapClaims), e.g. for refresh.
const ClaimsKey contextKey = "authClaims"

// AdminSessionCheck decides whether an admin token is still allowed: the user
// still exists and the password fingerprint ("pwv") matches. Tokens issued
// before the fingerprint existed pass an empty one.
type AdminSessionCheck func(userID int, pwv string) bool

// PortalUserIDKey carries the tenant's users.id for portal requests.
const PortalUserIDKey contextKey = "portalUserID"

func AuthMiddleware(jwtSecret string, check AdminSessionCheck) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			tokenString := strings.TrimPrefix(authHeader, "Bearer ")
			if tokenString == authHeader {
				http.Error(w, "Invalid authorization format", http.StatusUnauthorized)
				return
			}

			token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
				return []byte(jwtSecret), nil
			}, jwt.WithValidMethods([]string{"HS256"}))

			if err != nil || !token.Valid {
				http.Error(w, "Invalid token", http.StatusUnauthorized)
				return
			}

			claims, ok := token.Claims.(jwt.MapClaims)
			if !ok {
				http.Error(w, "Invalid token claims", http.StatusUnauthorized)
				return
			}

			// Tenant (portal) tokens must never reach admin API routes.
			if role, _ := claims["role"].(string); role == "tenant" {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}

			uid, ok := claims["user_id"].(float64)
			if !ok {
				http.Error(w, "Invalid token claims", http.StatusUnauthorized)
				return
			}
			userID := int(uid)
			pwv, _ := claims["pwv"].(string)
			if check != nil && !check(userID, pwv) {
				// Password changed or user removed: this login is over.
				http.Error(w, "Session expired", http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), UserIDKey, userID)
			ctx = context.WithValue(ctx, ClaimsKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// PortalSessionCheck decides whether a tenant session is still allowed (user
// active, access code unchanged). It gets the user id and the code fingerprint
// stored in the token.
type PortalSessionCheck func(userID int, fingerprint string) bool

// PortalMiddleware authenticates tenant portal requests. It requires a valid
// HS256 JWT with role="tenant", asks check whether the session is still
// allowed, and injects the tenant's users.id into the context. Admin tokens
// (no/other role) are rejected so the portal only ever serves tenants.
func PortalMiddleware(jwtSecret string, check PortalSessionCheck) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			tokenString := strings.TrimPrefix(authHeader, "Bearer ")
			if tokenString == authHeader {
				http.Error(w, "Invalid authorization format", http.StatusUnauthorized)
				return
			}

			token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
				return []byte(jwtSecret), nil
			}, jwt.WithValidMethods([]string{"HS256"}))
			if err != nil || !token.Valid {
				http.Error(w, "Invalid token", http.StatusUnauthorized)
				return
			}
			claims, ok := token.Claims.(jwt.MapClaims)
			if !ok {
				http.Error(w, "Invalid token claims", http.StatusUnauthorized)
				return
			}
			if role, _ := claims["role"].(string); role != "tenant" {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			uid, ok := claims["user_id"].(float64)
			if !ok {
				http.Error(w, "Invalid token claims", http.StatusUnauthorized)
				return
			}
			fp, _ := claims["ptv"].(string)
			if check == nil || !check(int(uid), fp) {
				// Code revoked/regenerated or tenant deactivated.
				http.Error(w, "Session expired", http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), PortalUserIDKey, int(uid))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
