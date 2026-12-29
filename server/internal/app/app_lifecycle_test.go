package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/LCmaster/freelands/server/internal/app"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
	"github.com/LCmaster/freelands/server/internal/protocol"
	ws "github.com/coder/websocket"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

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

	waitNetworkReady(t, netMod, cancel)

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

	waitNetworkReady(t, netMod, cancel)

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

	ch := createTestCharacter(t, baseURL, login.Token, "Aldric")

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
		CharacterID:     ch.ID.String(),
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
	if snapPayload.LocalEntityID == "" {
		t.Fatal("expected initial snapshot to include non-empty local_entity_id")
	}
	if snapPayload.LocalEntityID == ch.ID.String() {
		t.Fatalf("expected local_entity_id (%s) to differ from character_id (%s)", snapPayload.LocalEntityID, ch.ID.String())
	}
	foundLocalPlayer := false
	for _, ent := range snapPayload.Entities {
		if ent.ID == snapPayload.LocalEntityID && ent.Kind == "player" {
			foundLocalPlayer = true
			if ent.Name != ch.Name {
				t.Fatalf("expected local player entity name %q, got %q", ch.Name, ent.Name)
			}
			if ent.Health == nil || ent.Health.Current != 125 || ent.Health.Maximum != 125 {
				t.Fatalf("expected local player entity health 125/125, got %+v", ent.Health)
			}
			break
		}
	}
	if !foundLocalPlayer {
		t.Fatalf("expected initial snapshot entities to contain player entity %s, got %+v", snapPayload.LocalEntityID, snapPayload.Entities)
	}

	_, resBytes, err := conn.Read(reqCtx)
	if err != nil {
		t.Fatalf("read player.resources event: %v", err)
	}
	resMsg, err := protocol.Decode(resBytes)
	if err != nil || resMsg.Action != protocol.ActionPlayerResources {
		t.Fatalf("expected player.resources after initial snapshot, got %+v err=%v", resMsg, err)
	}
	resPayload, err := protocol.DecodePayload[protocol.PlayerResourcesPayload](resMsg)
	if err != nil ||
		resPayload.StageID != loadPayload.StageID ||
		resPayload.EntityID != snapPayload.LocalEntityID ||
		resPayload.Stamina == nil ||
		resPayload.Stamina.Current != 110 ||
		resPayload.Stamina.Maximum != 110 {
		t.Fatalf("unexpected initial player.resources payload: %+v err=%v", resPayload, err)
	}

	_, invBytes, err := conn.Read(reqCtx)
	if err != nil {
		t.Fatalf("read player.inventory event: %v", err)
	}
	invMsg, err := protocol.Decode(invBytes)
	if err != nil || invMsg.Action != protocol.ActionPlayerInventory {
		t.Fatalf("expected player.inventory after player.resources, got %+v err=%v", invMsg, err)
	}
	invPayload, err := protocol.DecodePayload[protocol.PlayerInventoryPayload](invMsg)
	if err != nil ||
		invPayload.StageID != loadPayload.StageID ||
		invPayload.EntityID != snapPayload.LocalEntityID ||
		invPayload.Capacity <= 0 {
		t.Fatalf("unexpected initial player.inventory payload: %+v err=%v", invPayload, err)
	}

	_, progBytes, err := conn.Read(reqCtx)
	if err != nil {
		t.Fatalf("read player.progression event: %v", err)
	}
	progMsg, err := protocol.Decode(progBytes)
	if err != nil || progMsg.Action != protocol.ActionPlayerProgression {
		t.Fatalf("expected player.progression after player.inventory, got %+v err=%v", progMsg, err)
	}
	progPayload, err := protocol.DecodePayload[protocol.PlayerProgressionPayload](progMsg)
	if err != nil ||
		progPayload.StageID != loadPayload.StageID ||
		progPayload.EntityID != snapPayload.LocalEntityID ||
		len(progPayload.Proficiencies) != 9 ||
		progPayload.GlobalCapacity != 30 {
		t.Fatalf("unexpected initial player.progression payload: %+v err=%v", progPayload, err)
	}

	_, questBytes, err := conn.Read(reqCtx)
	if err != nil {
		t.Fatalf("read quest.state event: %v", err)
	}
	questMsg, err := protocol.Decode(questBytes)
	if err != nil || questMsg.Action != protocol.ActionQuestState {
		t.Fatalf("expected quest.state after player.progression, got %+v err=%v", questMsg, err)
	}
	questPayload, err := protocol.DecodePayload[protocol.QuestStatePayload](questMsg)
	if err != nil || questPayload.Quests == nil {
		t.Fatalf("unexpected initial quest.state payload: %+v err=%v", questPayload, err)
	}

	readNonSnapshot := func(action protocol.Action) protocol.Message {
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

func dialAndEnterStage(t *testing.T, baseURL, addr, username string) *ws.Conn {
	t.Helper()
	creds, _ := json.Marshal(network.AuthCredentialsRequest{
		Username: username,
		Password: "secretpass1",
	})
	regResp, err := newTestHTTPClient().Post(baseURL+"/api/auth/register", "application/json", bytes.NewReader(creds))
	if err != nil {
		t.Fatalf("register %s failed: %v", username, err)
	}
	_, _ = io.Copy(io.Discard, regResp.Body)
	regResp.Body.Close()
	if regResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on register, got %d", regResp.StatusCode)
	}

	loginResp, err := newTestHTTPClient().Post(baseURL+"/api/auth/login", "application/json", bytes.NewReader(creds))
	if err != nil {
		t.Fatalf("login %s failed: %v", username, err)
	}
	var login network.LoginResponse
	err = json.NewDecoder(loginResp.Body).Decode(&login)
	_, _ = io.Copy(io.Discard, loginResp.Body)
	loginResp.Body.Close()
	if err != nil || loginResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 login, got %d err=%v", loginResp.StatusCode, err)
	}

	ch := createTestCharacter(t, baseURL, login.Token, username)

	reqCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := ws.Dial(reqCtx, "ws://"+addr+"/ws", nil)
	if err != nil {
		t.Fatalf("ws.Dial failed: %v", err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })

	hsPayload, _ := json.Marshal(protocol.HandshakeRequestPayload{
		ProtocolVersion: protocol.ProtocolVersion,
		ClientVersion:   "0.1.0",
		Token:           login.Token,
		CharacterID:     ch.ID.String(),
	})
	hsReq, _ := (protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionHandshake,
		RequestID: "hs-" + username,
		Payload:   hsPayload,
	}).Marshal()
	if err := conn.Write(reqCtx, ws.MessageText, hsReq); err != nil {
		t.Fatalf("write handshake: %v", err)
	}

	// Read handshake response, stage.load, send stage.loaded, read initial snapshot.
	for {
		_, raw, err := conn.Read(reqCtx)
		if err != nil {
			t.Fatalf("read during stage entry: %v", err)
		}
		msg, err := protocol.Decode(raw)
		if err != nil {
			t.Fatalf("decode during stage entry: %v", err)
		}
		switch msg.Action {
		case protocol.ActionStageLoad:
			loadPayload, err := protocol.DecodePayload[protocol.LoadStagePayload](msg)
			if err != nil {
				t.Fatalf("decode stage.load: %v", err)
			}
			loadedPayload, _ := json.Marshal(protocol.StageLoadedPayload{StageID: loadPayload.StageID})
			loadedReq, _ := (protocol.Message{
				Type:      protocol.MsgRequest,
				Action:    protocol.ActionStageLoaded,
				RequestID: "loaded-" + username,
				Payload:   loadedPayload,
			}).Marshal()
			if err := conn.Write(reqCtx, ws.MessageText, loadedReq); err != nil {
				t.Fatalf("write stage.loaded: %v", err)
			}
		case protocol.ActionSnapshot:
			return conn
		}
	}
}
