package ws

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"time"

	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/coder/websocket"
)

const (
	// maxMessageSize matches the 4 KiB incoming limit from docs/NETWORK_PROTOCOL.md.
	maxMessageSize = 4 * 1024
	writeTimeout   = 5 * time.Second
	sendBufferSize = 64
)

type Client struct {
	ID   string
	Room string
	Conn *websocket.Conn
	Send chan []byte
	log  *slog.Logger
}

func newClientID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (c *Client) writePump(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-c.Send:
			writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := c.Conn.Write(writeCtx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				c.log.Warn("WebSocket write failed", slog.Any("error", err))
				return
			}
		}
	}
}

func (c *Client) readPump(ctx context.Context) {
	for {
		_, data, err := c.Conn.Read(ctx)
		if err != nil {
			switch websocket.CloseStatus(err) {
			case websocket.StatusNormalClosure, websocket.StatusGoingAway:
				c.log.Info("WebSocket closed by client")
			default:
				if ctx.Err() == nil {
					c.log.Warn("WebSocket read failed", slog.Any("error", err))
				}
			}
			return
		}

		c.log.Debug("WebSocket message received", slog.Int("bytes", len(data)))

		select {
		case c.Send <- data:
		default:
			c.log.Warn("Send buffer full, dropping message")
		}
	}
}

func ConnectionUpgrader(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	log := logger.FromContext(r.Context())

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true,
	})
	if err != nil {
		log.Error("Failed to upgrade WebSocket connection", slog.Any("error", err))
		return
	}
	defer conn.CloseNow()

	conn.SetReadLimit(maxMessageSize)

	client := &Client{
		ID:   newClientID(),
		Conn: conn,
		Send: make(chan []byte, sendBufferSize),
	}
	client.log = log.With(slog.String("client_id", client.ID))

	client.log.Info("WebSocket connection established", slog.String("remote_addr", r.RemoteAddr))

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	go client.writePump(ctx)
	client.readPump(ctx)

	cancel()
	conn.Close(websocket.StatusNormalClosure, "")
	client.log.Info("WebSocket connection closed")
}
