package network

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
)

const (
	defaultAppName           = "Freelands"
	defaultAppVersion        = "0.1.0"
	defaultAPIEndpoint       = "/api"
	defaultWebsocketEndpoint = "/ws"
	defaultReadHeaderTimeout = 5 * time.Second
	defaultIdleTimeout       = 60 * time.Second
	defaultMaxConnections    = 512
)

var ErrShutdownIncomplete = errors.New("network: shutdown incomplete")

type Options struct {
	Name              string
	Version           string
	Host              string
	Port              int
	AllowedOrigins    []string
	APIEndpoint       string
	WebsocketEndpoint string
	ReadHeaderTimeout time.Duration
	IdleTimeout       time.Duration
	WSAuthTimeout     time.Duration
	WSWriteTimeout    time.Duration
	WSSendBufferSize  int
	MaxConnections    int
	TickRateHz        int
	Logger            *logger.Logger
}

type Network struct {
	host       string
	port       int
	logger     *logger.Logger
	health     *healthHandler
	info       *infoHandler
	hub        *hub
	ws         *wsHandler
	httpServer *http.Server

	mu           sync.Mutex
	listener     net.Listener
	unsubs       []func()
	httpQuiesced atomic.Bool
	unsubbed     atomic.Bool
}

func New(opts Options, bus *events.Bus, authSvc AuthService) *Network {
	log := opts.Logger
	if log == nil {
		log = logger.Nop()
	}

	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = defaultAppName
	}
	version := strings.TrimSpace(opts.Version)
	if version == "" {
		version = defaultAppVersion
	}

	apiEndpoint := normalizePath(opts.APIEndpoint, defaultAPIEndpoint)
	wsEndpoint := normalizePath(opts.WebsocketEndpoint, defaultWebsocketEndpoint)

	readHeaderTimeout := opts.ReadHeaderTimeout
	if readHeaderTimeout <= 0 {
		readHeaderTimeout = defaultReadHeaderTimeout
	}
	idleTimeout := opts.IdleTimeout
	if idleTimeout <= 0 {
		idleTimeout = defaultIdleTimeout
	}
	maxConnections := opts.MaxConnections
	if maxConnections <= 0 {
		maxConnections = defaultMaxConnections
	}

	health := &healthHandler{}
	info := &infoHandler{
		Name:                      name,
		Version:                   version,
		ProtocolVersion:           protocol.ProtocolVersion,
		SupportedProtocolVersions: []string{protocol.ProtocolVersion},
		HttpEndpoint:              apiEndpoint,
		WebsocketEndpoint:         wsEndpoint,
	}

	clientHub := newHub()
	authH := newAuthHandler(authSvc, clientHub)
	adapter := newGameAdapter(clientHub, bus, log)
	wsH := newWSHandler(wsConfig{
		allowedOrigins: opts.AllowedOrigins,
		authTimeout:    opts.WSAuthTimeout,
		writeTimeout:   opts.WSWriteTimeout,
		sendBufferSize: opts.WSSendBufferSize,
		tickRateHz:     opts.TickRateHz,
		maxConns:       maxConnections,
	}, clientHub, bus, adapter, authSvc, log)

	apiPrefix := strings.TrimRight(apiEndpoint, "/")
	mux := http.NewServeMux()
	mux.Handle("GET "+apiPrefix+"/info", loggingMiddleware(log, info))
	mux.Handle("GET "+apiPrefix+"/health", loggingMiddleware(log, health))
	mux.Handle("POST "+apiPrefix+"/auth/register", loggingMiddleware(log, http.HandlerFunc(authH.handleRegister)))
	mux.Handle("POST "+apiPrefix+"/auth/login", loggingMiddleware(log, http.HandlerFunc(authH.handleLogin)))
	mux.Handle("POST "+apiPrefix+"/auth/logout", loggingMiddleware(log, http.HandlerFunc(authH.handleLogout)))
	mux.Handle("GET "+wsEndpoint, wsH)

	return &Network{
		host:   opts.Host,
		port:   opts.Port,
		logger: log,
		health: health,
		info:   info,
		hub:    clientHub,
		ws:     wsH,
		unsubs: adapter.subscribe(),
		httpServer: &http.Server{
			Addr:              fmt.Sprintf("%s:%d", opts.Host, opts.Port),
			Handler:           corsMiddleware(opts.AllowedOrigins, mux),
			ReadHeaderTimeout: readHeaderTimeout,
			IdleTimeout:       idleTimeout,
		},
	}
}

func normalizePath(raw, fallback string) string {
	p := strings.TrimSpace(raw)
	if p == "" {
		return fallback
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
		if p == "" {
			p = "/"
		}
	}
	return p
}

func (n *Network) SetAuthTimeout(d time.Duration) {
	n.ws.SetAuthTimeout(d)
}

func (n *Network) Start(ctx context.Context) error {
	n.logger.Info(
		"Starting HTTP server",
		logger.String("host", n.host),
		logger.Int("port", n.port),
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

// Stop rejects new WebSocket connections, shuts down the HTTP server, waits for
// active WebSocket handlers (and deferred SessionDisconnected publications) to finish,
// unsubscribes from the bus, and closes the listener.
//
// Returning nil guarantees Network is fully quiescent: no new handlers can be admitted,
// all tracked handlers have exited, and no further SessionConnected/SessionDisconnected
// events can be published. Returning ErrShutdownIncomplete means ctx expired before full
// quiescence; callers must treat graceful disconnect delivery as unguaranteed.
func (n *Network) Stop(ctx context.Context) error {
	n.ws.beginShutdown()
	httpErr := n.httpServer.Shutdown(ctx)
	if httpErr == nil {
		n.httpQuiesced.Store(true)
	} else {
		_ = n.httpServer.Close()
	}
	wsErr := n.ws.waitQuiescent(ctx)

	n.mu.Lock()
	unsubs := n.unsubs
	n.unsubs = nil
	listener := n.listener
	n.listener = nil
	n.mu.Unlock()

	for _, unsub := range unsubs {
		unsub()
	}
	n.unsubbed.Store(true)
	if listener != nil {
		_ = listener.Close()
	}

	if httpErr != nil || wsErr != nil {
		return fmt.Errorf("%w: %w", ErrShutdownIncomplete, errors.Join(wsErr, httpErr))
	}
	return nil
}

// IsQuiescent reports whether Network has rejected new WS admissions,
// shut down its HTTP server cleanly, drained all tracked WS handlers, and
// detached its bus subscriptions.
func (n *Network) IsQuiescent() bool {
	return n.ws.isQuiescent() && n.httpQuiesced.Load() && n.unsubbed.Load()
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

func (n *Network) Disconnect(id netevents.SessionID) {
	n.hub.Remove(id)
}

func (n *Network) DisconnectAccount(id auth.AccountID) {
	n.hub.DisconnectAccount(id)
}

func (n *Network) ClientCount() int {
	return n.hub.Count()
}
