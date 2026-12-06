package network

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
	ws "github.com/coder/websocket"
	"github.com/google/uuid"
)

const (
	defaultAuthTimeout         = 5 * time.Second
	authWriteTimeout           = 1 * time.Second
	defaultHandshakeTickRateHz = 20
)

type wsConfig struct {
	allowedOrigins []string
	authTimeout    time.Duration
	writeTimeout   time.Duration
	sendBufferSize int
	tickRateHz     int
}

type wsHandler struct {
	acceptOpts     *ws.AcceptOptions
	hub            *hub
	bus            *events.Bus
	adapter        *gameAdapter
	auth           AuthService
	logger         *logger.Logger
	writeTimeout   time.Duration
	sendBufferSize int
	tickRateHz     int
	stopCtx        context.Context
	cancelStop     context.CancelFunc

	mu          sync.RWMutex
	authTimeout time.Duration
	closed      bool
	wg          sync.WaitGroup
}

func newWSHandler(cfg wsConfig, hub *hub, bus *events.Bus, adapter *gameAdapter, authSvc AuthService, log *logger.Logger) *wsHandler {
	if log == nil {
		log = logger.Nop()
	}
	authTimeout := cfg.authTimeout
	if authTimeout <= 0 {
		authTimeout = defaultAuthTimeout
	}
	tickRateHz := cfg.tickRateHz
	if tickRateHz <= 0 {
		tickRateHz = defaultHandshakeTickRateHz
	}

	stopCtx, cancelStop := context.WithCancel(context.Background())

	return &wsHandler{
		acceptOpts:     buildAcceptOptions(cfg.allowedOrigins),
		hub:            hub,
		bus:            bus,
		adapter:        adapter,
		auth:           authSvc,
		logger:         log,
		writeTimeout:   cfg.writeTimeout,
		sendBufferSize: cfg.sendBufferSize,
		tickRateHz:     tickRateHz,
		stopCtx:        stopCtx,
		cancelStop:     cancelStop,
		authTimeout:    authTimeout,
	}
}

func (h *wsHandler) SetAuthTimeout(d time.Duration) {
	if d <= 0 {
		return
	}
	h.mu.Lock()
	h.authTimeout = d
	h.mu.Unlock()
}

func (h *wsHandler) getAuthTimeout() time.Duration {
	h.mu.RLock()
	d := h.authTimeout
	h.mu.RUnlock()
	return d
}

func (h *wsHandler) trackConn() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.hub.IsClosed() || h.auth == nil {
		return false
	}
	h.wg.Add(1)
	return true
}

// closeAndWait tears down all active WebSocket handlers and waits until their
// defers (including ClientDisconnected publication) complete before returning.
func (h *wsHandler) closeAndWait(ctx context.Context) error {
	h.mu.Lock()
	h.closed = true
	h.mu.Unlock()

	h.cancelStop()
	h.hub.CloseAll()

	done := make(chan struct{})
	go func() {
		h.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func buildAcceptOptions(allowedOrigins []string) *ws.AcceptOptions {
	var patterns []string
	for _, raw := range allowedOrigins {
		origin := strings.TrimSpace(raw)
		if origin == "" {
			continue
		}
		if origin == "*" {
			return &ws.AcceptOptions{InsecureSkipVerify: true}
		}
		if u, err := url.Parse(origin); err == nil && u.Host != "" {
			patterns = append(patterns, u.Host)
		} else {
			patterns = append(patterns, origin)
		}
	}
	return &ws.AcceptOptions{OriginPatterns: patterns}
}

func (h *wsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.trackConn() {
		http.Error(w, "server shutting down", http.StatusServiceUnavailable)
		return
	}
	defer h.wg.Done()

	connCtx, cancelConn := context.WithCancel(r.Context())
	defer cancelConn()
	unlinkStop := context.AfterFunc(h.stopCtx, cancelConn)
	defer unlinkStop()

	connLog := h.logger.With(logger.String("remote_addr", r.RemoteAddr))
	wsConn, err := ws.Accept(w, r, h.acceptOpts)
	if err != nil {
		connLog.Error("Failed to upgrade WebSocket connection", logger.Err(err))
		return
	}

	identity, reqID, ok := h.authenticate(connCtx, wsConn, connLog)
	if !ok {
		wsConn.CloseNow()
		return
	}

	c := newClient(wsConn, identity, h.writeTimeout, h.sendBufferSize, connLog)
	if !h.hub.Add(c) {
		_ = wsConn.Close(ws.StatusGoingAway, "server shutting down")
		return
	}

	resp, err := protocol.NewResponse(protocol.ActionHandshake, reqID, protocol.HandshakeResponsePayload{
		Success:         true,
		PlayerID:        identity.AccountID.String(),
		PlayerName:      identity.Username,
		ProtocolVersion: protocol.ProtocolVersion,
		TickRateHz:      h.tickRateHz,
	})
	if err != nil {
		h.hub.Remove(c.id)
		_ = wsConn.Close(ws.StatusInternalError, "handshake response failed")
		return
	}
	c.send(resp)

	h.bus.Publish(netevents.SessionConnected{
		SessionID: c.id,
		AccountID: uuid.UUID(identity.AccountID),
		Username:  identity.Username,
	})
	defer func() {
		h.hub.Remove(c.id)
		h.bus.Publish(netevents.SessionDisconnected{
			SessionID: c.id,
			AccountID: uuid.UUID(identity.AccountID),
		})
	}()

	c.logger.Info("WebSocket connection established")
	c.run(connCtx, func(_ context.Context, msg protocol.Message) {
		h.adapter.handleInbound(c.id, msg)
	})
	c.logger.Info("WebSocket connection closed")
}

func (h *wsHandler) authenticate(parentCtx context.Context, conn *ws.Conn, log *logger.Logger) (auth.Identity, string, bool) {
	conn.SetReadLimit(protocol.MaxMessageSize)

	timerDone := make(chan struct{})
	timer := time.AfterFunc(h.getAuthTimeout(), func() {
		defer close(timerDone)
		log.Debug("WebSocket authentication timed out")
		writeDirectMsg(parentCtx, conn, protocol.NewError("", protocol.ErrAuthTimeout, "Authentication timed out."))
		_ = conn.Close(ws.StatusPolicyViolation, "authentication timeout")
	})
	stopTimer := func() {
		if !timer.Stop() {
			<-timerDone
		}
	}

	for {
		msgType, data, err := conn.Read(parentCtx)
		if err != nil {
			stopTimer()
			return auth.Identity{}, "", false
		}

		if msgType != ws.MessageText {
			continue
		}

		msg, err := protocol.Decode(data)
		if err != nil {
			var perr *protocol.ProtocolError
			if errors.As(err, &perr) {
				writeDirectMsg(parentCtx, conn, perr.ToMessage(""))
			}
			continue
		}

		if msg.Type != protocol.MsgRequest {
			writeDirectMsg(parentCtx, conn, protocol.NewError(msg.RequestID, protocol.ErrInvalidMessage, "Expected a request message."))
			continue
		}

		if msg.Action != protocol.ActionHandshake {
			writeDirectMsg(parentCtx, conn, protocol.NewError(msg.RequestID, protocol.ErrHandshakeRequired, "Handshake is required before sending messages."))
			continue
		}

		payload, err := protocol.DecodePayload[protocol.HandshakeRequestPayload](msg)
		if err != nil {
			var perr *protocol.ProtocolError
			if errors.As(err, &perr) {
				writeDirectMsg(parentCtx, conn, perr.ToMessage(msg.RequestID))
			}
			continue
		}

		identity, err := h.auth.ValidateToken(parentCtx, payload.Token)
		if err != nil {
			stopTimer()
			log.Debug("Rejected WebSocket handshake token", logger.Err(err))
			writeDirectMsg(parentCtx, conn, protocol.NewError(msg.RequestID, protocol.ErrUnauthorized, "Invalid or expired authentication token."))
			_ = conn.Close(ws.StatusPolicyViolation, "unauthorized")
			return auth.Identity{}, "", false
		}

		if !timer.Stop() {
			<-timerDone
			return auth.Identity{}, "", false
		}

		return identity, msg.RequestID, true
	}
}

func writeDirectMsg(parentCtx context.Context, conn *ws.Conn, msg protocol.Message) {
	data, err := msg.Marshal()
	if err != nil {
		return
	}
	writeCtx, cancel := context.WithTimeout(parentCtx, authWriteTimeout)
	defer cancel()
	_ = conn.Write(writeCtx, ws.MessageText, data)
}
