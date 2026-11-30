package logger

import (
	"log/slog"
	"net/http"
	"time"
)

type statusResponseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusResponseWriter) WriteHeader(status int) {
	if !w.wroteHeader {
		w.status = status
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusResponseWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.wroteHeader = true
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap exposes the underlying http.ResponseWriter (required for http.Hijacker / WebSockets)
func (w *statusResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusResponseWriter{ResponseWriter: w, status: http.StatusOK}

		// Attach request-scoped logger to context
		reqLogger := slog.With(
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.String("remote_addr", r.RemoteAddr),
		)
		ctx := WithContext(r.Context(), reqLogger)

		next.ServeHTTP(sw, r.WithContext(ctx))

		duration := time.Since(start)
		attrs := []any{
			slog.Int("status", sw.status),
			slog.Duration("duration", duration),
		}

		switch {
		case sw.status >= 500:
			reqLogger.Error("HTTP request failed", attrs...)
		case sw.status >= 400:
			reqLogger.Warn("HTTP client error", attrs...)
		default:
			reqLogger.Info("HTTP request", attrs...)
		}
	})
}
