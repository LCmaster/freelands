package network

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network/protocol"
	ws "github.com/coder/websocket"
	"github.com/google/uuid"
)

const (
	writeTimeout   = 5 * time.Second
	sendBufferSize = 64
)

type ClientID uuid.UUID

func NewClientID() ClientID {
	return ClientID(uuid.New())
}

func (id ClientID) String() string {
	return uuid.UUID(id).String()
}

type client struct {
	id     ClientID
	conn   *ws.Conn
	logger *logger.Logger

	reliable  chan protocol.Message
	snapshots chan protocol.Message

	mu     sync.Mutex
	cancel context.CancelFunc
	closed bool
}

func newClient(conn *ws.Conn, log *logger.Logger) *client {
	if log == nil {
		log = logger.Nop()
	}
	newID := NewClientID()
	conn.SetReadLimit(protocol.MaxMessageSize)

	return &client{
		id:        newID,
		conn:      conn,
		logger:    log.With(logger.String("client_id", newID.String())),
		reliable:  make(chan protocol.Message, sendBufferSize),
		snapshots: make(chan protocol.Message, 1),
	}
}

func (c *client) run(parentCtx context.Context, onMessage func(ctx context.Context, msg protocol.Message)) {
	ctx, cancel := context.WithCancel(parentCtx)
	defer cancel()

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		_ = c.conn.Close(ws.StatusGoingAway, "server shutting down")
		return
	}
	c.cancel = cancel
	c.mu.Unlock()

	defer c.conn.CloseNow()

	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		defer cancel()
		c.writePump(ctx)
	}()

	c.readPump(ctx, onMessage)

	cancel()
	<-writeDone

	if c.isClosed() {
		_ = c.conn.Close(ws.StatusGoingAway, "server shutting down")
		return
	}
	_ = c.conn.Close(ws.StatusNormalClosure, "")
}

// close requests connection shutdown without performing blocking network I/O.
func (c *client) close() {
	c.mu.Lock()
	c.closed = true
	cancel := c.cancel
	c.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (c *client) isClosed() bool {
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	return closed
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
			c.logger.Warn("WebSocket write failed", logger.String("action", msg.Action), logger.Err(err))
			return
		}
	}
}

func (c *client) write(ctx context.Context, msg protocol.Message) error {
	data, err := msg.Marshal()
	if err != nil {
		c.logger.Error("Failed to marshal outbound message", logger.String("action", msg.Action), logger.Err(err))
		return nil
	}

	writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	return c.conn.Write(writeCtx, ws.MessageText, data)
}

func (c *client) send(msg protocol.Message) bool {
	select {
	case c.reliable <- msg:
		return true
	default:
		c.logger.Warn("Reliable send buffer full, disconnecting slow client", logger.String("action", msg.Action))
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
