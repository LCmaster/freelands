package network

import (
	"encoding/json"
	"net/http"
	"sync/atomic"
	"time"
)

type HealthResponse struct {
	Status string `json:"status"`
	Uptime int64  `json:"uptime"`
}

type healthHandler struct {
	startTimeUnixNano atomic.Int64
}

func (h *healthHandler) SetStartTime(t time.Time) {
	h.startTimeUnixNano.Store(t.UnixNano())
}

func (h *healthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var uptime int64
	if startNano := h.startTimeUnixNano.Load(); startNano > 0 {
		uptime = int64(time.Since(time.Unix(0, startNano)).Seconds())
	}

	res := HealthResponse{
		Status: "ok",
		Uptime: uptime,
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}
