package network

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/LCmaster/freelands/server/internal/config"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network/protocol"
)

const (
	httpReadHeaderTimeout = 5 * time.Second
	httpIdleTimeout       = 60 * time.Second
)

type Network struct {
	cfg        config.ServerConfig
	logger     *logger.Logger
	health     *healthHandler
	info       *infoHandler
	hub        *hub
	ws         *wsHandler
	httpServer *http.Server

	mu       sync.Mutex
	listener net.Listener
}

func New(cfg config.ServerConfig, handler ConnectionHandler, log *logger.Logger) *Network {
	if log == nil {
		log = logger.Nop()
	}

	health := &healthHandler{}
	info := &infoHandler{
		Name:                      "Freelands",
		Version:                   "0.1.0",
		ProtocolVersion:           protocol.ProtocolVersion,
		SupportedProtocolVersions: []string{protocol.ProtocolVersion},
		HttpEndpoint:              "/api",
		WebsocketEndpoint:         "/ws",
	}
	clientHub := newHub()
	wsH := newWSHandler(cfg.AllowedOrigins, clientHub, handler, log)

	mux := http.NewServeMux()
	mux.Handle("GET /api/info", loggingMiddleware(log, info))
	mux.Handle("GET /api/health", loggingMiddleware(log, health))
	mux.Handle("GET /ws", wsH)

	return &Network{
		cfg:    cfg,
		logger: log,
		health: health,
		info:   info,
		hub:    clientHub,
		ws:     wsH,
		httpServer: &http.Server{
			Addr:              fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
			Handler:           corsMiddleware(cfg.AllowedOrigins, mux),
			ReadHeaderTimeout: httpReadHeaderTimeout,
			IdleTimeout:       httpIdleTimeout,
		},
	}
}

func (n *Network) SetHandler(handler ConnectionHandler) {
	n.ws.SetHandler(handler)
}

func (n *Network) Start(ctx context.Context) error {
	n.logger.Info(
		"Starting HTTP server",
		logger.String("host", n.cfg.Host),
		logger.Int("port", n.cfg.Port),
		logger.Duration("shutdownTimeout", n.cfg.ShutdownTimeout),
	)

	listener, err := net.Listen("tcp", n.httpServer.Addr)
	if err != nil {
		return err
	}

	n.mu.Lock()
	n.listener = listener
	n.mu.Unlock()

	n.health.SetStartTime(time.Now())
	return nil
}

func (n *Network) Run(ctx context.Context) error {
	n.mu.Lock()
	listener := n.listener
	n.mu.Unlock()
	if listener == nil {
		return errors.New("network: server not started")
	}

	n.logger.Info("HTTP server listening", logger.String("addr", listener.Addr().String()))
	err := n.httpServer.Serve(listener)
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (n *Network) Stop(ctx context.Context) error {
	n.hub.CloseAll()
	err := n.httpServer.Shutdown(ctx)

	n.mu.Lock()
	listener := n.listener
	n.listener = nil
	n.mu.Unlock()
	if listener != nil {
		_ = listener.Close()
	}
	return err
}

func (n *Network) Addr() string {
	n.mu.Lock()
	listener := n.listener
	n.mu.Unlock()
	if listener == nil {
		return ""
	}
	return listener.Addr().String()
}

func (n *Network) Send(id ClientID, msg protocol.Message) bool {
	return n.hub.Send(id, msg)
}

func (n *Network) SendSnapshot(id ClientID, msg protocol.Message) {
	n.hub.SendSnapshot(id, msg)
}

func (n *Network) Disconnect(id ClientID) {
	n.hub.Remove(id)
}

func (n *Network) ClientCount() int {
	return n.hub.Count()
}
