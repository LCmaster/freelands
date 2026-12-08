package network_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/app"
	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
	ws "github.com/coder/websocket"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type testBusObserver struct {
	mu           sync.Mutex
	connected    []netevents.SessionConnected
	disconnected []netevents.SessionDisconnected
	chats        []gameevents.ChatRequested
	onChat       func(gameevents.ChatRequested)
}

func newTestBusObserver(bus *events.Bus) *testBusObserver {
	obs := &testBusObserver{}
	events.On(bus, func(evt netevents.SessionConnected) {
		obs.mu.Lock()
		obs.connected = append(obs.connected, evt)
		obs.mu.Unlock()
	})
	events.On(bus, func(evt gameevents.ChatRequested) {
		obs.mu.Lock()
		obs.chats = append(obs.chats, evt)
		fn := obs.onChat
		obs.mu.Unlock()
		if fn != nil {
			fn(evt)
		}
	})
	events.On(bus, func(evt netevents.SessionDisconnected) {
		obs.mu.Lock()
		obs.disconnected = append(obs.disconnected, evt)
		obs.mu.Unlock()
	})
	return obs
}

func (o *testBusObserver) counts() (connected, chats, disconnected int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.connected), len(o.chats), len(o.disconnected)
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

func startTestAppWithOptions(t *testing.T, opts network.Options) (*network.Network, *events.Bus, *testBusObserver, context.CancelFunc, <-chan error) {
	t.Helper()

	if opts.Host == "" {
		opts.Host = "127.0.0.1"
	}
	if opts.Logger == nil {
		opts.Logger = logger.Nop()
	}

	netBus := events.NewBus()
	obs := newTestBusObserver(netBus)

	authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
	charSvc := character.New(character.NewMemoryCharacterStore())
	netMod := network.New(opts, netBus, authSvc, charSvc)
	// Keep gameMod detached from netBus so network tests assert on network output in isolation.
	gameMod := game.New(game.Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "town_square",
		Logger:       logger.Nop(),
	}, nil)

	application, err := app.New(app.Options{
		ShutdownTimeout: 2 * time.Second,
		Logger:          logger.Nop(),
	}, netBus, netMod, gameMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- application.Run(ctx)
	}()

	select {
	case <-netMod.Ready():
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("timed out waiting for network listener ready")
	}

	return netMod, netBus, obs, cancel, runDone
}

func startTestApp(t *testing.T, allowedOrigins []string) (*network.Network, *events.Bus, *testBusObserver, context.CancelFunc, <-chan error) {
	t.Helper()
	return startTestAppWithOptions(t, network.Options{
		Host:           "127.0.0.1",
		Port:           0,
		AllowedOrigins: allowedOrigins,
		Logger:         logger.Nop(),
	})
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

func createTestCharacter(t *testing.T, charactersURL, token, name string) character.Character {
	t.Helper()
	raw, err := json.Marshal(struct {
		Name       string                        `json:"name"`
		Attributes character.CharacterAttributes `json:"attributes"`
	}{
		Name:       name,
		Attributes: character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	})
	if err != nil {
		t.Fatalf("marshal character request: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, charactersURL, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("new character request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := newTestHTTPClient().Do(req)
	if err != nil {
		t.Fatalf("POST %s failed: %v", charactersURL, err)
	}
	defer closeResponse(resp)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating character %q, got %d", name, resp.StatusCode)
	}
	var ch character.Character
	if err := json.NewDecoder(resp.Body).Decode(&ch); err != nil {
		t.Fatalf("decode character response: %v", err)
	}
	return ch
}

func dialAndHandshake(t *testing.T, ctx context.Context, wsURL, reqID, token, characterID string) (*ws.Conn, protocol.Message) {
	t.Helper()
	conn, _, err := ws.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("ws.Dial failed: %v", err)
	}

	payload, err := json.Marshal(protocol.HandshakeRequestPayload{
		ProtocolVersion: protocol.ProtocolVersion,
		ClientVersion:   "0.1.0",
		Token:           token,
		CharacterID:     characterID,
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
	netMod, _, _, cancel, runDone := startTestApp(t, []string{"https://example.com"})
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
	netMod, _, _, cancel, runDone := startTestApp(t, []string{"*"})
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

func TestHTTPAuthMeEndpoint(t *testing.T) {
	t.Run("valid, missing, invalid, and logged-out tokens", func(t *testing.T) {
		netMod, _, _, cancel, runDone := startTestApp(t, []string{"*"})
		defer func() {
			cancel()
			if err := <-runDone; err != nil {
				t.Fatalf("app.Run returned error: %v", err)
			}
		}()

		baseURL := "http://" + netMod.Addr()

		missingResp := doHTTP(t, http.MethodGet, baseURL+"/api/auth/me", "", nil)
		closeResponse(missingResp)
		if missingResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 without Authorization header, got %d", missingResp.StatusCode)
		}

		invalidResp := doHTTP(t, http.MethodGet, baseURL+"/api/auth/me", "not-a-valid-token", nil)
		closeResponse(invalidResp)
		if invalidResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 for invalid token, got %d", invalidResp.StatusCode)
		}

		login := registerAndLogin(t, baseURL, "Aldric", "secretpass1")

		okResp := doHTTP(t, http.MethodGet, baseURL+"/api/auth/me", login.Token, nil)
		if okResp.StatusCode != http.StatusOK {
			closeResponse(okResp)
			t.Fatalf("expected 200 on valid token, got %d", okResp.StatusCode)
		}
		var me network.MeResponse
		if err := json.NewDecoder(okResp.Body).Decode(&me); err != nil {
			closeResponse(okResp)
			t.Fatalf("decode MeResponse: %v", err)
		}
		okResp.Body.Close()
		if me.AccountID != login.AccountID || me.Username != login.Username {
			t.Fatalf("unexpected MeResponse %+v, want AccountID=%s Username=%s", me, login.AccountID, login.Username)
		}

		logoutResp := doHTTP(t, http.MethodPost, baseURL+"/api/auth/logout", login.Token, nil)
		closeResponse(logoutResp)
		if logoutResp.StatusCode != http.StatusNoContent {
			t.Fatalf("expected 204 on logout, got %d", logoutResp.StatusCode)
		}

		afterLogoutResp := doHTTP(t, http.MethodGet, baseURL+"/api/auth/me", login.Token, nil)
		closeResponse(afterLogoutResp)
		if afterLogoutResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 after logout, got %d", afterLogoutResp.StatusCode)
		}
	})

	t.Run("expired token returns 401", func(t *testing.T) {
		var mu sync.Mutex
		now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
		nowFn := func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		}

		bus := events.NewBus()
		authSvc := auth.New(
			auth.Options{
				TokenTTL: time.Minute,
				Logger:   logger.Nop(),
				Now:      nowFn,
			},
			auth.NewMemoryAccountStore(),
			auth.NewMemoryTokenStore(),
			auth.NewBcryptHasher(bcrypt.MinCost),
		)
		netMod := network.New(network.Options{
			Host:           "127.0.0.1",
			AllowedOrigins: []string{"*"},
			Logger:         logger.Nop(),
		}, bus, authSvc, nil)
		gameMod := game.New(game.Options{
			TickRateHz:   20,
			DataDir:      "../../../data",
			DefaultStage: "town_square",
			Logger:       logger.Nop(),
		}, nil)
		application, err := app.New(app.Options{
			ShutdownTimeout: 2 * time.Second,
			Logger:          logger.Nop(),
		}, bus, netMod, gameMod)
		if err != nil {
			t.Fatalf("app.New failed: %v", err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		runDone := make(chan error, 1)
		go func() {
			runDone <- application.Run(ctx)
		}()
		select {
		case <-netMod.Ready():
		case <-time.After(2 * time.Second):
			cancel()
			t.Fatal("timed out waiting for network listener")
		}
		defer func() {
			cancel()
			if err := <-runDone; err != nil {
				t.Fatalf("app.Run returned error: %v", err)
			}
		}()

		baseURL := "http://" + netMod.Addr()
		login := registerAndLogin(t, baseURL, "Lyra", "secretpass1")

		mu.Lock()
		now = now.Add(2 * time.Minute)
		mu.Unlock()

		expiredResp := doHTTP(t, http.MethodGet, baseURL+"/api/auth/me", login.Token, nil)
		closeResponse(expiredResp)
		if expiredResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 for expired token, got %d", expiredResp.StatusCode)
		}
	})
}

func TestAuthenticatedWebSocketRoundTripAndCleanup(t *testing.T) {
	netMod, netBus, obs, cancel, runDone := startTestApp(t, []string{"*"})
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()

	obs.mu.Lock()
	obs.onChat = func(evt gameevents.ChatRequested) {
		netBus.Publish(gameevents.ChatMessageBroadcast{
			Recipients:  []netevents.SessionID{evt.SessionID},
			StageID:     evt.SessionID,
			CharacterID: evt.SessionID,
			PlayerName:  "Aldric",
			Text:        evt.Text,
		})
	}
	obs.mu.Unlock()

	baseURL := "http://" + netMod.Addr()
	login := registerAndLogin(t, baseURL, "Aldric", "secretpass1")
	ch := createTestCharacter(t, baseURL+"/api/characters", login.Token, "Aldric")

	ctx, reqCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer reqCancel()

	wsURL := "ws://" + strings.TrimPrefix(netMod.Addr(), "http://") + "/ws"
	conn, hsResp := dialAndHandshake(t, ctx, wsURL, "req-hs-1", login.Token, ch.ID.String())
	if hsResp.Type != protocol.MsgResponse || hsResp.Action != protocol.ActionHandshake || hsResp.RequestID != "req-hs-1" {
		t.Fatalf("unexpected handshake response: %+v", hsResp)
	}
	hsPayload, err := protocol.DecodePayload[protocol.HandshakeResponsePayload](hsResp)
	if err != nil || !hsPayload.Success {
		t.Fatalf("unexpected handshake payload: %+v err=%v", hsPayload, err)
	}

	waitUntil(t, time.Second, func() bool {
		c, _, _ := obs.counts()
		return netMod.ClientCount() == 1 && c == 1
	}, "client registered and SessionConnected published")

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
		t.Fatalf("read chat broadcast event: %v", err)
	}
	respMsg, err := protocol.Decode(respBytes)
	if err != nil {
		t.Fatalf("decode chat event: %v", err)
	}
	if respMsg.Type != protocol.MsgEvent || respMsg.Action != protocol.ActionChatMessage {
		t.Fatalf("unexpected chat broadcast message: %+v", respMsg)
	}

	// Duplicate handshake and unknown actions are rejected directly by gameAdapter.
	dupHS, _ := (protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionHandshake,
		RequestID: "req-dup-hs",
		Payload:   json.RawMessage(`{"protocol_version":"1.0","client_version":"0.1.0","token":"` + login.Token + `"}`),
	}).Marshal()
	if err := conn.Write(ctx, ws.MessageText, dupHS); err != nil {
		t.Fatalf("write duplicate handshake: %v", err)
	}
	_, dupBytes, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read duplicate handshake error: %v", err)
	}
	dupMsg, _ := protocol.Decode(dupBytes)
	dupErr, _ := protocol.DecodePayload[protocol.ErrorPayload](dupMsg)
	if dupMsg.Action != protocol.ActionError || dupMsg.RequestID != "req-dup-hs" || dupErr.Code != protocol.ErrAlreadyHandshaked {
		t.Fatalf("expected ErrAlreadyHandshaked, got %+v (%+v)", dupMsg, dupErr)
	}

	unknownBytes, _ := (protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    "unknown.action",
		RequestID: "req-unknown",
		Payload:   json.RawMessage(`{}`),
	}).Marshal()
	if err := conn.Write(ctx, ws.MessageText, unknownBytes); err != nil {
		t.Fatalf("write unknown action: %v", err)
	}
	_, unkErrBytes, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read unknown action error: %v", err)
	}
	unkMsg, _ := protocol.Decode(unkErrBytes)
	unkErr, _ := protocol.DecodePayload[protocol.ErrorPayload](unkMsg)
	if unkErr.Code != protocol.ErrUnknownAction || unkMsg.RequestID != "req-unknown" {
		t.Fatalf("expected ErrUnknownAction, got %+v (%+v)", unkMsg, unkErr)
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

	_, chats, _ := obs.counts()
	if chats != 1 {
		t.Fatalf("expected ChatRequested to be published once, got %d", chats)
	}

	if err := conn.Close(ws.StatusNormalClosure, "bye"); err != nil {
		t.Fatalf("close client: %v", err)
	}
	waitUntil(t, time.Second, func() bool {
		_, _, d := obs.counts()
		return netMod.ClientCount() == 0 && d == 1
	}, "client unregistered and SessionDisconnected published")
}

func TestWebSocketAuthTimeoutAndRejections(t *testing.T) {
	netMod, _, obs, cancel, runDone := startTestApp(t, []string{"*"})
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
		conn, msg := dialAndHandshake(t, ctx, wsURL, "req-bad-tok", "not-a-valid-token", uuid.NewString())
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
		ch := createTestCharacter(t, baseURL+"/api/characters", login.Token, "Lyra")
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
			Payload:   json.RawMessage(`{"protocol_version":"1.0","client_version":"0.1.0","token":"` + login.Token + `","character_id":"` + ch.ID.String() + `"}`),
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

	c, _, _ := obs.counts()
	if c != 1 {
		t.Fatalf("expected ClientConnected only for the single authenticated connection, got %d", c)
	}
}

func TestKickOldSessionAndLogoutDisconnectsWebSocket(t *testing.T) {
	netMod, _, obs, cancel, runDone := startTestApp(t, []string{"*"})
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()

	baseURL := "http://" + netMod.Addr()
	wsURL := "ws://" + netMod.Addr() + "/ws"
	login := registerAndLogin(t, baseURL, "Aldric", "secretpass1")
	ch := createTestCharacter(t, baseURL+"/api/characters", login.Token, "Aldric")

	ctx, reqCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer reqCancel()

	conn1, resp1 := dialAndHandshake(t, ctx, wsURL, "hs-1", login.Token, ch.ID.String())
	if resp1.Action != protocol.ActionHandshake {
		t.Fatalf("conn1 expected handshake response, got %+v", resp1)
	}
	defer conn1.CloseNow()

	waitUntil(t, time.Second, func() bool {
		return netMod.ClientCount() == 1
	}, "conn1 registered")

	// Second login / WS connection for same account kicks conn1.
	conn2, resp2 := dialAndHandshake(t, ctx, wsURL, "hs-2", login.Token, ch.ID.String())
	if resp2.Action != protocol.ActionHandshake {
		t.Fatalf("conn2 expected handshake response, got %+v", resp2)
	}
	defer conn2.CloseNow()

	if _, _, err := conn1.Read(ctx); err == nil {
		t.Fatal("expected conn1 to be disconnected when conn2 authenticated for same account")
	}
	waitUntil(t, time.Second, func() bool {
		c, _, d := obs.counts()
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
		_, _, d := obs.counts()
		return netMod.ClientCount() == 0 && d == 2
	}, "conn2 disconnected after logout")
}

func TestAppShutdownClosesActiveWebSocketClients(t *testing.T) {
	netMod, _, obs, cancel, runDone := startTestApp(t, []string{"*"})

	baseURL := "http://" + netMod.Addr()
	wsURL := "ws://" + netMod.Addr() + "/ws"
	login1 := registerAndLogin(t, baseURL, "Aldric", "secretpass1")
	ch1 := createTestCharacter(t, baseURL+"/api/characters", login1.Token, "Aldric")
	login2 := registerAndLogin(t, baseURL, "Lyra", "secretpass1")
	ch2 := createTestCharacter(t, baseURL+"/api/characters", login2.Token, "Lyra")

	ctx, dialCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer dialCancel()

	conn1, _ := dialAndHandshake(t, ctx, wsURL, "hs-1", login1.Token, ch1.ID.String())
	defer conn1.CloseNow()
	conn2, _ := dialAndHandshake(t, ctx, wsURL, "hs-2", login2.Token, ch2.ID.String())
	defer conn2.CloseNow()

	waitUntil(t, time.Second, func() bool {
		c, _, _ := obs.counts()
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
		_, _, d := obs.counts()
		return d == 2
	}, "ClientDisconnected published for both clients")
}

func TestCustomEndpointsAndAppInfo(t *testing.T) {
	netMod, _, _, cancel, runDone := startTestAppWithOptions(t, network.Options{
		Name:              "Freelands Test",
		Version:           "1.2.3",
		Host:              "127.0.0.1",
		Port:              0,
		AllowedOrigins:    []string{"*"},
		APIEndpoint:       "/v1",
		WebsocketEndpoint: "/realtime",
		TickRateHz:        30,
		Logger:            logger.Nop(),
	})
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

	ch := createTestCharacter(t, baseURL+"/v1/characters", login.Token, "Aldric")

	ctx, dialCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer dialCancel()
	wsURL := "ws://" + netMod.Addr() + "/realtime"
	conn, hsResp := dialAndHandshake(t, ctx, wsURL, "hs-custom", login.Token, ch.ID.String())
	defer conn.CloseNow()

	hsPayload, err := protocol.DecodePayload[protocol.HandshakeResponsePayload](hsResp)
	if err != nil || !hsPayload.Success || hsPayload.TickRateHz != 30 {
		t.Fatalf("expected TickRateHz=30 in handshake response, got %+v err=%v", hsPayload, err)
	}
}

func TestGameAdapterMapsRateLimitedAndServerBusyRejections(t *testing.T) {
	netMod, bus, obs, cancel, runDone := startTestApp(t, []string{"*"})
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()

	baseURL := "http://" + netMod.Addr()
	wsURL := "ws://" + netMod.Addr() + "/ws"
	login := registerAndLogin(t, baseURL, "Aldric", "secretpass1")
	ch := createTestCharacter(t, baseURL+"/api/characters", login.Token, "Aldric")

	ctx, reqCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer reqCancel()

	conn, _ := dialAndHandshake(t, ctx, wsURL, "hs-1", login.Token, ch.ID.String())
	defer conn.CloseNow()

	waitUntil(t, time.Second, func() bool {
		c, _, _ := obs.counts()
		return c == 1
	}, "session connected")

	obs.mu.Lock()
	sid := obs.connected[0].SessionID
	obs.mu.Unlock()

	bus.Publish(gameevents.ActionRejected{
		SessionID:     sid,
		CorrelationID: "req-rate",
		Code:          gameevents.RejectionRateLimited,
		Message:       "Slow down.",
	})
	bus.Publish(gameevents.ActionRejected{
		SessionID:     sid,
		CorrelationID: "req-busy",
		Code:          gameevents.RejectionServerBusy,
		Message:       "Busy.",
	})

	readErr := func(wantReqID string, wantCode protocol.ErrorCode) {
		t.Helper()
		for {
			_, raw, err := conn.Read(ctx)
			if err != nil {
				t.Fatalf("read error frame %s: %v", wantReqID, err)
			}
			msg, err := protocol.Decode(raw)
			if err != nil {
				t.Fatalf("decode frame %s: %v", wantReqID, err)
			}
			if msg.Action == protocol.ActionStageLoad {
				continue
			}
			if msg.Action != protocol.ActionError || msg.RequestID != wantReqID {
				t.Fatalf("expected error for %s, got %+v", wantReqID, msg)
			}
			payload, err := protocol.DecodePayload[protocol.ErrorPayload](msg)
			if err != nil || payload.Code != wantCode {
				t.Fatalf("expected code %d for %s, got %+v err=%v", wantCode, wantReqID, payload, err)
			}
			return
		}
	}

	readErr("req-rate", protocol.ErrRateLimited)
	readErr("req-busy", protocol.ErrServerBusy)
}

func TestNetworkMaxConnectionsLimitAndRejectAfterShutdown(t *testing.T) {
	netMod, _, obs, cancel, runDone := startTestAppWithOptions(t, network.Options{
		Host:           "127.0.0.1",
		Port:           0,
		AllowedOrigins: []string{"*"},
		MaxConnections: 1,
		Logger:         logger.Nop(),
	})

	baseURL := "http://" + netMod.Addr()
	wsURL := "ws://" + netMod.Addr() + "/ws"
	login1 := registerAndLogin(t, baseURL, "Aldric", "secretpass1")
	ch1 := createTestCharacter(t, baseURL+"/api/characters", login1.Token, "Aldric")
	login2 := registerAndLogin(t, baseURL, "Lyra", "secretpass1")

	ctx, reqCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer reqCancel()

	conn1, _ := dialAndHandshake(t, ctx, wsURL, "hs-1", login1.Token, ch1.ID.String())
	defer conn1.CloseNow()

	waitUntil(t, time.Second, func() bool {
		c, _, _ := obs.counts()
		return c == 1
	}, "conn1 connected")

	// Second connection exceeds MaxConnections=1 -> HTTP 503.
	_, resp, err := ws.Dial(ctx, wsURL, nil)
	if err == nil {
		t.Fatal("expected second connection to fail when MaxConnections=1")
	}
	if resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when at connection capacity, got resp=%v err=%v", resp, err)
	}
	if resp.Body != nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	_ = login2

	cancel()
	if err := <-runDone; err != nil {
		t.Fatalf("app.Run failed: %v", err)
	}
	if !netMod.IsQuiescent() {
		t.Fatal("expected Network to report quiescent after normal app shutdown")
	}
}

func TestNetworkStopQuiescenceTimeoutAndRecovery(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
	charSvc := character.New(character.NewMemoryCharacterStore())
	netMod := network.New(network.Options{
		Host:           "127.0.0.1",
		Port:           0,
		AllowedOrigins: []string{"*"},
		Logger:         logger.Nop(),
	}, bus, authSvc, charSvc)

	inDisconnect := make(chan struct{})
	releaseDisconnect := make(chan struct{})
	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(func() { close(releaseDisconnect) })
	}
	t.Cleanup(release)

	var discCount sync.WaitGroup
	discCount.Add(1)
	unsub := events.On(bus, func(_ netevents.SessionDisconnected) {
		close(inDisconnect)
		<-releaseDisconnect
		discCount.Done()
	})
	defer unsub()

	if err := netMod.Start(context.Background()); err != nil {
		t.Fatalf("netMod.Start failed: %v", err)
	}
	runDone := make(chan error, 1)
	go func() {
		runDone <- netMod.Run(context.Background())
	}()

	baseURL := "http://" + netMod.Addr()
	wsURL := "ws://" + netMod.Addr() + "/ws"
	login := registerAndLogin(t, baseURL, "Aldric", "secretpass1")
	ch := createTestCharacter(t, baseURL+"/api/characters", login.Token, "Aldric")

	ctx, dialCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer dialCancel()
	conn, _ := dialAndHandshake(t, ctx, wsURL, "hs-1", login.Token, ch.ID.String())
	defer conn.CloseNow()

	// Start Stop with a short deadline while SessionDisconnected handler blocks on barrier.
	shortCtx, cancelShort := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancelShort()

	stopErr := netMod.Stop(shortCtx)
	if !errors.Is(stopErr, network.ErrShutdownIncomplete) {
		t.Fatalf("expected ErrShutdownIncomplete when WS handler blocks past deadline, got %v", stopErr)
	}
	if netMod.IsQuiescent() {
		t.Fatal("IsQuiescent must be false when Network.Stop timed out before handler exit")
	}

	// Rejects new connections even on listener/shutdown transition.
	if err := <-runDone; err != nil {
		t.Fatalf("Network.Run returned unexpected error: %v", err)
	}

	// Ensure handler entered SessionDisconnected, then unblock it and verify clean recovery & idempotent Stop.
	<-inDisconnect
	release()
	discCount.Wait()

	if err := netMod.Stop(context.Background()); err != nil {
		t.Fatalf("subsequent Network.Stop after handler exited failed: %v", err)
	}
	if !netMod.IsQuiescent() {
		t.Fatal("expected IsQuiescent=true after blocked handler finished and second Stop returned nil")
	}

	// Concurrent/repeated Stop remains idempotent.
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := netMod.Stop(context.Background()); err != nil {
				t.Errorf("concurrent Stop failed: %v", err)
			}
		}()
	}
	wg.Wait()
}

type blockingAuthService struct {
	entered chan struct{}
	release chan struct{}
}

func (b *blockingAuthService) Register(_ context.Context, _, _ string) (auth.Identity, error) {
	return auth.Identity{}, auth.ErrInvalidCredentials
}

func (b *blockingAuthService) Login(_ context.Context, _, _ string) (auth.Session, error) {
	close(b.entered)
	<-b.release
	return auth.Session{}, auth.ErrInvalidCredentials
}

func (b *blockingAuthService) Logout(_ context.Context, _ string) (auth.Identity, error) {
	return auth.Identity{}, auth.ErrInvalidToken
}

func (b *blockingAuthService) ValidateToken(_ context.Context, _ string) (auth.Identity, error) {
	return auth.Identity{}, auth.ErrInvalidToken
}

func TestNetworkIsQuiescentFalseWhenHTTPShutdownTimesOut(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)

	netMod := network.New(network.Options{
		Host:   "127.0.0.1",
		Port:   0,
		Logger: logger.Nop(),
	}, bus, &blockingAuthService{entered: entered, release: release}, nil)

	if err := netMod.Start(context.Background()); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	runDone := make(chan error, 1)
	go func() {
		runDone <- netMod.Run(context.Background())
	}()

	reqDone := make(chan struct{})
	go func() {
		defer close(reqDone)
		resp, err := newTestHTTPClient().Post("http://"+netMod.Addr()+"/api/auth/login", "application/json", strings.NewReader(`{"username":"a","password":"b"}`))
		if err == nil {
			closeResponse(resp)
		}
	}()

	<-entered

	shortCtx, cancelShort := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancelShort()
	stopErr := netMod.Stop(shortCtx)
	if !errors.Is(stopErr, network.ErrShutdownIncomplete) || !errors.Is(stopErr, network.ErrShutdownTimeout) {
		t.Fatalf("expected ErrShutdownIncomplete + ErrShutdownTimeout on HTTP shutdown timeout, got %v", stopErr)
	}
	if netMod.IsQuiescent() {
		t.Fatal("IsQuiescent must be false when HTTP Shutdown timed out")
	}
	status := netMod.ShutdownStatus()
	if !status.ShuttingDown || status.Quiescent || status.HTTPQuiesced || status.ActiveHTTPRequests != 1 {
		t.Fatalf("unexpected ShutdownStatus during blocked HTTP request: %+v", status)
	}

	// Calling Stop a second time while the HTTP handler is still blocked must NOT false-positive
	// httpQuiesced after httpServer.Close() already closed net/http's listener.
	shortCtx2, cancelShort2 := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancelShort2()
	stopErr2 := netMod.Stop(shortCtx2)
	if !errors.Is(stopErr2, network.ErrShutdownIncomplete) || !errors.Is(stopErr2, network.ErrShutdownTimeout) {
		t.Fatalf("expected second Stop while HTTP handler still blocked to return ErrShutdownIncomplete + ErrShutdownTimeout, got %v", stopErr2)
	}
	if netMod.IsQuiescent() {
		t.Fatal("IsQuiescent must remain false on second Stop while HTTP handler is still blocked")
	}

	unblock()
	<-reqDone
	if err := <-runDone; err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	if err := netMod.Stop(context.Background()); err != nil {
		t.Fatalf("recovery Stop after HTTP request finished failed: %v", err)
	}
	if !netMod.IsQuiescent() {
		t.Fatal("expected IsQuiescent=true after recovery Stop")
	}
}

type failingCloseListener struct {
	net.Listener
	closeErr error
	once     sync.Once
}

func (l *failingCloseListener) Close() error {
	l.once.Do(func() {
		_ = l.Listener.Close()
	})
	return l.closeErr
}

func TestNetworkStopNonTimeoutFailureAndStopBeforeRun(t *testing.T) {
	t.Run("non-timeout listener close failure does not report ErrShutdownTimeout", func(t *testing.T) {
		rawLn, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen failed: %v", err)
		}
		errCloseFail := errors.New("boom closing listener")
		fl := &failingCloseListener{Listener: rawLn, closeErr: errCloseFail}

		bus := events.NewBus()
		defer bus.Close()
		netMod := network.New(network.Options{
			Host:     "127.0.0.1",
			Port:     0,
			Listener: fl,
			Logger:   logger.Nop(),
		}, bus, auth.NewInMemory(auth.Options{Logger: logger.Nop()}), nil)

		if err := netMod.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		runDone := make(chan error, 1)
		go func() {
			runDone <- netMod.Run(context.Background())
		}()
		<-netMod.Ready()

		stopErr := netMod.Stop(context.Background())
		if !errors.Is(stopErr, network.ErrShutdownIncomplete) || !errors.Is(stopErr, errCloseFail) {
			t.Fatalf("expected ErrShutdownIncomplete wrapping errCloseFail, got %v", stopErr)
		}
		if errors.Is(stopErr, network.ErrShutdownTimeout) {
			t.Fatalf("non-timeout listener error must not wrap ErrShutdownTimeout: %v", stopErr)
		}
		if netMod.IsQuiescent() {
			t.Fatal("IsQuiescent must be false when listener close fails")
		}
		_ = <-runDone
	})

	t.Run("Stop before Run returns nil from delayed Run", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()
		netMod := network.New(network.Options{
			Host:   "127.0.0.1",
			Port:   0,
			Logger: logger.Nop(),
		}, bus, auth.NewInMemory(auth.Options{Logger: logger.Nop()}), nil)

		if err := netMod.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		if err := netMod.Stop(context.Background()); err != nil {
			t.Fatalf("Stop before Run failed: %v", err)
		}
		if err := netMod.Run(context.Background()); err != nil {
			t.Fatalf("delayed Run after Stop expected nil, got %v", err)
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected IsQuiescent=true after Stop before Run")
		}
	})
}

func TestNetworkStartStopLifecycle(t *testing.T) {
	t.Run("start after stop is rejected and keeps ready closed false", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()
		netMod := network.New(network.Options{
			Host:   "127.0.0.1",
			Port:   0,
			Logger: logger.Nop(),
		}, bus, auth.NewInMemory(auth.Options{Logger: logger.Nop()}), nil)

		if err := netMod.Stop(context.Background()); err != nil {
			t.Fatalf("initial Stop failed: %v", err)
		}
		if err := netMod.Start(context.Background()); !errors.Is(err, network.ErrAlreadyStopped) {
			t.Fatalf("expected ErrAlreadyStopped when starting after Stop, got %v", err)
		}
		if netMod.Addr() != "" {
			t.Fatalf("expected empty Addr after rejected Start, got %q", netMod.Addr())
		}
		select {
		case <-netMod.Ready():
			t.Fatal("expected Ready() to remain open when Start fails after Stop")
		default:
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected Network quiescent after Stop")
		}
	})

	t.Run("duplicate start is rejected and repeated stop is idempotent", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()
		netMod := network.New(network.Options{
			Host:   "127.0.0.1",
			Port:   0,
			Logger: logger.Nop(),
		}, bus, auth.NewInMemory(auth.Options{Logger: logger.Nop()}), nil)

		if err := netMod.Start(context.Background()); err != nil {
			t.Fatalf("first Start failed: %v", err)
		}
		if err := netMod.Start(context.Background()); !errors.Is(err, network.ErrAlreadyStarted) {
			t.Fatalf("expected ErrAlreadyStarted on duplicate Start, got %v", err)
		}

		for i := range 3 {
			if err := netMod.Stop(context.Background()); err != nil {
				t.Fatalf("Stop call %d failed: %v", i+1, err)
			}
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected Network quiescent after repeated Stop")
		}
		if err := netMod.Start(context.Background()); !errors.Is(err, network.ErrAlreadyStopped) {
			t.Fatalf("expected ErrAlreadyStopped after Stop, got %v", err)
		}
	})

	t.Run("normal start run and stop lifecycle", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()
		netMod := network.New(network.Options{
			Host:   "127.0.0.1",
			Port:   0,
			Logger: logger.Nop(),
		}, bus, auth.NewInMemory(auth.Options{Logger: logger.Nop()}), nil)

		if err := netMod.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		<-netMod.Ready()
		runDone := make(chan error, 1)
		go func() {
			runDone <- netMod.Run(context.Background())
		}()

		resp, err := newTestHTTPClient().Get("http://" + netMod.Addr() + "/api/health")
		if err != nil {
			t.Fatalf("GET /api/health failed: %v", err)
		}
		closeResponse(resp)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
		}

		if err := netMod.Stop(context.Background()); err != nil {
			t.Fatalf("Stop failed: %v", err)
		}
		if err := <-runDone; err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if err := netMod.Stop(context.Background()); err != nil {
			t.Fatalf("second Stop failed: %v", err)
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected IsQuiescent=true")
		}
		if err := netMod.Start(context.Background()); !errors.Is(err, network.ErrAlreadyStopped) {
			t.Fatalf("expected ErrAlreadyStopped after normal lifecycle stop, got %v", err)
		}
	})
}

func TestNetworkStopErrorClassification(t *testing.T) {
	t.Run("deadline expiration wraps ErrShutdownTimeout and context.DeadlineExceeded", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()

		entered := make(chan struct{})
		release := make(chan struct{})
		var relOnce sync.Once
		unblock := func() { relOnce.Do(func() { close(release) }) }
		t.Cleanup(unblock)

		netMod := network.New(network.Options{
			Host:   "127.0.0.1",
			Port:   0,
			Logger: logger.Nop(),
		}, bus, &blockingAuthService{entered: entered, release: release}, nil)

		if err := netMod.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		runDone := make(chan error, 1)
		go func() {
			runDone <- netMod.Run(context.Background())
		}()
		<-netMod.Ready()

		reqDone := make(chan struct{})
		go func() {
			defer close(reqDone)
			resp, err := newTestHTTPClient().Post("http://"+netMod.Addr()+"/api/auth/login", "application/json", strings.NewReader(`{"username":"a","password":"b"}`))
			if err == nil {
				closeResponse(resp)
			}
		}()
		<-entered

		deadlineCtx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		err := netMod.Stop(deadlineCtx)
		if !errors.Is(err, network.ErrShutdownIncomplete) || !errors.Is(err, network.ErrShutdownTimeout) || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected ErrShutdownIncomplete + ErrShutdownTimeout + DeadlineExceeded, got %v", err)
		}
		if errors.Is(err, context.Canceled) {
			t.Fatalf("deadline timeout must not wrap context.Canceled, got %v", err)
		}
		if netMod.IsQuiescent() {
			t.Fatal("IsQuiescent must be false on deadline timeout")
		}

		unblock()
		<-reqDone
		<-runDone
		if err := netMod.Stop(context.Background()); err != nil {
			t.Fatalf("recovery Stop failed: %v", err)
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected IsQuiescent=true after recovery")
		}
	})

	t.Run("explicit cancellation returns ErrShutdownIncomplete and context.Canceled without ErrShutdownTimeout", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()

		entered := make(chan struct{})
		release := make(chan struct{})
		var relOnce sync.Once
		unblock := func() { relOnce.Do(func() { close(release) }) }
		t.Cleanup(unblock)

		netMod := network.New(network.Options{
			Host:   "127.0.0.1",
			Port:   0,
			Logger: logger.Nop(),
		}, bus, &blockingAuthService{entered: entered, release: release}, nil)

		if err := netMod.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		runDone := make(chan error, 1)
		go func() {
			runDone <- netMod.Run(context.Background())
		}()
		<-netMod.Ready()

		reqDone := make(chan struct{})
		go func() {
			defer close(reqDone)
			resp, err := newTestHTTPClient().Post("http://"+netMod.Addr()+"/api/auth/login", "application/json", strings.NewReader(`{"username":"a","password":"b"}`))
			if err == nil {
				closeResponse(resp)
			}
		}()
		<-entered

		canceledCtx, cancel := context.WithCancel(context.Background())
		cancel()
		err := netMod.Stop(canceledCtx)
		if !errors.Is(err, network.ErrShutdownIncomplete) || !errors.Is(err, context.Canceled) {
			t.Fatalf("expected ErrShutdownIncomplete + context.Canceled, got %v", err)
		}
		if errors.Is(err, network.ErrShutdownTimeout) || errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("explicit cancellation must NOT be misclassified as ErrShutdownTimeout, got %v", err)
		}
		if netMod.IsQuiescent() {
			t.Fatal("IsQuiescent must be false when Stop was canceled before handler finished")
		}

		// Recovery after the earlier incomplete canceled attempt succeeds cleanly.
		unblock()
		<-reqDone
		<-runDone
		if err := netMod.Stop(context.Background()); err != nil {
			t.Fatalf("recovery Stop after canceled attempt failed: %v", err)
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected IsQuiescent=true after recovery Stop")
		}
	})

	t.Run("ordinary non-timeout failure wraps cause without timeout or cancel sentinels", func(t *testing.T) {
		rawLn, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen failed: %v", err)
		}
		errClose := errors.New("custom listener close error")
		fl := &failingCloseListener{Listener: rawLn, closeErr: errClose}

		bus := events.NewBus()
		defer bus.Close()
		netMod := network.New(network.Options{
			Host:     "127.0.0.1",
			Port:     0,
			Listener: fl,
			Logger:   logger.Nop(),
		}, bus, auth.NewInMemory(auth.Options{Logger: logger.Nop()}), nil)

		if err := netMod.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		runDone := make(chan error, 1)
		go func() {
			runDone <- netMod.Run(context.Background())
		}()

		stopErr := netMod.Stop(context.Background())
		<-runDone
		if !errors.Is(stopErr, network.ErrShutdownIncomplete) || !errors.Is(stopErr, errClose) {
			t.Fatalf("expected ErrShutdownIncomplete wrapping errClose, got %v", stopErr)
		}
		if errors.Is(stopErr, network.ErrShutdownTimeout) || errors.Is(stopErr, context.DeadlineExceeded) || errors.Is(stopErr, context.Canceled) {
			t.Fatalf("non-timeout failure must not wrap timeout/cancel sentinels, got %v", stopErr)
		}
	})
}
