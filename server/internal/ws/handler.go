package ws

import (
	"log/slog"
	"net/http"

	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/coder/websocket"
)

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

	log.Info("WebSocket connection established", slog.String("remote_addr", r.RemoteAddr))

	// TODO: Start read/write loop using r.Context()

	conn.Close(websocket.StatusNormalClosure, "")
}
