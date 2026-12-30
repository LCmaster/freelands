package network

import (
	"errors"
	"fmt"
	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/protocol"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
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
	Name               string
	Version            string
	Host               string
	Port               int
	Listener           net.Listener
	AllowedOrigins     []string
	APIEndpoint        string
	WebsocketEndpoint  string
	ReadHeaderTimeout  time.Duration
	IdleTimeout        time.Duration
	WSAuthTimeout      time.Duration
	WSWriteTimeout     time.Duration
	WSSendBufferSize   int
	MaxConnections     int
	TickRateHz         int
	DataDir            string
	ProgressionCatalog *progression.Catalog
	AppearanceCatalog  *character.AppearanceCatalog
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
	charH := NewCharacterHandler(charSvc, clientHub)
	charH.appearanceCatalog = opts.AppearanceCatalog
	adapter := newGameAdapter(clientHub, bus, log)
	wsH := newWSHandler(wsConfig{
		allowedOrigins: opts.AllowedOrigins,
		authTimeout:    opts.WSAuthTimeout,
		writeTimeout:   opts.WSWriteTimeout,
		sendBufferSize: opts.WSSendBufferSize,
		tickRateHz:     opts.TickRateHz,
		maxConns:       maxConnections,
	}, clientHub, bus, adapter, authSvc, charSvc, log)
	mux := buildHTTPMux(apiEndpoint, wsEndpoint, info, health, authH, charH, authSvc, wsH, opts, log)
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
