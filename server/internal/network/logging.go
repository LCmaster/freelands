package network

import (
	"net/http"
	"time"

	"github.com/LCmaster/freelands/server/internal/logger"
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

// Unwrap lets http.ResponseController access the underlying ResponseWriter.
func (w *statusResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func loggingMiddleware(log *logger.Logger, next http.Handler) http.Handler {
	if log == nil {
		log = logger.Nop()
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusResponseWriter{ResponseWriter: w, status: http.StatusOK}

		reqLogger := log.With(
			logger.String("method", r.Method),
			logger.String("path", r.URL.Path),
			logger.String("remote_addr", r.RemoteAddr),
		)
		ctx := logger.WithContext(r.Context(), reqLogger)

		next.ServeHTTP(sw, r.WithContext(ctx))

		duration := time.Since(start)
		fields := []logger.Field{
			logger.Int("status", sw.status),
			logger.Duration("duration", duration),
		}

		switch {
		case sw.status >= 500:
			reqLogger.Error("HTTP request failed", fields...)
		case sw.status >= 400:
			reqLogger.Warn("HTTP client error", fields...)
		default:
			reqLogger.Info("HTTP request", fields...)
		}
	})
}
