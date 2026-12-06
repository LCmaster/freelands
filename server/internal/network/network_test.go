package network_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/app"
	"github.com/LCmaster/freelands/server/internal/config"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
	"github.com/LCmaster/freelands/server/internal/network/protocol"
	ws "github.com/coder/websocket"
)

type testConnHandler struct {
	mu           sync.Mutex
	connected    []network.ClientID
	disconnected []network.ClientID
	messages     []protocol.Message
	onMessage    func(context.Context, network.ClientID, protocol.Message)
}

func (h *testConnHandler) OnConnect(id network.ClientID) {
	h.mu.Lock()
	h.connected = append(h.connected, id)
	h.mu.Unlock()
}

func (h *testConnHandler) OnMessage(ctx context.Context, id network.ClientID, msg protocol.Message) {
	h.mu.Lock()
	h.messages = append(h.messages, msg)
	fn := h.onMessage
	h.mu.Unlock()
	if fn != nil {
		fn(ctx, id, msg)
	}
}

func (h *testConnHandler) OnDisconnect(id network.ClientID) {
	h.mu.Lock()
	h.disconnected = append(h.disconnected, id)
	h.mu.Unlock()
}

func (h *testConnHandler) counts() (connected, messages, disconnected int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.connected), len(h.messages), len(h.disconnected)
}

func waitUntil(t *testing.T, timeout time.Duration, cond func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func startTestApp(t *testing.T, allowedOrigins []string, handler network.ConnectionHandler) (*network.Network, context.CancelFunc, <-chan error) {
	t.Helper()

	netMod := network.New(config.ServerConfig{
		Host:            "127.0.0.1",
		Port:            0,
		ShutdownTimeout: 2 * time.Second,
		AllowedOrigins:  allowedOrigins,
	}, handler, logger.Nop())

	application, err := app.New(app.Options{
		ShutdownTimeout: 2 * time.Second,
		Logger:          logger.Nop(),
	}, netMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- application.Run(ctx)
	}()

	waitUntil(t, 2*time.Second, func() bool {
		return netMod.Addr() != ""
	}, "network listener ready")

	return netMod, cancel, runDone
}

func TestHTTPHealthInfoAndCORS(t *testing.T) {
	netMod, cancel, runDone := startTestApp(t, []string{"https://example.com"}, nil)
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()

	baseURL := "http://" + netMod.Addr()

	healthResp, err := http.Get(baseURL + "/api/health")
	if err != nil {
		t.Fatalf("GET /api/health failed: %v", err)
	}
	defer healthResp.Body.Close()
	if healthResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/health, got %d", healthResp.StatusCode)
	}
	var health network.HealthResponse
	if err := json.NewDecoder(healthResp.Body).Decode(&health); err != nil {
		t.Fatalf("decode health response: %v", err)
	}
	if health.Status != "ok" {
		t.Fatalf("expected health status ok, got %q", health.Status)
	}

	infoResp, err := http.Get(baseURL + "/api/info")
	if err != nil {
		t.Fatalf("GET /api/info failed: %v", err)
	}
	defer infoResp.Body.Close()
	if infoResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/info, got %d", infoResp.StatusCode)
	}
	var info network.InfoResponse
	if err := json.NewDecoder(infoResp.Body).Decode(&info); err != nil {
		t.Fatalf("decode info response: %v", err)
	}
	if info.Protocol.Version != protocol.ProtocolVersion || info.Endpoints.Websocket != "/ws" {
		t.Fatalf("unexpected info payload: %+v", info)
	}

	req, err := http.NewRequest(http.MethodOptions, baseURL+"/api/info", nil)
	if err != nil {
		t.Fatalf("new OPTIONS request: %v", err)
	}
	req.Header.Set("Origin", "https://example.com")
	corsResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("OPTIONS /api/info failed: %v", err)
	}
	defer corsResp.Body.Close()
	if corsResp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on OPTIONS preflight, got %d", corsResp.StatusCode)
	}
	if got := corsResp.Header.Get("Access-Control-Allow-Origin"); got != "https://example.com" {
		t.Fatalf("expected Access-Control-Allow-Origin https://example.com, got %q", got)
	}

	postResp, err := http.Post(baseURL+"/api/health", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /api/health failed: %v", err)
	}
	defer postResp.Body.Close()
	if postResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on POST /api/health, got %d", postResp.StatusCode)
	}
}

func TestWebSocketRoundTripInvalidMessageAndCleanup(t *testing.T) {
	handler := &testConnHandler{}
	netMod, cancel, runDone := startTestApp(t, []string{"*"}, handler)
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()

	handler.mu.Lock()
	handler.onMessage = func(_ context.Context, id network.ClientID, msg protocol.Message) {
		resp, err := protocol.NewResponse(msg.Action, msg.RequestID, map[string]bool{"ok": true})
		if err == nil {
			netMod.Send(id, resp)
		}
	}
	handler.mu.Unlock()

	ctx, reqCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer reqCancel()

	wsURL := "ws://" + strings.TrimPrefix(netMod.Addr(), "http://") + "/ws"
	conn, _, err := ws.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("ws.Dial failed: %v", err)
	}

	waitUntil(t, time.Second, func() bool {
		c, _, _ := handler.counts()
		return netMod.ClientCount() == 1 && c == 1
	}, "client registered and OnConnect invoked")

	req := protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionChatMessage,
		RequestID: "req-ws-1",
		Payload:   json.RawMessage(`{"text":"hello"}`),
	}
	rawReq, err := req.Marshal()
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	if err := conn.Write(ctx, ws.MessageText, rawReq); err != nil {
		t.Fatalf("write valid message: %v", err)
	}

	_, respBytes, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	respMsg, err := protocol.Decode(respBytes)
	if err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if respMsg.Type != protocol.MsgResponse || respMsg.Action != protocol.ActionChatMessage || respMsg.RequestID != "req-ws-1" {
		t.Fatalf("unexpected response message: %+v", respMsg)
	}

	if err := conn.Write(ctx, ws.MessageText, []byte("{bad json")); err != nil {
		t.Fatalf("write invalid json: %v", err)
	}
	_, errBytes, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read error response: %v", err)
	}
	errMsg, err := protocol.Decode(errBytes)
	if err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if errMsg.Action != protocol.ActionError {
		t.Fatalf("expected error action, got %+v", errMsg)
	}

	_, msgs, _ := handler.counts()
	if msgs != 1 {
		t.Fatalf("expected OnMessage to be called once (not for invalid JSON), got %d", msgs)
	}

	if err := conn.Close(ws.StatusNormalClosure, "bye"); err != nil {
		t.Fatalf("close client: %v", err)
	}
	waitUntil(t, time.Second, func() bool {
		_, _, d := handler.counts()
		return netMod.ClientCount() == 0 && d == 1
	}, "client unregistered and OnDisconnect invoked")
}

func TestAppShutdownClosesActiveWebSocketClients(t *testing.T) {
	handler := &testConnHandler{}
	netMod, cancel, runDone := startTestApp(t, []string{"*"}, handler)

	ctx, dialCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer dialCancel()

	wsURL := "ws://" + netMod.Addr() + "/ws"
	conn1, _, err := ws.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial conn1: %v", err)
	}
	defer conn1.CloseNow()

	conn2, _, err := ws.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial conn2: %v", err)
	}
	defer conn2.CloseNow()

	waitUntil(t, time.Second, func() bool {
		c, _, _ := handler.counts()
		return netMod.ClientCount() == 2 && c == 2
	}, "2 clients connected")

	cancel()

	if err := <-runDone; err != nil {
		t.Fatalf("app.Run returned unexpected error: %v", err)
	}
	if netMod.ClientCount() != 0 {
		t.Fatalf("expected 0 clients after shutdown, got %d", netMod.ClientCount())
	}
	if _, _, err := conn1.Read(ctx); err == nil {
		t.Fatal("expected conn1 to close on shutdown")
	}
	if _, _, err := conn2.Read(ctx); err == nil {
		t.Fatal("expected conn2 to close on shutdown")
	}
	waitUntil(t, time.Second, func() bool {
		_, _, d := handler.counts()
		return d == 2
	}, "OnDisconnect called for both clients")
}
