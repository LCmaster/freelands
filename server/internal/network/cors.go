package network

import (
	"net/http"
	"strings"
)

func corsMiddleware(allowedOrigins []string, next http.Handler) http.Handler {
	allowedMap := make(map[string]bool, len(allowedOrigins))
	for _, raw := range allowedOrigins {
		if origin := strings.TrimSpace(raw); origin != "" {
			allowedMap[origin] = true
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		var allowOrigin string
		var allowCreds bool

		switch {
		case origin != "" && allowedMap[origin]:
			allowOrigin = origin
			allowCreds = true
		case allowedMap["*"]:
			allowOrigin = "*"
		}

		if allowOrigin != "" {
			w.Header().Set("Access-Control-Allow-Origin", allowOrigin)
			if allowOrigin != "*" {
				w.Header().Add("Vary", "Origin")
			}
			w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PUT, DELETE")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			if allowCreds {
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}
