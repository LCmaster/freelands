package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/app"
	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
	"github.com/LCmaster/freelands/server/internal/protocol"
	ws "github.com/coder/websocket"
)

func newTestModules(t *testing.T, port int, dataDir string) (*events.Bus, *network.Network, *game.Game) {
	t.Helper()
	bus := events.NewBus()
	authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
	netMod := network.New(network.Options{
		Host:           "127.0.0.1",
		Port:           port,
		AllowedOrigins: []string{"*"},
		Logger:         logger.Nop(),
	}, bus, authSvc)
	gameMod := game.New(game.Options{
		TickRateHz:   20,
		DataDir:      dataDir,
		DefaultStage: "town_square",
		Logger:       logger.Nop(),
	}, bus)
	return bus, netMod, gameMod
}

func newTestHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{DisableKeepAlives: true},
	}
}

func TestNewValidationErrors(t *testing.T) {
	bus, netMod, gameMod := newTestModules(t, 0, "../../../data")

	if _, err := app.New(app.Options{ShutdownTimeout: 0, Logger: logger.Nop()}, bus, netMod, gameMod); !errors.Is(err, app.ErrInvalidOptions) {
		t.Fatalf("expected ErrInvalidOptions, got %v", err)
	}
	if _, err := app.New(app.Options{ShutdownTimeout: time.Second, Logger: logger.Nop()}, nil, netMod, gameMod); !errors.Is(err, app.ErrMissingDependency) {
		t.Fatalf("expected ErrMissingDependency for nil bus, got %v", err)
	}
	if _, err := app.New(app.Options{ShutdownTimeout: time.Second, Logger: logger.Nop()}, bus, nil, gameMod); !errors.Is(err, app.ErrMissingDependency) {
		t.Fatalf("expected ErrMissingDependency for nil network, got %v", err)
	}
	if _, err := app.New(app.Options{ShutdownTimeout: time.Second, Logger: logger.Nop()}, bus, netMod, nil); !errors.Is(err, app.ErrMissingDependency) {
		t.Fatalf("expected ErrMissingDependency for nil game, got %v", err)
	}
}

func TestRunLifecycleAndDuplicateRun(t *testing.T) {
	bus, netMod, gameMod := newTestModules(t, 0, "../../../data")
	a, err := app.New(app.Options{ShutdownTimeout: 2 * time.Second, Logger: logger.Nop()}, bus, netMod, gameMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- a.Run(ctx)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for netMod.Addr() == "" {
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("timed out waiting for network listener")
		}
		time.Sleep(5 * time.Millisecond)
	}

	resp, err := newTestHTTPClient().Get("http://" + netMod.Addr() + "/api/health")
	if err != nil {
		cancel()
		t.Fatalf("GET /api/health failed: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		cancel()
		t.Fatalf("expected 200 on /api/health, got %d", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("App.Run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for App.Run to stop")
	}

	if err := a.Run(context.Background()); !errors.Is(err, app.ErrAlreadyRunning) {
		t.Fatalf("expected ErrAlreadyRunning on second Run, got %v", err)
	}
}

func TestRunFailsFastWhenNetworkStartFails(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()

	occupiedPort := ln.Addr().(*net.TCPAddr).Port
	bus, netMod, gameMod := newTestModules(t, occupiedPort, "../../../data")
	a, err := app.New(app.Options{ShutdownTimeout: time.Second, Logger: logger.Nop()}, bus, netMod, gameMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- a.Run(context.Background())
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected start error on occupied port, got nil")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("App.Run hung when network Start failed")
	}
}

func TestRunFailsFastWhenGameStartFails(t *testing.T) {
	bus, netMod, gameMod := newTestModules(t, 0, "./nonexistent-data-dir")
	a, err := app.New(app.Options{ShutdownTimeout: time.Second, Logger: logger.Nop()}, bus, netMod, gameMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- a.Run(context.Background())
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected start error for missing data dir, got nil")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("App.Run hung when game Start failed")
	}
}

func TestEndToEndAuthHandshakeAndStageLoadOverBus(t *testing.T) {
	bus, netMod, gameMod := newTestModules(t, 0, "../../../data")
	a, err := app.New(app.Options{ShutdownTimeout: 2 * time.Second, Logger: logger.Nop()}, bus, netMod, gameMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- a.Run(ctx)
	}()
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("App.Run returned error: %v", err)
		}
	}()

	deadline := time.Now().Add(2 * time.Second)
	for netMod.Addr() == "" {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for network listener")
		}
		time.Sleep(5 * time.Millisecond)
	}

	baseURL := "http://" + netMod.Addr()
	creds, _ := json.Marshal(network.AuthCredentialsRequest{
		Username: "Aldric",
		Password: "secretpass1",
	})
	regResp, err := newTestHTTPClient().Post(baseURL+"/api/auth/register", "application/json", bytes.NewReader(creds))
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	_, _ = io.Copy(io.Discard, regResp.Body)
	regResp.Body.Close()
	if regResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on register, got %d", regResp.StatusCode)
	}

	loginResp, err := newTestHTTPClient().Post(baseURL+"/api/auth/login", "application/json", bytes.NewReader(creds))
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	var login network.LoginResponse
	err = json.NewDecoder(loginResp.Body).Decode(&login)
	_, _ = io.Copy(io.Discard, loginResp.Body)
	loginResp.Body.Close()
	if err != nil || loginResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 login, got %d err=%v", loginResp.StatusCode, err)
	}

	reqCtx, reqCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer reqCancel()

	conn, _, err := ws.Dial(reqCtx, "ws://"+netMod.Addr()+"/ws", nil)
	if err != nil {
		t.Fatalf("ws.Dial failed: %v", err)
	}
	defer conn.CloseNow()

	hsPayload, _ := json.Marshal(protocol.HandshakeRequestPayload{
		ProtocolVersion: protocol.ProtocolVersion,
		ClientVersion:   "0.1.0",
		Token:           login.Token,
	})
	hsReq, _ := (protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionHandshake,
		RequestID: "e2e-hs",
		Payload:   hsPayload,
	}).Marshal()
	if err := conn.Write(reqCtx, ws.MessageText, hsReq); err != nil {
		t.Fatalf("write handshake: %v", err)
	}

	_, hsBytes, err := conn.Read(reqCtx)
	if err != nil {
		t.Fatalf("read handshake response: %v", err)
	}
	hsMsg, err := protocol.Decode(hsBytes)
	if err != nil || hsMsg.Action != protocol.ActionHandshake {
		t.Fatalf("expected handshake response, got %+v err=%v", hsMsg, err)
	}

	_, loadBytes, err := conn.Read(reqCtx)
	if err != nil {
		t.Fatalf("read stage.load event: %v", err)
	}
	loadMsg, err := protocol.Decode(loadBytes)
	if err != nil || loadMsg.Action != protocol.ActionStageLoad {
		t.Fatalf("expected stage.load event from game over bus, got %+v err=%v", loadMsg, err)
	}
	loadPayload, err := protocol.DecodePayload[protocol.LoadStagePayload](loadMsg)
	if err != nil || loadPayload.StageID == "" {
		t.Fatalf("invalid stage.load payload: %+v err=%v", loadPayload, err)
	}

	loadedPayload, _ := json.Marshal(protocol.StageLoadedPayload{StageID: loadPayload.StageID})
	loadedReq, _ := (protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionStageLoaded,
		RequestID: "e2e-loaded",
		Payload:   loadedPayload,
	}).Marshal()
	if err := conn.Write(reqCtx, ws.MessageText, loadedReq); err != nil {
		t.Fatalf("write stage.loaded: %v", err)
	}

	_, snapBytes, err := conn.Read(reqCtx)
	if err != nil {
		t.Fatalf("read snapshot event: %v", err)
	}
	snapMsg, err := protocol.Decode(snapBytes)
	if err != nil || snapMsg.Action != protocol.ActionSnapshot {
		t.Fatalf("expected initial snapshot from game over bus, got %+v err=%v", snapMsg, err)
	}
	snapPayload, err := protocol.DecodePayload[protocol.StageSnapshotPayload](snapMsg)
	if err != nil || snapPayload.StageID != loadPayload.StageID || len(snapPayload.Entities) == 0 {
		t.Fatalf("unexpected initial snapshot payload: %+v err=%v", snapPayload, err)
	}

	readNonSnapshot := func(action string) protocol.Message {
		t.Helper()
		for {
			_, raw, readErr := conn.Read(reqCtx)
			if readErr != nil {
				t.Fatalf("read %s failed: %v", action, readErr)
			}
			msg, decErr := protocol.Decode(raw)
			if decErr != nil {
				t.Fatalf("decode %s failed: %v", action, decErr)
			}
			if msg.Action == protocol.ActionSnapshot {
				continue
			}
			if msg.Action != action {
				t.Fatalf("expected %s, got %+v", action, msg)
			}
			return msg
		}
	}

	destX, destZ := 22.0, 20.0
	mvPayload, _ := json.Marshal(protocol.MoveRequestPayload{X: &destX, Z: &destZ})
	mvReq, _ := (protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionPlayerMove,
		RequestID: "e2e-move",
		Payload:   mvPayload,
	}).Marshal()
	if err := conn.Write(reqCtx, ws.MessageText, mvReq); err != nil {
		t.Fatalf("write player.move: %v", err)
	}
	mvResp := readNonSnapshot(protocol.ActionPlayerMove)
	mvBody, err := protocol.DecodePayload[protocol.MoveResponsePayload](mvResp)
	if err != nil || !mvBody.Success || mvResp.RequestID != "e2e-move" {
		t.Fatalf("unexpected move response: %+v (%+v) err=%v", mvResp, mvBody, err)
	}

	chatPayload, _ := json.Marshal(protocol.ChatSendPayload{Text: "Hello Freelands"})
	chatReq, _ := (protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionChatMessage,
		RequestID: "e2e-chat",
		Payload:   chatPayload,
	}).Marshal()
	if err := conn.Write(reqCtx, ws.MessageText, chatReq); err != nil {
		t.Fatalf("write chat.message: %v", err)
	}
	chatEvt := readNonSnapshot(protocol.ActionChatMessage)
	chatBody, err := protocol.DecodePayload[protocol.ChatEventPayload](chatEvt)
	if err != nil || chatBody.Text != "Hello Freelands" || chatBody.PlayerName != "Aldric" {
		t.Fatalf("unexpected chat broadcast: %+v (%+v) err=%v", chatEvt, chatBody, err)
	}
}
