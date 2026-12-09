package api

import (
	"log"
	"net/http"
	"strings"
	"time"

	"gateway/internal/token"
	"gateway/internal/userid"
)

// Logging пишет метод, путь и длительность запроса.
func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.RequestURI(), time.Since(start).Round(time.Millisecond))
	})
}

// RequireAuth пропускает регистрацию, вход и /ping. Остальные запросы ждут Bearer JWT.
func RequireAuth(secret string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPublic(r) {
			next.ServeHTTP(w, r)
			return
		}
		header := r.Header.Get("Authorization")
		raw, ok := strings.CutPrefix(header, "Bearer ")
		raw = strings.TrimSpace(raw)
		if !ok || raw == "" {
			writeError(w, http.StatusUnauthorized, "нужна авторизация")
			return
		}
		userID, err := token.Parse(raw, []byte(secret))
		if err != nil {
			writeError(w, http.StatusUnauthorized, "токен недействителен")
			return
		}
		next.ServeHTTP(w, r.WithContext(userid.With(r.Context(), userID)))
	})
}

func isPublic(r *http.Request) bool {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/ping":
		return true
	case r.Method == http.MethodPost && r.URL.Path == "/api/auth/register":
		return true
	case r.Method == http.MethodPost && r.URL.Path == "/api/auth/login":
		return true
	default:
		return false
	}
}
