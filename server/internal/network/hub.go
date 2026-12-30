package network

import (
	"sync"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
	ws "github.com/coder/websocket"
)

type hub struct {
	mu          sync.RWMutex
	clients     map[netevents.SessionID]*client
	byAccount   map[auth.AccountID]*client
	byCharacter map[character.CharacterID]*client
	pending     map[character.CharacterID]int
	deleting    map[character.CharacterID]bool
	closed      bool
}

func newHub() *hub {
	return &hub{
		clients:     make(map[netevents.SessionID]*client),
		byAccount:   make(map[auth.AccountID]*client),
		byCharacter: make(map[character.CharacterID]*client),
		pending:     make(map[character.CharacterID]int),
		deleting:    make(map[character.CharacterID]bool),
	}
}

func (h *hub) BeginAdmit(id character.CharacterID) bool {
	if id.IsNil() {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.deleting[id] {
		return false
	}
	h.pending[id]++
	return true
}

func (h *hub) CancelAdmit(id character.CharacterID) {
	if id.IsNil() {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pending[id] <= 1 {
		delete(h.pending, id)
	} else {
		h.pending[id]--
	}
}

func (h *hub) AddAdmitted(c *client) bool {
	if c == nil {
		return false
	}
	h.mu.Lock()
	if !c.character.ID.IsNil() {
		if h.pending[c.character.ID] <= 1 {
			delete(h.pending, c.character.ID)
		} else {
			h.pending[c.character.ID]--
		}
	}
	if h.closed {
		h.mu.Unlock()
		return false
	}
	prev := h.byAccount[c.identity.AccountID]
	if prev != nil {
		delete(h.clients, prev.id)
		delete(h.byAccount, prev.identity.AccountID)
		if !prev.character.ID.IsNil() && h.byCharacter[prev.character.ID] == prev {
			delete(h.byCharacter, prev.character.ID)
		}
	}
	h.clients[c.id] = c
	h.byAccount[c.identity.AccountID] = c
	if !c.character.ID.IsNil() {
		h.byCharacter[c.character.ID] = c
	}
	h.mu.Unlock()

	if prev != nil {
		prev.closeWith(ws.StatusPolicyViolation, "logged in from another location")
	}
	return true
}

func (h *hub) TryBeginDelete(id character.CharacterID) bool {
	if id.IsNil() {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.byCharacter[id] != nil || h.pending[id] > 0 || h.deleting[id] {
		return false
	}
	h.deleting[id] = true
	return true
}

func (h *hub) EndDelete(id character.CharacterID) {
	if id.IsNil() {
		return
	}
	h.mu.Lock()
	delete(h.deleting, id)
	h.mu.Unlock()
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
		if !prev.character.ID.IsNil() && h.byCharacter[prev.character.ID] == prev {
			delete(h.byCharacter, prev.character.ID)
		}
	}
	h.clients[c.id] = c
	h.byAccount[c.identity.AccountID] = c
	if !c.character.ID.IsNil() {
		h.byCharacter[c.character.ID] = c
	}
	h.mu.Unlock()

	if prev != nil {
		prev.closeWith(ws.StatusPolicyViolation, "logged in from another location")
	}
	return true
}

func (h *hub) detach(id netevents.SessionID) *client {
	h.mu.Lock()
	c := h.clients[id]
	if c != nil {
		delete(h.clients, id)
		// Only remove byAccount if this client is still the active session for that account.
		if h.byAccount[c.identity.AccountID] == c {
			delete(h.byAccount, c.identity.AccountID)
		}
		if !c.character.ID.IsNil() && h.byCharacter[c.character.ID] == c {
			delete(h.byCharacter, c.character.ID)
		}
	}
	h.mu.Unlock()
	return c
}

func (h *hub) Remove(id netevents.SessionID) {
	if c := h.detach(id); c != nil {
		c.close()
	}
}

func (h *hub) RejectSession(id netevents.SessionID, code ws.StatusCode, reason string, errMsg protocol.Message) {
	if c := h.detach(id); c != nil {
		c.closeWithError(code, reason, errMsg)
	}
}

func (h *hub) DisconnectAccount(accountID auth.AccountID) {
	h.mu.Lock()
	c := h.byAccount[accountID]
	if c != nil {
		delete(h.byAccount, accountID)
		delete(h.clients, c.id)
		if !c.character.ID.IsNil() && h.byCharacter[c.character.ID] == c {
			delete(h.byCharacter, c.character.ID)
		}
	}
	h.mu.Unlock()

	if c != nil {
		c.closeWith(ws.StatusNormalClosure, "logged out")
	}
}

func (h *hub) Send(id netevents.SessionID, msg protocol.Message) bool {
	h.mu.RLock()
	c := h.clients[id]
	h.mu.RUnlock()

	if c == nil {
		return false
	}
	return c.send(msg)
}

func (h *hub) SendSnapshot(id netevents.SessionID, msg protocol.Message) {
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
	h.byCharacter = nil
	h.pending = nil
	h.deleting = nil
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

func (h *hub) IsCharacterActive(id character.CharacterID) bool {
	if id.IsNil() {
		return false
	}
	h.mu.RLock()
	defer h.mu.RUnlock()

	return h.byCharacter[id] != nil || h.pending[id] > 0
}

func (h *hub) IsClosed() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return h.closed
}
