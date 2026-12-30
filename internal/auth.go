package internal

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

const (
	headerAuthorization = "Authorization"
	headerAdminToken    = "X-Admin-Token"
	bearerPrefix        = "Bearer "
)

// checkAdminToken validates the admin token when one is configured.
func checkAdminToken(r *http.Request, token string) bool {
	if token == "" {
		return true
	}

	if candidate := r.Header.Get(headerAdminToken); candidate != "" {
		if subtle.ConstantTimeCompare([]byte(candidate), []byte(token)) == 1 {
			return true
		}
	}

	auth := r.Header.Get(headerAuthorization)
	if strings.HasPrefix(auth, bearerPrefix) {
		candidate := strings.TrimPrefix(auth, bearerPrefix)
		if subtle.ConstantTimeCompare([]byte(candidate), []byte(token)) == 1 {
			return true
		}
	}

	return false
}

// requireAdminToken wraps next with token authentication.
func requireAdminToken(next http.Handler, token string) http.Handler {
	if token == "" {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !checkAdminToken(r, token) {
			writeText(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}
