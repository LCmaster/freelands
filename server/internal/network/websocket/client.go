package websocket

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/LCmaster/freelands/server/internal/network/protocol"
	ws "github.com/coder/websocket"
	"github.com/google/uuid"
)

const (
	writeTimeout   = 5 * time.Second
	sendBufferSize = 64
)

type ClientID uuid.UUID

func (id ClientID) String() string {
	return uuid.UUID(id).String()
}

type MessageHandler func(ctx context.Context, client *Client, msg protocol.Message) error

type Client struct {
	ID         ClientID
	Connection *ws.Conn
	Logger     *slog.Logger

	Reliable  chan protocol.Message
	Snapshots chan protocol.Message

	mu     sync.Mutex
	cancel context.CancelFunc
	closed bool
}

func NewClient(conn *ws.Conn, logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.Default()
	}
	newID := ClientID(uuid.New())
	conn.SetReadLimit(protocol.MaxMessageSize)

	return &Client{
		ID:         newID,
		Connection: conn,
		Logger:     logger.With(slog.String("client_id", newID.String())),
		Reliable:   make(chan protocol.Message, sendBufferSize),
		Snapshots:  make(chan protocol.Message, 1),
	}
}

func (c *Client) Run(parentCtx context.Context, onMessage MessageHandler) {
	ctx, cancel := context.WithCancel(parentCtx)
	defer cancel()

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		_ = c.Connection.Close(ws.StatusGoingAway, "server shutting down")
		return
	}
	c.cancel = cancel
	c.mu.Unlock()

	defer c.Connection.CloseNow()

	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		defer cancel()
		c.writePump(ctx)
	}()

	c.readPump(ctx, onMessage)

	cancel()
	<-writeDone
	_ = c.Connection.Close(ws.StatusNormalClosure, "")
}

func (c *Client) Close() {
	c.mu.Lock()
	c.closed = true
	cancel := c.cancel
	c.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (c *Client) readPump(ctx context.Context, onMessage MessageHandler) {
	for {
		messageType, data, err := c.Connection.Read(ctx)
		if err != nil {
			switch ws.CloseStatus(err) {
			case ws.StatusNormalClosure, ws.StatusGoingAway:
				c.Logger.Info("WebSocket closed by client")
			default:
				if ctx.Err() == nil {
					c.Logger.Warn("WebSocket read failed", slog.Any("error", err))
				}
			}
			return
		}

		if messageType != ws.MessageText {
			c.Logger.Warn("Unexpected WebSocket message type", slog.Int("type", int(messageType)))
			continue
		}

		msg, err := protocol.Decode(data)
		if err != nil {
			var perr *protocol.ProtocolError
			if errors.As(err, &perr) {
				c.Send(perr.ToMessage(""))
			}
			c.Logger.Debug("Rejected invalid protocol message", slog.Any("error", err))
			continue
		}

		if onMessage != nil {
			if err := onMessage(ctx, c, msg); err != nil {
				c.Logger.Error("Message handling failed", slog.String("action", msg.Action), slog.Any("error", err))
			}
		}
	}
}

func (c *Client) writePump(ctx context.Context) {
	for {
		// Prioritize Reliable messages over droppable Snapshots.
		var msg protocol.Message
		select {
		case <-ctx.Done():
			return
		case msg = <-c.Reliable:
		default:
			select {
			case <-ctx.Done():
				return
			case msg = <-c.Reliable:
			case msg = <-c.Snapshots:
			}
		}

		if err := c.write(ctx, msg); err != nil {
			c.Logger.Warn("WebSocket write failed", slog.String("action", msg.Action), slog.Any("error", err))
			return
		}
	}
}

func (c *Client) write(ctx context.Context, msg protocol.Message) error {
	data, err := msg.Marshal()
	if err != nil {
		c.Logger.Error("Failed to marshal outbound message", slog.String("action", msg.Action), slog.Any("error", err))
		return nil
	}

	writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	return c.Connection.Write(writeCtx, ws.MessageText, data)
}

func (c *Client) Send(msg protocol.Message) bool {
	select {
	case c.Reliable <- msg:
		return true
	default:
		return false
	}
}

func (c *Client) SendSnapshot(msg protocol.Message) {
	select {
	case c.Snapshots <- msg:
	default:
		select {
		case <-c.Snapshots:
		default:
		}
		select {
		case c.Snapshots <- msg:
		default:
		}
	}
}
