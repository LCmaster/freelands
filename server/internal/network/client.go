package network

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
	ws "github.com/coder/websocket"
)

const (
	defaultSendBufferSize = 64
	defaultWriteTimeout   = 5 * time.Second
	defaultPingInterval   = 15 * time.Second
	defaultPongTimeout    = 5 * time.Second
)

type client struct {
	id           netevents.SessionID
	identity     auth.Identity
	character    character.Character
	conn         *ws.Conn
	logger       *logger.Logger
	writeTimeout time.Duration

	reliable  chan protocol.Message
	snapshots chan protocol.Message

	mu          sync.Mutex
	cancel      context.CancelFunc
	closed      bool
	closeCode   ws.StatusCode
	closeReason string
	closeMsg    *protocol.Message
}

func newClient(conn *ws.Conn, identity auth.Identity, character character.Character, writeTimeout time.Duration, sendBufferSize int, log *logger.Logger) *client {
	if log == nil {
		log = logger.Nop()
	}
	if writeTimeout <= 0 {
		writeTimeout = defaultWriteTimeout
	}
	if sendBufferSize <= 0 {
		sendBufferSize = defaultSendBufferSize
	}

	newID := netevents.NewSessionID()
	conn.SetReadLimit(protocol.MaxMessageSize)

	return &client{
		id:           newID,
		identity:     identity,
		character:    character,
		conn:         conn,
		logger:       log.With(logger.String("client_id", newID.String()), logger.String("account_id", identity.AccountID.String()), logger.String("character_id", character.ID.String())),
		writeTimeout: writeTimeout,
		reliable:     make(chan protocol.Message, sendBufferSize),
		snapshots:    make(chan protocol.Message, 1),
	}
}

func (c *client) run(parentCtx context.Context, onMessage func(ctx context.Context, msg protocol.Message)) {
	ctx, cancel := context.WithCancel(parentCtx)
	defer cancel()

	c.mu.Lock()
	if c.closed {
		code, reason, finalMsg := c.closeCode, c.closeReason, c.closeMsg
		c.mu.Unlock()
		if finalMsg != nil {
			_ = c.write(parentCtx, *finalMsg)
		}
		_ = c.conn.Close(code, reason)
		return
	}
	c.cancel = cancel
	c.mu.Unlock()

	defer func() { _ = c.conn.CloseNow() }()

	keepAliveDone := make(chan struct{})
	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		defer cancel()
		c.writePump(ctx)
	}()

	go func() {
		defer close(keepAliveDone)
		c.keepAlive(ctx, cancel)
	}()

	c.readPump(ctx, onMessage)

	cancel()
	<-writeDone
	<-keepAliveDone

	if code, reason, finalMsg, closed := c.closeStatus(); closed {
		if finalMsg != nil {
			_ = c.write(parentCtx, *finalMsg)
		}
		_ = c.conn.Close(code, reason)
		return
	}
	_ = c.conn.Close(ws.StatusNormalClosure, "")
}

func (c *client) keepAlive(ctx context.Context, cancel context.CancelFunc) {
	ticker := time.NewTicker(defaultPingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pingCtx, pingCancel := context.WithTimeout(ctx, defaultPongTimeout)
			err := c.conn.Ping(pingCtx)
			pingCancel()

			if err != nil {
				if ctx.Err() == nil {
					c.logger.Warn("WebSocket heartbeat failed", logger.Err(err))
					cancel()
				}
				return
			}
		}
	}
}

// close requests connection shutdown without performing blocking network I/O.
func (c *client) close() {
	c.closeWith(ws.StatusGoingAway, "server shutting down")
}

func (c *client) closeWith(code ws.StatusCode, reason string) {
	c.closeWithMessage(code, reason, nil)
}

func (c *client) closeWithError(code ws.StatusCode, reason string, msg protocol.Message) {
	c.closeWithMessage(code, reason, &msg)
}

func (c *client) closeWithMessage(code ws.StatusCode, reason string, msg *protocol.Message) {
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		c.closeCode = code
		c.closeReason = reason
		c.closeMsg = msg
	}
	cancel := c.cancel
	c.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (c *client) closeStatus() (ws.StatusCode, string, *protocol.Message, bool) {
	c.mu.Lock()
	closed, code, reason, msg := c.closed, c.closeCode, c.closeReason, c.closeMsg
	c.mu.Unlock()
	return code, reason, msg, closed
}

func (c *client) readPump(ctx context.Context, onMessage func(ctx context.Context, msg protocol.Message)) {
	for {
		messageType, data, err := c.conn.Read(ctx)
		if err != nil {
			switch ws.CloseStatus(err) {
			case ws.StatusNormalClosure, ws.StatusGoingAway:
				c.logger.Info("WebSocket closed by client")
			default:
				if ctx.Err() == nil {
					c.logger.Warn("WebSocket read failed", logger.Err(err))
				}
			}
			return
		}

		if messageType != ws.MessageText {
			c.logger.Warn("Unexpected WebSocket message type", logger.Int("type", int(messageType)))
			continue
		}

		msg, err := protocol.Decode(data)
		if err != nil {
			var perr *protocol.ProtocolError
			if errors.As(err, &perr) {
				c.send(perr.ToMessage(""))
			}
			c.logger.Debug("Rejected invalid protocol message", logger.Err(err))
			continue
		}

		if onMessage != nil {
			onMessage(ctx, msg)
		}
	}
}

func (c *client) writePump(ctx context.Context) {
	for {
		// Prioritize reliable messages over droppable snapshots.
		var msg protocol.Message
		select {
		case <-ctx.Done():
			return
		case msg = <-c.reliable:
		default:
			select {
			case <-ctx.Done():
				return
			case msg = <-c.reliable:
			case msg = <-c.snapshots:
			}
		}

		if err := c.write(ctx, msg); err != nil {
			c.logger.Warn("WebSocket write failed", logger.String("action", msg.Action.String()), logger.Err(err))
			return
		}
	}
}

func (c *client) write(ctx context.Context, msg protocol.Message) error {
	data, err := msg.Marshal()
	if err != nil {
		c.logger.Error("Failed to marshal outbound message", logger.String("action", msg.Action.String()), logger.Err(err))
		return nil
	}

	writeCtx, cancel := context.WithTimeout(ctx, c.writeTimeout)
	defer cancel()

	return c.conn.Write(writeCtx, ws.MessageText, data)
}

func (c *client) send(msg protocol.Message) bool {
	select {
	case c.reliable <- msg:
		return true
	default:
		c.logger.Warn("Reliable send buffer full, disconnecting slow client", logger.String("action", msg.Action.String()))
		c.close()
		return false
	}
}

func (c *client) sendSnapshot(msg protocol.Message) {
	select {
	case c.snapshots <- msg:
	default:
		select {
		case <-c.snapshots:
		default:
		}
		select {
		case c.snapshots <- msg:
		default:
		}
	}
}
