package network

import (
	"sync"

	"github.com/LCmaster/freelands/server/internal/network/protocol"
)

type hub struct {
	mu      sync.RWMutex
	clients map[ClientID]*client
	closed  bool
}

func newHub() *hub {
	return &hub{
		clients: make(map[ClientID]*client),
	}
}

func (h *hub) Add(c *client) bool {
	if c == nil {
		return false
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		return false
	}
	h.clients[c.id] = c
	return true
}

func (h *hub) Remove(id ClientID) {
	h.mu.Lock()
	c := h.clients[id]
	delete(h.clients, id)
	h.mu.Unlock()

	if c != nil {
		c.close()
	}
}

func (h *hub) Send(id ClientID, msg protocol.Message) bool {
	h.mu.RLock()
	c := h.clients[id]
	h.mu.RUnlock()

	if c == nil {
		return false
	}
	return c.send(msg)
}

func (h *hub) SendSnapshot(id ClientID, msg protocol.Message) {
	h.mu.RLock()
	c := h.clients[id]
	h.mu.RUnlock()

	if c != nil {
		c.sendSnapshot(msg)
	}
}

func (h *hub) CloseAll() {
	h.mu.Lock()
	h.closed = true
	clients := h.clients
	h.clients = nil
	h.mu.Unlock()

	for _, c := range clients {
		if c != nil {
			c.close()
		}
	}
}

func (h *hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return len(h.clients)
}

func (h *hub) IsClosed() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return h.closed
}
