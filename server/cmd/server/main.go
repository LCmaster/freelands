package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/server"
	"github.com/alexflint/go-arg"
	"github.com/gorilla/websocket"
	"github.com/joho/godotenv"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type HealthResponse struct {
	Status        string  `json:"status"`
	UptimeSeconds float64 `json:"uptimeSeconds"`
}

func initLogger(logLevel, format string) {
	var level slog.Level
	switch strings.ToLower(strings.TrimSpace(logLevel)) {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{
		Level:     level,
		AddSource: level == slog.LevelDebug,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey && strings.ToLower(format) != "json" {
				return slog.String(slog.TimeKey, a.Value.Time().Format("15:04:05.000"))
			}

			if a.Key == slog.SourceKey {
				source, ok := a.Value.Any().(*slog.Source)
				if ok && source != nil {
					shortFile := filepath.Base(source.File)
					return slog.String(slog.SourceKey, fmt.Sprintf("%s:%d", shortFile, source.Line))
				}
			}
			return a
		},
	}

	handler := func() slog.Handler {
		if strings.ToLower(format) == "json" {
			return slog.NewJSONHandler(os.Stdout, opts)
		} else {
			return slog.NewTextHandler(os.Stdout, opts)
		}
	}()

	slog.SetDefault(slog.New(handler))
}

func main() {
	_ = godotenv.Load(".env")
	_ = godotenv.Load("server/.env")

	var serverConfig server.ServerConfig
	arg.MustParse(&serverConfig)

	initLogger(serverConfig.LogLevel, serverConfig.LogFormat)
	//TODO: Initialize database

	slog.Info(
		"Starting HTTP server",
		slog.String("host", serverConfig.Host),
		slog.Int("port", serverConfig.Port),
		slog.Duration("shutdownTimeout", serverConfig.ShutdownTimeout),
	)

	startTime := time.Now()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		uptime := time.Since(startTime).Seconds()
		res := HealthResponse{
			Status:        "ok",
			UptimeSeconds: uptime,
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(res)
	})
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			slog.Error("Failed to upgrade WebSocket connection", slog.Any("error", err.Error()))
			return
		}
		defer conn.Close()

		slog.Info("WebSocket connection established", slog.Any("remoteAddr", conn.RemoteAddr()))
	})

	handler := server.CorsMiddleware(serverConfig.AllowedOrigins, mux)
	handler = logger.LoggingMiddleware(handler)

	serverAddr := fmt.Sprintf("%s:%d", serverConfig.Host, serverConfig.Port)
	httpServer := &http.Server{
		Addr:    serverAddr,
		Handler: handler,
	}

	go func() {
		slog.Info("Server is running...", slog.String("addr", serverAddr))
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("Server failed to start", slog.Any("error", err.Error()))
			os.Exit(1)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	<-ctx.Done()

	slog.Info("Shutdown signal received...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), serverConfig.ShutdownTimeout)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		slog.Error("Server forced to shutdown", slog.Any("error", err.Error()))
		os.Exit(1)
	}

	slog.Info("Server stopped")
}
