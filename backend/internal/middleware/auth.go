// Package middleware holds HTTP middleware: checks that run
// before a request reaches a handler.
package middleware

import (
	"encoding/json"
	"net/http"
)

// RequireTeam is the badge check: every /api/v1 request must carry
// an X-Team header, or it gets a 401. This is a stub: later it will
// check roles, not just presence.
func RequireTeam(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Team") == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "missing X-Team header"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
