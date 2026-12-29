package network_test

import (
	"bytes"
	"context"
	"encoding/json"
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
	"io"
	"net/http"
	"sync"
	"testing"
	"time"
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
