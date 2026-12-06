package network_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/app"
	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/game"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
	"github.com/LCmaster/freelands/server/internal/network/protocol"
	ws "github.com/coder/websocket"
)

type connectEvent struct {
	id       network.ClientID
	identity auth.Identity
}

type testConnHandler struct {
	mu           sync.Mutex
	connected    []connectEvent
	disconnected []connectEvent
	messages     []protocol.Message
	onMessage    func(context.Context, network.ClientID, protocol.Message)
}

func (h *testConnHandler) OnConnect(id network.ClientID, identity auth.Identity) {
	h.mu.Lock()
	h.connected = append(h.connected, connectEvent{id: id, identity: identity})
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

func (h *testConnHandler) OnDisconnect(id network.ClientID, identity auth.Identity) {
	h.mu.Lock()
	h.disconnected = append(h.disconnected, connectEvent{id: id, identity: identity})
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

func startTestAppWithOptions(t *testing.T, opts network.Options, handler network.ConnectionHandler) (*network.Network, context.CancelFunc, <-chan error) {
	t.Helper()

	if opts.Host == "" {
		opts.Host = "127.0.0.1"
	}
	if opts.Logger == nil {
		opts.Logger = logger.Nop()
	}

	authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
	netMod := network.New(opts, authSvc, handler)
	gameMod := game.New(game.Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "town_square",
		Logger:       logger.Nop(),
	}, netMod)

	application, err := app.New(app.Options{
		ShutdownTimeout: 2 * time.Second,
		Logger:          logger.Nop(),
	}, netMod, gameMod)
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

func startTestApp(t *testing.T, allowedOrigins []string, handler network.ConnectionHandler) (*network.Network, context.CancelFunc, <-chan error) {
	t.Helper()
	return startTestAppWithOptions(t, network.Options{
		Host:           "127.0.0.1",
		Port:           0,
		AllowedOrigins: allowedOrigins,
		Logger:         logger.Nop(),
	}, handler)
}

func newTestHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{DisableKeepAlives: true},
	}
}

func postJSON(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	resp, err := newTestHTTPClient().Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("POST %s failed: %v", url, err)
	}
	return resp
}

func doHTTP(t *testing.T, method, url, bearerToken string, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatalf("new %s request: %v", method, err)
	}
	if bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+bearerToken)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := newTestHTTPClient().Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, url, err)
	}
	return resp
}

func closeResponse(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
}

func registerAndLogin(t *testing.T, baseURL, username, password string) network.LoginResponse {
	t.Helper()
	regResp := postJSON(t, baseURL+"/api/auth/register", network.AuthCredentialsRequest{
		Username: username,
		Password: password,
	})
	_, _ = io.Copy(io.Discard, regResp.Body)
	regResp.Body.Close()
	if regResp.StatusCode != http.StatusCreated {
		t.Fatalf("register %s expected 201, got %d", username, regResp.StatusCode)
	}

	loginResp := postJSON(t, baseURL+"/api/auth/login", network.AuthCredentialsRequest{
		Username: username,
		Password: password,
	})
	defer loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("login %s expected 200, got %d", username, loginResp.StatusCode)
	}
	var out network.LoginResponse
	if err := json.NewDecoder(loginResp.Body).Decode(&out); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	return out
}

func dialAndHandshake(t *testing.T, ctx context.Context, wsURL, reqID, token string) (*ws.Conn, protocol.Message) {
	t.Helper()
	conn, _, err := ws.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("ws.Dial failed: %v", err)
	}

	payload, err := json.Marshal(protocol.HandshakeRequestPayload{
		ProtocolVersion: protocol.ProtocolVersion,
		ClientVersion:   "0.1.0",
		Token:           token,
	})
	if err != nil {
		t.Fatalf("marshal handshake payload: %v", err)
	}
	reqBytes, err := (protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionHandshake,
		RequestID: reqID,
		Payload:   payload,
	}).Marshal()
	if err != nil {
		t.Fatalf("marshal handshake envelope: %v", err)
	}
	if err := conn.Write(ctx, ws.MessageText, reqBytes); err != nil {
		t.Fatalf("write handshake: %v", err)
	}

	_, respBytes, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read handshake response: %v", err)
	}
	respMsg, err := protocol.Decode(respBytes)
	if err != nil {
		t.Fatalf("decode handshake response: %v", err)
	}
	return conn, respMsg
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

	healthResp := doHTTP(t, http.MethodGet, baseURL+"/api/health", "", nil)
	defer closeResponse(healthResp)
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

	infoResp := doHTTP(t, http.MethodGet, baseURL+"/api/info", "", nil)
	defer closeResponse(infoResp)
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

	corsResp := doHTTP(t, http.MethodOptions, baseURL+"/api/info", "", map[string]string{"Origin": "https://example.com"})
	defer closeResponse(corsResp)
	if corsResp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on OPTIONS preflight, got %d", corsResp.StatusCode)
	}
	if got := corsResp.Header.Get("Access-Control-Allow-Origin"); got != "https://example.com" {
		t.Fatalf("expected Access-Control-Allow-Origin https://example.com, got %q", got)
	}

	postResp := doHTTP(t, http.MethodPost, baseURL+"/api/health", "", nil)
	defer closeResponse(postResp)
	if postResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on POST /api/health, got %d", postResp.StatusCode)
	}
}

func TestHTTPAuthRegisterLoginLogoutEndpoints(t *testing.T) {
	netMod, cancel, runDone := startTestApp(t, []string{"*"}, nil)
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()

	baseURL := "http://" + netMod.Addr()

	// Invalid registration (short password) -> 400.
	badReg := postJSON(t, baseURL+"/api/auth/register", network.AuthCredentialsRequest{
		Username: "Aldric",
		Password: "123",
	})
	closeResponse(badReg)
	if badReg.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on short password, got %d", badReg.StatusCode)
	}

	// Valid registration -> 201, duplicate -> 409.
	login := registerAndLogin(t, baseURL, "Aldric", "secretpass1")
	if login.Token == "" || login.Username != "Aldric" || login.AccountID == "" {
		t.Fatalf("unexpected login response: %+v", login)
	}
	dupReg := postJSON(t, baseURL+"/api/auth/register", network.AuthCredentialsRequest{
		Username: "aldric",
		Password: "secretpass2",
	})
	closeResponse(dupReg)
	if dupReg.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate username, got %d", dupReg.StatusCode)
	}

	// Bad credentials -> 401.
	badLogin := postJSON(t, baseURL+"/api/auth/login", network.AuthCredentialsRequest{
		Username: "Aldric",
		Password: "wrongpassword",
	})
	closeResponse(badLogin)
	if badLogin.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong password, got %d", badLogin.StatusCode)
	}

	// Missing auth header -> 401, valid logout -> 204, second logout -> 401.
	noAuthLogout := doHTTP(t, http.MethodPost, baseURL+"/api/auth/logout", "", nil)
	closeResponse(noAuthLogout)
	if noAuthLogout.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on logout without bearer token, got %d", noAuthLogout.StatusCode)
	}

	logoutResp := doHTTP(t, http.MethodPost, baseURL+"/api/auth/logout", login.Token, nil)
	closeResponse(logoutResp)
	if logoutResp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on logout, got %d", logoutResp.StatusCode)
	}

	logoutAgainResp := doHTTP(t, http.MethodPost, baseURL+"/api/auth/logout", login.Token, nil)
	closeResponse(logoutAgainResp)
	if logoutAgainResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on second logout, got %d", logoutAgainResp.StatusCode)
	}
}

func TestAuthenticatedWebSocketRoundTripAndCleanup(t *testing.T) {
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

	baseURL := "http://" + netMod.Addr()
	login := registerAndLogin(t, baseURL, "Aldric", "secretpass1")

	ctx, reqCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer reqCancel()

	wsURL := "ws://" + strings.TrimPrefix(netMod.Addr(), "http://") + "/ws"
	conn, hsResp := dialAndHandshake(t, ctx, wsURL, "req-hs-1", login.Token)
	if hsResp.Type != protocol.MsgResponse || hsResp.Action != protocol.ActionHandshake || hsResp.RequestID != "req-hs-1" {
		t.Fatalf("unexpected handshake response: %+v", hsResp)
	}
	hsPayload, err := protocol.DecodePayload[protocol.HandshakeResponsePayload](hsResp)
	if err != nil || !hsPayload.Success || hsPayload.PlayerID != login.AccountID || hsPayload.PlayerName != "Aldric" {
		t.Fatalf("unexpected handshake payload: %+v err=%v", hsPayload, err)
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
		t.Fatalf("expected OnMessage to be called once, got %d", msgs)
	}

	if err := conn.Close(ws.StatusNormalClosure, "bye"); err != nil {
		t.Fatalf("close client: %v", err)
	}
	waitUntil(t, time.Second, func() bool {
		_, _, d := handler.counts()
		return netMod.ClientCount() == 0 && d == 1
	}, "client unregistered and OnDisconnect invoked")
}

func TestWebSocketAuthTimeoutAndRejections(t *testing.T) {
	handler := &testConnHandler{}
	netMod, cancel, runDone := startTestApp(t, []string{"*"}, handler)
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()
	netMod.SetAuthTimeout(100 * time.Millisecond)

	baseURL := "http://" + netMod.Addr()
	wsURL := "ws://" + netMod.Addr() + "/ws"
	ctx, reqCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer reqCancel()

	t.Run("auth timeout closes connection with ErrAuthTimeout", func(t *testing.T) {
		conn, _, err := ws.Dial(ctx, wsURL, nil)
		if err != nil {
			t.Fatalf("dial failed: %v", err)
		}
		defer conn.CloseNow()

		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("expected ErrAuthTimeout frame before close, got %v", err)
		}
		msg, err := protocol.Decode(data)
		if err != nil {
			t.Fatalf("decode timeout error: %v", err)
		}
		errPayload, err := protocol.DecodePayload[protocol.ErrorPayload](msg)
		if err != nil || errPayload.Code != protocol.ErrAuthTimeout {
			t.Fatalf("expected ErrAuthTimeout (%d), got %+v err=%v", protocol.ErrAuthTimeout, errPayload, err)
		}
		if _, _, err := conn.Read(ctx); err == nil {
			t.Fatal("expected connection to close after auth timeout")
		}
	})

	t.Run("invalid token closes connection with ErrUnauthorized", func(t *testing.T) {
		conn, msg := dialAndHandshake(t, ctx, wsURL, "req-bad-tok", "not-a-valid-token")
		defer conn.CloseNow()

		if msg.Action != protocol.ActionError || msg.RequestID != "req-bad-tok" {
			t.Fatalf("expected error response for bad token, got %+v", msg)
		}
		errPayload, err := protocol.DecodePayload[protocol.ErrorPayload](msg)
		if err != nil || errPayload.Code != protocol.ErrUnauthorized {
			t.Fatalf("expected ErrUnauthorized (%d), got %+v err=%v", protocol.ErrUnauthorized, errPayload, err)
		}
		if _, _, err := conn.Read(ctx); err == nil {
			t.Fatal("expected connection to close after unauthorized handshake")
		}
	})

	t.Run("non-handshake before auth returns ErrHandshakeRequired then allows handshake", func(t *testing.T) {
		login := registerAndLogin(t, baseURL, "Lyra", "secretpass1")
		conn, _, err := ws.Dial(ctx, wsURL, nil)
		if err != nil {
			t.Fatalf("dial failed: %v", err)
		}
		defer conn.CloseNow()

		chatBytes, _ := (protocol.Message{
			Type:      protocol.MsgRequest,
			Action:    protocol.ActionChatMessage,
			RequestID: "req-early-chat",
			Payload:   json.RawMessage(`{"text":"hi"}`),
		}).Marshal()
		if err := conn.Write(ctx, ws.MessageText, chatBytes); err != nil {
			t.Fatalf("write early chat: %v", err)
		}

		_, errBytes, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("read early chat error: %v", err)
		}
		errMsg, _ := protocol.Decode(errBytes)
		errPayload, _ := protocol.DecodePayload[protocol.ErrorPayload](errMsg)
		if errPayload.Code != protocol.ErrHandshakeRequired || errMsg.RequestID != "req-early-chat" {
			t.Fatalf("expected ErrHandshakeRequired for early message, got %+v (%+v)", errMsg, errPayload)
		}

		hsBytes, _ := (protocol.Message{
			Type:      protocol.MsgRequest,
			Action:    protocol.ActionHandshake,
			RequestID: "req-hs-after",
			Payload:   json.RawMessage(`{"protocol_version":"1.0","client_version":"0.1.0","token":"` + login.Token + `"}`),
		}).Marshal()
		if err := conn.Write(ctx, ws.MessageText, hsBytes); err != nil {
			t.Fatalf("write handshake after early chat: %v", err)
		}
		_, hsRespBytes, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("read handshake response: %v", err)
		}
		hsResp, _ := protocol.Decode(hsRespBytes)
		if hsResp.Action != protocol.ActionHandshake || hsResp.RequestID != "req-hs-after" {
			t.Fatalf("expected handshake response, got %+v", hsResp)
		}
		_ = conn.Close(ws.StatusNormalClosure, "bye")
		waitUntil(t, time.Second, func() bool {
			return netMod.ClientCount() == 0
		}, "client removed")
	})

	c, _, _ := handler.counts()
	if c != 1 {
		t.Fatalf("expected OnConnect only for the single authenticated connection, got %d", c)
	}
}

func TestKickOldSessionAndLogoutDisconnectsWebSocket(t *testing.T) {
	handler := &testConnHandler{}
	netMod, cancel, runDone := startTestApp(t, []string{"*"}, handler)
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()

	baseURL := "http://" + netMod.Addr()
	wsURL := "ws://" + netMod.Addr() + "/ws"
	login := registerAndLogin(t, baseURL, "Aldric", "secretpass1")

	ctx, reqCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer reqCancel()

	conn1, resp1 := dialAndHandshake(t, ctx, wsURL, "hs-1", login.Token)
	if resp1.Action != protocol.ActionHandshake {
		t.Fatalf("conn1 expected handshake response, got %+v", resp1)
	}
	defer conn1.CloseNow()

	waitUntil(t, time.Second, func() bool {
		return netMod.ClientCount() == 1
	}, "conn1 registered")

	// Second login / WS connection for same account kicks conn1.
	conn2, resp2 := dialAndHandshake(t, ctx, wsURL, "hs-2", login.Token)
	if resp2.Action != protocol.ActionHandshake {
		t.Fatalf("conn2 expected handshake response, got %+v", resp2)
	}
	defer conn2.CloseNow()

	if _, _, err := conn1.Read(ctx); err == nil {
		t.Fatal("expected conn1 to be disconnected when conn2 authenticated for same account")
	}
	waitUntil(t, time.Second, func() bool {
		c, _, d := handler.counts()
		return netMod.ClientCount() == 1 && c == 2 && d == 1
	}, "conn1 disconnected and conn2 active")

	// Logout revokes token and disconnects conn2.
	logoutResp := doHTTP(t, http.MethodPost, baseURL+"/api/auth/logout", login.Token, nil)
	closeResponse(logoutResp)
	if logoutResp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on logout, got %d", logoutResp.StatusCode)
	}

	if _, _, err := conn2.Read(ctx); err == nil {
		t.Fatal("expected conn2 to close on logout")
	}
	waitUntil(t, time.Second, func() bool {
		_, _, d := handler.counts()
		return netMod.ClientCount() == 0 && d == 2
	}, "conn2 disconnected after logout")
}

func TestAppShutdownClosesActiveWebSocketClients(t *testing.T) {
	handler := &testConnHandler{}
	netMod, cancel, runDone := startTestApp(t, []string{"*"}, handler)

	baseURL := "http://" + netMod.Addr()
	wsURL := "ws://" + netMod.Addr() + "/ws"
	login1 := registerAndLogin(t, baseURL, "Aldric", "secretpass1")
	login2 := registerAndLogin(t, baseURL, "Lyra", "secretpass1")

	ctx, dialCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer dialCancel()

	conn1, _ := dialAndHandshake(t, ctx, wsURL, "hs-1", login1.Token)
	defer conn1.CloseNow()
	conn2, _ := dialAndHandshake(t, ctx, wsURL, "hs-2", login2.Token)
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

func TestCustomEndpointsAndAppInfo(t *testing.T) {
	handler := &testConnHandler{}
	netMod, cancel, runDone := startTestAppWithOptions(t, network.Options{
		Name:              "Freelands Test",
		Version:           "1.2.3",
		Host:              "127.0.0.1",
		Port:              0,
		AllowedOrigins:    []string{"*"},
		APIEndpoint:       "/v1",
		WebsocketEndpoint: "/realtime",
		TickRateHz:        30,
		Logger:            logger.Nop(),
	}, handler)
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()

	baseURL := "http://" + netMod.Addr()
	infoResp := doHTTP(t, http.MethodGet, baseURL+"/v1/info", "", nil)
	defer closeResponse(infoResp)
	if infoResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /v1/info, got %d", infoResp.StatusCode)
	}
	var info network.InfoResponse
	if err := json.NewDecoder(infoResp.Body).Decode(&info); err != nil {
		t.Fatalf("decode info: %v", err)
	}
	if info.Name != "Freelands Test" || info.Version != "1.2.3" || info.Endpoints.Http != "/v1" || info.Endpoints.Websocket != "/realtime" {
		t.Fatalf("unexpected info payload: %+v", info)
	}

	healthResp := doHTTP(t, http.MethodGet, baseURL+"/v1/health", "", nil)
	closeResponse(healthResp)
	if healthResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /v1/health, got %d", healthResp.StatusCode)
	}

	regResp := postJSON(t, baseURL+"/v1/auth/register", network.AuthCredentialsRequest{
		Username: "Aldric",
		Password: "secretpass1",
	})
	closeResponse(regResp)
	if regResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on /v1/auth/register, got %d", regResp.StatusCode)
	}
	loginResp := postJSON(t, baseURL+"/v1/auth/login", network.AuthCredentialsRequest{
		Username: "Aldric",
		Password: "secretpass1",
	})
	defer closeResponse(loginResp)
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /v1/auth/login, got %d", loginResp.StatusCode)
	}
	var login network.LoginResponse
	if err := json.NewDecoder(loginResp.Body).Decode(&login); err != nil {
		t.Fatalf("decode login: %v", err)
	}

	ctx, dialCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer dialCancel()
	wsURL := "ws://" + netMod.Addr() + "/realtime"
	conn, hsResp := dialAndHandshake(t, ctx, wsURL, "hs-custom", login.Token)
	defer conn.CloseNow()

	hsPayload, err := protocol.DecodePayload[protocol.HandshakeResponsePayload](hsResp)
	if err != nil || !hsPayload.Success || hsPayload.TickRateHz != 30 {
		t.Fatalf("expected TickRateHz=30 in handshake response, got %+v err=%v", hsPayload, err)
	}
}
