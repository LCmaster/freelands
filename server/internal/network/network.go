package network

import (
	"context"
	"encoding/json"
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
	"github.com/LCmaster/freelands/server/internal/progression"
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

var (
	ErrAlreadyStarted     = errors.New("network: already started")
	ErrAlreadyStopped     = errors.New("network: already stopped")
	ErrShutdownIncomplete = errors.New("network: shutdown incomplete")
	ErrShutdownTimeout    = errors.New("network: shutdown timed out")
)

type networkState uint8

const (
	networkStateIdle networkState = iota
	networkStateStarting
	networkStateStarted
	networkStateStopped
)

type ShutdownStatus struct {
	ShuttingDown       bool
	Quiescent          bool
	HTTPQuiesced       bool
	WSQuiesced         bool
	Unsubscribed       bool
	ActiveWSConns      int
	ActiveHTTPRequests int
}

type Options struct {
	Name              string
	Version           string
	Host              string
	Port              int
	Listener          net.Listener
	AllowedOrigins    []string
	APIEndpoint       string
	WebsocketEndpoint string
	ReadHeaderTimeout time.Duration
	IdleTimeout       time.Duration
	WSAuthTimeout     time.Duration
	WSWriteTimeout    time.Duration
	WSSendBufferSize  int
	MaxConnections     int
	TickRateHz         int
	DataDir            string
	ProgressionCatalog *progression.Catalog
	Logger             *logger.Logger
}

type Network struct {
	host           string
	port           int
	logger         *logger.Logger
	health         *healthHandler
	info           *infoHandler
	hub            *hub
	ws             *wsHandler
	httpServer     *http.Server
	customListener net.Listener
	listen         func(network, address string) (net.Listener, error)
	readyCh        chan struct{}
	readyOnce      sync.Once

	mu           sync.Mutex
	listener     net.Listener
	unsubs       []func()
	started      bool
	state        networkState
	httpQuiesced atomic.Bool
	unsubbed     atomic.Bool

	httpMu          sync.RWMutex
	httpClosed      bool
	activeHTTP      int
	httpWG          sync.WaitGroup
	httpQuiescedCh  chan struct{}
	httpQuiesceOnce sync.Once
}

func New(opts Options, bus *events.Bus, authSvc AuthService, charSvc CharacterService) *Network {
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
	charH := NewCharacterHandler(charSvc)
	adapter := newGameAdapter(clientHub, bus, log)
	wsH := newWSHandler(wsConfig{
		allowedOrigins: opts.AllowedOrigins,
		authTimeout:    opts.WSAuthTimeout,
		writeTimeout:   opts.WSWriteTimeout,
		sendBufferSize: opts.WSSendBufferSize,
		tickRateHz:     opts.TickRateHz,
		maxConns:       maxConnections,
	}, clientHub, bus, adapter, authSvc, charSvc, log)

	apiPrefix := strings.TrimRight(apiEndpoint, "/")
	mux := http.NewServeMux()
	mux.Handle("GET "+apiPrefix+"/info", loggingMiddleware(log, info))
	mux.Handle("GET "+apiPrefix+"/health", loggingMiddleware(log, health))
	mux.Handle("POST "+apiPrefix+"/auth/register", loggingMiddleware(log, http.HandlerFunc(authH.handleRegister)))
	mux.Handle("POST "+apiPrefix+"/auth/login", loggingMiddleware(log, http.HandlerFunc(authH.handleLogin)))
	mux.Handle("POST "+apiPrefix+"/auth/logout", loggingMiddleware(log, authMiddleware(authSvc, http.HandlerFunc(authH.handleLogout))))
	mux.Handle("GET "+apiPrefix+"/auth/me", loggingMiddleware(log, authMiddleware(authSvc, http.HandlerFunc(authH.handleMe))))
	mux.Handle("GET "+apiPrefix+"/characters", loggingMiddleware(log, authMiddleware(authSvc, http.HandlerFunc(charH.handleGetCharacters))))
	mux.Handle("POST "+apiPrefix+"/characters", loggingMiddleware(log, authMiddleware(authSvc, http.HandlerFunc(charH.handleCreateCharacter))))
	mux.Handle("GET "+apiPrefix+"/progression/catalog", loggingMiddleware(log, newProgressionCatalogHandler(opts.ProgressionCatalog)))
	mux.Handle("GET "+apiPrefix+"/stages/{slug}/visual.glb", loggingMiddleware(log, newStageVisualAssetHandler(opts.DataDir)))
	mux.Handle("GET "+wsEndpoint, wsH)

	n := &Network{
		host:           opts.Host,
		port:           opts.Port,
		logger:         log,
		health:         health,
		info:           info,
		hub:            clientHub,
		ws:             wsH,
		customListener: opts.Listener,
		listen:         net.Listen,
		readyCh:        make(chan struct{}),
		httpQuiescedCh: make(chan struct{}),
		unsubs:         adapter.subscribe(),
	}
	n.httpServer = &http.Server{
		Addr:              fmt.Sprintf("%s:%d", opts.Host, opts.Port),
		Handler:           n.trackHTTP(corsMiddleware(opts.AllowedOrigins, mux)),
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}
	return n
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

// Ready returns a channel closed once Start has bound the listener and Network is ready.
func (n *Network) Ready() <-chan struct{} {
	return n.readyCh
}

func (n *Network) SetAuthTimeout(d time.Duration) {
	n.ws.SetAuthTimeout(d)
}

func (n *Network) Start(ctx context.Context) error {
	n.mu.Lock()
	switch n.state {
	case networkStateStopped:
		n.mu.Unlock()
		return ErrAlreadyStopped
	case networkStateStarting, networkStateStarted:
		n.mu.Unlock()
		return ErrAlreadyStarted
	}
	n.state = networkStateStarting
	listener := n.customListener
	listenFn := n.listen
	n.mu.Unlock()

	if listenFn == nil {
		listenFn = net.Listen
	}

	n.logger.Info(
		"Starting HTTP server",
		logger.String("host", n.host),
		logger.Int("port", n.port),
	)

	if listener == nil {
		var err error
		listener, err = listenFn("tcp", n.httpServer.Addr)
		if err != nil {
			n.mu.Lock()
			if n.state == networkStateStarting {
				n.state = networkStateIdle
			}
			n.mu.Unlock()
			return err
		}
	}

	n.mu.Lock()
	if n.state != networkStateStarting {
		n.mu.Unlock()
		_ = listener.Close()
		return ErrAlreadyStopped
	}
	n.listener = listener
	n.started = true
	n.state = networkStateStarted
	n.mu.Unlock()

	n.readyOnce.Do(func() { close(n.readyCh) })
	n.health.SetStartTime(time.Now())
	return nil
}

func (n *Network) Run(ctx context.Context) error {
	n.mu.Lock()
	started := n.started
	stopped := n.state == networkStateStopped
	listener := n.listener
	n.mu.Unlock()
	if !started {
		return errors.New("network: server not started")
	}
	if stopped || listener == nil {
		return nil
	}

	n.logger.Info("HTTP server listening", logger.String("addr", listener.Addr().String()))
	err := n.httpServer.Serve(listener)
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Stop rejects new HTTP and WebSocket connections, shuts down the HTTP server, waits for
// active HTTP requests and WebSocket handlers (including deferred SessionDisconnected
// publications) to finish, unsubscribes from the bus, and closes the listener.
//
// Returning nil guarantees Network is fully quiescent: no new handlers can be admitted,
// all tracked HTTP and WS handlers have exited, and no further SessionConnected/SessionDisconnected
// events can be published. Returning ErrShutdownIncomplete (wrapping ErrShutdownTimeout only when
// triggered by ctx deadline expiration; explicit context cancellation and other errors wrap
// ErrShutdownIncomplete without ErrShutdownTimeout) means handlers may still be unwinding or
// listener cleanup failed.
func (n *Network) Stop(ctx context.Context) error {
	n.mu.Lock()
	n.state = networkStateStopped
	n.mu.Unlock()

	n.beginHTTPShutdown()
	n.ws.beginShutdown()
	httpErr := n.httpServer.Shutdown(ctx)
	if httpErr != nil {
		_ = n.httpServer.Close()
	}
	wsErr := n.ws.waitQuiescent(ctx)
	httpDrainErr := n.waitHTTPQuiescent(ctx)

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
	var closeErr error
	if listener != nil {
		if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			closeErr = err
		}
	}
	if httpErr == nil && httpDrainErr == nil && closeErr == nil {
		n.httpQuiesced.Store(true)
	}

	if httpErr != nil || wsErr != nil || httpDrainErr != nil || closeErr != nil {
		joined := errors.Join(wsErr, httpErr, httpDrainErr, closeErr)
		timedOut := errors.Is(httpErr, context.DeadlineExceeded) ||
			errors.Is(wsErr, context.DeadlineExceeded) ||
			errors.Is(httpDrainErr, context.DeadlineExceeded)
		if timedOut {
			return fmt.Errorf("%w: %w: %w", ErrShutdownIncomplete, ErrShutdownTimeout, joined)
		}
		return fmt.Errorf("%w: %w", ErrShutdownIncomplete, joined)
	}
	return nil
}

// ShutdownStatus returns a point-in-time snapshot of Network shutdown and quiescence state.
func (n *Network) ShutdownStatus() ShutdownStatus {
	n.httpMu.RLock()
	httpClosed := n.httpClosed
	activeHTTP := n.activeHTTP
	n.httpMu.RUnlock()

	wsActive := n.ws.activeCount()
	nonWSHTTP := activeHTTP - wsActive
	if nonWSHTTP < 0 {
		nonWSHTTP = 0
	}
	httpQuiesced := n.httpQuiesced.Load() && n.isHTTPDrained()
	wsQuiesced := n.ws.isQuiescent()
	unsubbed := n.unsubbed.Load()

	return ShutdownStatus{
		ShuttingDown:       httpClosed,
		Quiescent:          wsQuiesced && httpQuiesced && unsubbed,
		HTTPQuiesced:       httpQuiesced,
		WSQuiesced:         wsQuiesced,
		Unsubscribed:       unsubbed,
		ActiveWSConns:      wsActive,
		ActiveHTTPRequests: nonWSHTTP,
	}
}

// IsQuiescent reports whether Network has rejected new HTTP/WS admissions,
// shut down its HTTP server cleanly, drained all tracked HTTP and WS handlers,
// and detached its bus subscriptions.
func (n *Network) IsQuiescent() bool {
	return n.ShutdownStatus().Quiescent
}

func (n *Network) trackHTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.httpMu.Lock()
		if n.httpClosed {
			n.httpMu.Unlock()
			http.Error(w, "server shutting down", http.StatusServiceUnavailable)
			return
		}
		n.activeHTTP++
		n.httpWG.Add(1)
		n.httpMu.Unlock()

		defer func() {
			n.httpMu.Lock()
			if n.activeHTTP > 0 {
				n.activeHTTP--
			}
			n.httpMu.Unlock()
			n.httpWG.Done()
		}()

		next.ServeHTTP(w, r)
	})
}

func (n *Network) beginHTTPShutdown() {
	n.httpMu.Lock()
	n.httpClosed = true
	n.httpMu.Unlock()

	n.httpQuiesceOnce.Do(func() {
		go func() {
			n.httpWG.Wait()
			close(n.httpQuiescedCh)
		}()
	})
}

func (n *Network) waitHTTPQuiescent(ctx context.Context) error {
	select {
	case <-n.httpQuiescedCh:
		return nil
	default:
	}

	select {
	case <-n.httpQuiescedCh:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (n *Network) isHTTPDrained() bool {
	n.httpMu.RLock()
	closed := n.httpClosed
	n.httpMu.RUnlock()
	if !closed {
		return false
	}
	select {
	case <-n.httpQuiescedCh:
		return true
	default:
		return false
	}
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

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, HTTPErrorResponse{Error: msg})
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxAuthBodyBytes)
	return json.NewDecoder(r.Body).Decode(dst)
}
