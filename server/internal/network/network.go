package network

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	stdHttp "net/http"
	"time"

	"github.com/LCmaster/freelands/server/internal/config"
	"github.com/LCmaster/freelands/server/internal/dispatcher"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network/http"
	"github.com/LCmaster/freelands/server/internal/network/websocket"
)

type Network struct {
	config           config.Config
	reporter         *dispatcher.FailureReporter
	infoHandler      *http.InfoHandler
	healthHandler    *http.HealthHandler
	websocketHandler *websocket.WebsocketHandler
	dispatcher       *dispatcher.Dispatcher
	httpServer       *stdHttp.Server
}

func New(cfg config.Config, d *dispatcher.Dispatcher, reporter *dispatcher.FailureReporter) *Network {
	healthHandler := http.HealthHandler{}
	infoHandler := http.InfoHandler{
		Name:                      "Freelands",
		Version:                   "0.1.0",
		ProtocolVersion:           "1.0",
		SupportedProtocolVersions: []string{"1.0"},
		HttpEndpoint:              "/api",
		WebsocketEndpoint:         "/ws",
	}
	wsHandler := websocket.NewHandler(cfg.AllowedOrigins, nil)

	mux := stdHttp.NewServeMux()
	mux.Handle("GET /api/info", &infoHandler)
	mux.Handle("GET /api/health", &healthHandler)
	mux.Handle("GET /ws", wsHandler)

	handler := http.CorsMiddleware(cfg.AllowedOrigins, mux)
	handler = logger.LoggingMiddleware(handler)

	return &Network{
		config:           cfg,
		reporter:         reporter,
		infoHandler:      &infoHandler,
		healthHandler:    &healthHandler,
		websocketHandler: wsHandler,

		httpServer: &stdHttp.Server{
			Addr:    fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
			Handler: handler,
		},
		dispatcher: d,
	}
}

func (n *Network) Start(ctx context.Context) error {
	slog.Info(
		"Starting HTTP server",
		slog.String("host", n.config.Host),
		slog.Int("port", n.config.Port),
		slog.Duration("shutdownTimeout", n.config.ShutdownTimeout),
	)

	listener, err := net.Listen("tcp", n.httpServer.Addr)
	if err != nil {
		return err
	}

	n.healthHandler.SetStartTime(time.Now())
	go func() {
		slog.Info("HTTP server is running...", slog.String("addr", n.httpServer.Addr))
		err := n.httpServer.Serve(listener)
		if err != nil && !errors.Is(err, stdHttp.ErrServerClosed) {
			n.reporter.Report(err)
		}
	}()

	return nil
}
func (n *Network) Stop(ctx context.Context) error {
	n.websocketHandler.RemoveAll()
	return n.httpServer.Shutdown(ctx)
}
