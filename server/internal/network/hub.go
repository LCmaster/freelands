package network

import (
	"sync"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
	ws "github.com/coder/websocket"
)

type hub struct {
	mu        sync.RWMutex
	clients   map[events.ClientID]*client
	byAccount map[auth.AccountID]*client
	closed    bool
}

func newHub() *hub {
	return &hub{
		clients:   make(map[events.ClientID]*client),
		byAccount: make(map[auth.AccountID]*client),
	}
}

func (h *hub) Add(c *client) bool {
	if c == nil {
		return false
	}

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return false
	}
	prev := h.byAccount[c.identity.AccountID]
	if prev != nil {
		delete(h.clients, prev.id)
		delete(h.byAccount, prev.identity.AccountID)
	}
	h.clients[c.id] = c
	h.byAccount[c.identity.AccountID] = c
	h.mu.Unlock()

	if prev != nil {
		prev.closeWith(ws.StatusPolicyViolation, "logged in from another location")
	}
	return true
}

func (h *hub) Remove(id events.ClientID) {
	h.mu.Lock()
	c := h.clients[id]
	if c != nil {
		delete(h.clients, id)
		// Only remove byAccount if this client is still the active session for that account.
		if h.byAccount[c.identity.AccountID] == c {
			delete(h.byAccount, c.identity.AccountID)
		}
	}
	h.mu.Unlock()

	if c != nil {
		c.close()
	}
}

func (h *hub) DisconnectAccount(accountID auth.AccountID) {
	h.mu.Lock()
	c := h.byAccount[accountID]
	if c != nil {
		delete(h.byAccount, accountID)
		delete(h.clients, c.id)
	}
	h.mu.Unlock()

	if c != nil {
		c.closeWith(ws.StatusNormalClosure, "logged out")
	}
}

func (h *hub) Send(id events.ClientID, msg protocol.Message) bool {
	h.mu.RLock()
	c := h.clients[id]
	h.mu.RUnlock()

	if c == nil {
		return false
	}
	return c.send(msg)
}

func (h *hub) SendSnapshot(id events.ClientID, msg protocol.Message) {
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
	h.byAccount = nil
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
