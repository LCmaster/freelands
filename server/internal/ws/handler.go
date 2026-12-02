package ws

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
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
	world *game.World
}

func NewHandler(world *game.World) *Handler {
	return &Handler{world: world}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	log := logger.FromContext(r.Context())

	wsConn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true,
	})
	if err != nil {
		log.Error("Failed to upgrade WebSocket connection", slog.Any("error", err))
		return
	}
	defer wsConn.CloseNow()

	wsConn.SetReadLimit(protocol.MaxMessageSize)

	conn := game.NewConnection(sendBufferSize)
	connLog := log.With(slog.String("conn_id", conn.ID.String()))
	connLog.Info("WebSocket connection established", slog.String("remote_addr", r.RemoteAddr))

	h.world.RegisterConnection(conn)
	defer h.world.UnregisterConnection(conn.ID)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	go writePump(ctx, wsConn, conn, connLog)
	h.readPump(ctx, wsConn, conn, connLog)

	cancel()
	wsConn.Close(websocket.StatusNormalClosure, "")
	connLog.Info("WebSocket connection closed")
}

func writePump(ctx context.Context, wsConn *websocket.Conn, conn *game.Connection, log *slog.Logger) {
	for {
		// Prioritize Reliable messages over droppable Snapshots.
		var msg protocol.Message
		select {
		case <-ctx.Done():
			return
		case msg = <-conn.Reliable:
		default:
			select {
			case <-ctx.Done():
				return
			case msg = <-conn.Reliable:
			case msg = <-conn.Snapshots:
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

func (h *Handler) readPump(ctx context.Context, wsConn *websocket.Conn, conn *game.Connection, log *slog.Logger) {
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
				conn.Send(perr.ToMessage(""))
			}
			log.Debug("Rejected invalid WebSocket message", slog.Any("error", err))
			continue
		}

		h.world.EnqueueMessage(conn.ID, msg)
	}
}
