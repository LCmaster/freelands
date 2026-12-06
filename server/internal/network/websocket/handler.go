package websocket

import (
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/LCmaster/freelands/server/internal/logger"
	ws "github.com/coder/websocket"
)

type WebsocketHandler struct {
	acceptOpts *ws.AcceptOptions
	onMessage  MessageHandler

	mu      sync.RWMutex
	clients map[ClientID]*Client
	closed  bool
}

func NewHandler(allowedOrigins []string, onMessage MessageHandler) *WebsocketHandler {
	return &WebsocketHandler{
		acceptOpts: buildAcceptOptions(allowedOrigins),
		onMessage:  onMessage,
		clients:    make(map[ClientID]*Client),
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

func (h *WebsocketHandler) AddClient(c *Client) bool {
	if c == nil {
		return false
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		return false
	}
	h.clients[c.ID] = c
	return true
}

func (h *WebsocketHandler) RemoveClient(id ClientID) {
	h.mu.Lock()
	c := h.clients[id]
	delete(h.clients, id)
	h.mu.Unlock()

	if c != nil {
		c.Close()
	}
}

func (h *WebsocketHandler) RemoveAll() {
	h.mu.Lock()
	h.closed = true
	clients := h.clients
	h.clients = nil
	h.mu.Unlock()

	for _, c := range clients {
		if c != nil {
			c.Close()
		}
	}
}

func (h *WebsocketHandler) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return len(h.clients)
}

func (h *WebsocketHandler) isClosed() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return h.closed
}

func (h *WebsocketHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if h.isClosed() {
		http.Error(w, "server shutting down", http.StatusServiceUnavailable)
		return
	}

	log := logger.FromContext(r.Context())
	wsConn, err := ws.Accept(w, r, h.acceptOpts)
	if err != nil {
		log.Error("Failed to upgrade WebSocket connection", slog.Any("error", err))
		return
	}

	client := NewClient(wsConn, log)
	if !h.AddClient(client) {
		_ = wsConn.Close(ws.StatusGoingAway, "server shutting down")
		return
	}
	defer h.RemoveClient(client.ID)

	client.Logger.Info("WebSocket connection established", slog.String("remote_addr", r.RemoteAddr))
	client.Run(r.Context(), h.onMessage)
	client.Logger.Info("WebSocket connection closed")
}
