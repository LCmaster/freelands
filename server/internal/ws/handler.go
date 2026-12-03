package ws

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/LCmaster/freelands/server/internal/game"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/protocol"
	"github.com/coder/websocket"
)

const (
	writeTimeout   = 5 * time.Second
	sendBufferSize = 64
)

type Handler struct {
	world      *game.World
	acceptOpts *websocket.AcceptOptions
}

func NewHandler(world *game.World, allowedOrigins []string) *Handler {
	return &Handler{
		world:      world,
		acceptOpts: buildAcceptOptions(allowedOrigins),
	}
}

func buildAcceptOptions(allowedOrigins []string) *websocket.AcceptOptions {
	var patterns []string
	for _, raw := range allowedOrigins {
		origin := strings.TrimSpace(raw)
		if origin == "" {
			continue
		}
		if origin == "*" {
			return &websocket.AcceptOptions{InsecureSkipVerify: true}
		}
		if u, err := url.Parse(origin); err == nil && u.Host != "" {
			patterns = append(patterns, u.Host)
		} else {
			patterns = append(patterns, origin)
		}
	}
	return &websocket.AcceptOptions{OriginPatterns: patterns}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	log := logger.FromContext(r.Context())

	wsConn, err := websocket.Accept(w, r, h.acceptOpts)
	if err != nil {
		log.Error("Failed to upgrade WebSocket connection", slog.Any("error", err))
		return
	}
	defer wsConn.CloseNow()

	wsConn.SetReadLimit(protocol.MaxMessageSize)

	client := game.NewClient(sendBufferSize)
	clientLog := log.With(slog.String("client_id", client.ID.String()))
	clientLog.Info("WebSocket connection established", slog.String("remote_addr", r.RemoteAddr))

	h.world.AddClient(client)
	defer h.world.RemoveClient(client.ID)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		defer cancel()
		writePump(ctx, wsConn, client, clientLog)
	}()
	h.readPump(ctx, wsConn, client, clientLog)

	cancel()
	<-writeDone
	wsConn.Close(websocket.StatusNormalClosure, "")
	clientLog.Info("WebSocket connection closed")
}

func writePump(ctx context.Context, wsConn *websocket.Conn, client *game.Client, log *slog.Logger) {
	for {
		// Prioritize Reliable messages over droppable Snapshots.
		var msg protocol.Message
		select {
		case <-ctx.Done():
			return
		case msg = <-client.Reliable:
		default:
			select {
			case <-ctx.Done():
				return
			case msg = <-client.Reliable:
			case msg = <-client.Snapshots:
			}
		}

		data, err := msg.Marshal()
		if err != nil {
			log.Error("Failed to marshal outbound message", slog.String("action", msg.Action), slog.Any("error", err))
			continue
		}

		writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
		err = wsConn.Write(writeCtx, websocket.MessageText, data)
		cancel()
		if err != nil {
			log.Warn("WebSocket write failed", slog.Any("error", err))
			return
		}
	}
}

func (h *Handler) readPump(ctx context.Context, wsConn *websocket.Conn, client *game.Client, log *slog.Logger) {
	for {
		_, data, err := wsConn.Read(ctx)
		if err != nil {
			switch websocket.CloseStatus(err) {
			case websocket.StatusNormalClosure, websocket.StatusGoingAway:
				log.Info("WebSocket closed by client")
			default:
				if ctx.Err() == nil {
					log.Warn("WebSocket read failed", slog.Any("error", err))
				}
			}
			return
		}

		msg, err := protocol.Decode(data)
		if err != nil {
			var perr *protocol.ProtocolError
			if errors.As(err, &perr) {
				client.Send(perr.ToMessage(""))
			}
			log.Debug("Rejected invalid WebSocket message", slog.Any("error", err))
			continue
		}

		h.world.EnqueueMessage(client.ID, msg)
	}
}
