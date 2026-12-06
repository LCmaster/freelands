package network

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network/protocol"
	ws "github.com/coder/websocket"
)

type ConnectionHandler interface {
	OnConnect(id ClientID)
	OnMessage(ctx context.Context, id ClientID, msg protocol.Message)
	OnDisconnect(id ClientID)
}

type wsHandler struct {
	acceptOpts *ws.AcceptOptions
	hub        *hub
	logger     *logger.Logger

	mu      sync.RWMutex
	handler ConnectionHandler
}

func newWSHandler(allowedOrigins []string, hub *hub, handler ConnectionHandler, log *logger.Logger) *wsHandler {
	if log == nil {
		log = logger.Nop()
	}
	return &wsHandler{
		acceptOpts: buildAcceptOptions(allowedOrigins),
		hub:        hub,
		logger:     log,
		handler:    handler,
	}
}

func (h *wsHandler) SetHandler(handler ConnectionHandler) {
	h.mu.Lock()
	h.handler = handler
	h.mu.Unlock()
}

func (h *wsHandler) getHandler() ConnectionHandler {
	h.mu.RLock()
	handler := h.handler
	h.mu.RUnlock()
	return handler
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
	if h.hub.IsClosed() {
		http.Error(w, "server shutting down", http.StatusServiceUnavailable)
		return
	}

	connLog := h.logger.With(logger.String("remote_addr", r.RemoteAddr))
	wsConn, err := ws.Accept(w, r, h.acceptOpts)
	if err != nil {
		connLog.Error("Failed to upgrade WebSocket connection", logger.Err(err))
		return
	}

	c := newClient(wsConn, connLog)
	if !h.hub.Add(c) {
		_ = wsConn.Close(ws.StatusGoingAway, "server shutting down")
		return
	}

	if handler := h.getHandler(); handler != nil {
		handler.OnConnect(c.id)
	}
	defer func() {
		h.hub.Remove(c.id)
		if handler := h.getHandler(); handler != nil {
			handler.OnDisconnect(c.id)
		}
	}()

	c.logger.Info("WebSocket connection established")
	c.run(r.Context(), func(ctx context.Context, msg protocol.Message) {
		if handler := h.getHandler(); handler != nil {
			handler.OnMessage(ctx, c.id, msg)
		}
	})
	c.logger.Info("WebSocket connection closed")
}
