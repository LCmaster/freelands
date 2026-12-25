package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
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
)

func newTestModules(t *testing.T, port int, dataDir string) (*events.Bus, *network.Network, *game.Game) {
	t.Helper()
	bus := events.NewBus()
	authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
	charSvc := character.New(character.NewMemoryCharacterStore())
	netMod := network.New(network.Options{
		Host:           "127.0.0.1",
		Port:           port,
		AllowedOrigins: []string{"*"},
		Logger:         logger.Nop(),
	}, bus, authSvc, charSvc)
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

func createTestCharacter(t *testing.T, baseURL, token, name string) character.Character {
	t.Helper()
	body, err := json.Marshal(struct {
		Name       string                        `json:"name"`
		Attributes character.CharacterAttributes `json:"attributes"`
	}{
		Name:       name,
		Attributes: character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	})
	if err != nil {
		t.Fatalf("marshal character request: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/characters", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new character request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := newTestHTTPClient().Do(req)
	if err != nil {
		t.Fatalf("create character failed: %v", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating character %q, got %d", name, resp.StatusCode)
	}
	var ch character.Character
	if err := json.NewDecoder(resp.Body).Decode(&ch); err != nil {
		t.Fatalf("decode character response: %v", err)
	}
	return ch
}

func waitNetworkReady(t *testing.T, netMod *network.Network, cancel context.CancelFunc) {
	t.Helper()
	select {
	case <-netMod.Ready():
	case <-time.After(2 * time.Second):
		if cancel != nil {
			cancel()
		}
		t.Fatal("timed out waiting for network listener")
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

func TestAppShutdownOrderingQuiescenceAndBusLifecycle(t *testing.T) {
	bus, netMod, gameMod := newTestModules(t, 0, "../../../data")
	a, err := app.New(app.Options{ShutdownTimeout: 2 * time.Second, Logger: logger.Nop()}, bus, netMod, gameMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	var (
		mu                   sync.Mutex
		discCount            int
		quiescentDuringDisc  bool
		busOpenDuringDisc    bool
		postCloseEventsCount atomic.Int32
	)

	events.On(bus, func(_ netevents.SessionDisconnected) {
		mu.Lock()
		discCount++
		quiescentDuringDisc = netMod.IsQuiescent()
		mu.Unlock()
		// While Network handler publishes SessionDisconnected, bus must still accept StageLoad/events.
		bus.Publish(gameevents.MoveResolved{SessionID: netevents.NewSessionID(), CorrelationID: "probe", Success: true})
	})
	events.On(bus, func(evt gameevents.MoveResolved) {
		if evt.CorrelationID == "probe" {
			mu.Lock()
			busOpenDuringDisc = true
			mu.Unlock()
		}
		if evt.CorrelationID == "after-close" {
			postCloseEventsCount.Add(1)
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- a.Run(ctx)
	}()

	waitNetworkReady(t, netMod, cancel)

	_ = dialAndEnterStage(t, "http://"+netMod.Addr(), netMod.Addr(), "Aldric")

	cancel()
	if err := <-runDone; err != nil {
		t.Fatalf("App.Run returned error: %v", err)
	}

	if !netMod.IsQuiescent() {
		t.Fatal("expected Network to be quiescent after App.Run shutdown")
	}

	mu.Lock()
	gotDisc := discCount
	gotQuiescentDuringDisc := quiescentDuringDisc
	gotBusOpenDuringDisc := busOpenDuringDisc
	mu.Unlock()

	if gotDisc != 1 {
		t.Fatalf("expected 1 SessionDisconnected during shutdown, got %d", gotDisc)
	}
	if gotQuiescentDuringDisc {
		t.Fatal("expected Network NOT to report quiescent before SessionDisconnected publication returned")
	}
	if !gotBusOpenDuringDisc {
		t.Fatal("expected shared bus to remain open during SessionDisconnected publication")
	}

	// Verify shared bus was closed only after modules stopped.
	bus.Publish(gameevents.MoveResolved{SessionID: netevents.NewSessionID(), CorrelationID: "after-close", Success: true})
	if got := postCloseEventsCount.Load(); got != 0 {
		t.Fatalf("expected closed bus to drop post-shutdown events, got %d", got)
	}

	// Repeated Stop calls after App.Run shutdown remain idempotent and safe.
	if err := netMod.Stop(context.Background()); err != nil {
		t.Fatalf("repeated network.Stop failed: %v", err)
	}
	if err := gameMod.Stop(context.Background()); err != nil {
		t.Fatalf("repeated game.Stop failed: %v", err)
	}
}

func TestAppEmergencyShutdownWhenNetworkTimesOut(t *testing.T) {
	bus, netMod, gameMod := newTestModules(t, 0, "../../../data")
	const shutdownBudget = 80 * time.Millisecond
	a, err := app.New(app.Options{ShutdownTimeout: shutdownBudget, Logger: logger.Nop()}, bus, netMod, gameMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	discEntered := make(chan struct{})
	releaseDisc := make(chan struct{})
	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(func() { close(releaseDisc) })
	}
	t.Cleanup(release)

	var discWG sync.WaitGroup
	discWG.Add(1)
	events.On(bus, func(_ netevents.SessionDisconnected) {
		close(discEntered)
		<-releaseDisc
		discWG.Done()
	})

	var postCloseEventsCount atomic.Int32
	events.On(bus, func(evt gameevents.MoveResolved) {
		if evt.CorrelationID == "after-emergency-close" {
			postCloseEventsCount.Add(1)
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- a.Run(ctx)
	}()

	waitNetworkReady(t, netMod, cancel)

	_ = dialAndEnterStage(t, "http://"+netMod.Addr(), netMod.Addr(), "Aldric")

	start := time.Now()
	cancel()

	var runErr error
	select {
	case runErr = <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("App.Run hung instead of entering bounded emergency shutdown")
	}
	elapsed := time.Since(start)

	if !errors.Is(runErr, app.ErrIncompleteNetworkShutdown) || !errors.Is(runErr, app.ErrNetworkShutdownTimeout) {
		t.Fatalf("expected ErrIncompleteNetworkShutdown + ErrNetworkShutdownTimeout on network quiescence timeout, got %v", runErr)
	}
	if errors.Is(runErr, app.ErrIncompleteGameShutdown) {
		t.Fatalf("expected Game EmergencyStop to complete cleanly within its reserved half-budget, got %v", runErr)
	}
	status := netMod.ShutdownStatus()
	if netMod.IsQuiescent() || status.Quiescent || status.WSQuiesced || status.ActiveWSConns != 1 {
		t.Fatalf("expected Network unwinding with 1 active WS conn, got %+v", status)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("expected bounded shutdown near %s, took %s", shutdownBudget, elapsed)
	}

	bus.Publish(gameevents.MoveResolved{SessionID: netevents.NewSessionID(), CorrelationID: "after-emergency-close", Success: true})
	if got := postCloseEventsCount.Load(); got != 0 {
		t.Fatalf("expected shared bus closed after App.Run emergency exit, got %d", got)
	}

	<-discEntered
	release()
	discWG.Wait()
}

func TestAppGameFatalOverflowCoordinatesNetworkBeforeGameShutdown(t *testing.T) {
	bus := events.NewBus()
	authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
	charSvc := character.New(character.NewMemoryCharacterStore())
	netMod := network.New(network.Options{
		Host:           "127.0.0.1",
		Port:           0,
		AllowedOrigins: []string{"*"},
		Logger:         logger.Nop(),
	}, bus, authSvc, charSvc)
	// TickRateHz=1 guarantees 3 synchronous disconnect publishes overflow LifecycleInboxSize=2 before tick runs.
	gameMod := game.New(game.Options{
		TickRateHz:         1,
		DataDir:            "../../../data",
		DefaultStage:       "town_square",
		LifecycleInboxSize: 2,
		Logger:             logger.Nop(),
	}, bus)
	a, err := app.New(app.Options{ShutdownTimeout: 2 * time.Second, Logger: logger.Nop()}, bus, netMod, gameMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	var (
		mu              sync.Mutex
		aldricSID       netevents.SessionID
		aldricDiscCount int
	)
	aldricConnected := make(chan struct{})
	aldricDiscEntered := make(chan struct{})
	releaseAldricDisc := make(chan struct{})
	var releaseOnce sync.Once
	releaseDisc := func() { releaseOnce.Do(func() { close(releaseAldricDisc) }) }
	t.Cleanup(releaseDisc)

	var discCompleted atomic.Bool
	faultedRejectionCh := make(chan gameevents.ActionRejected, 1)

	events.On(bus, func(evt netevents.SessionConnected) {
		mu.Lock()
		aldricSID = evt.SessionID
		mu.Unlock()
		close(aldricConnected)
	})
	events.On(bus, func(evt netevents.SessionDisconnected) {
		mu.Lock()
		isAldric := evt.SessionID == aldricSID
		if isAldric {
			aldricDiscCount++
		}
		mu.Unlock()
		if !isAldric {
			return
		}
		close(aldricDiscEntered)
		<-releaseAldricDisc
		discCompleted.Store(true)
	})
	events.On(bus, func(evt gameevents.ActionRejected) {
		if evt.CorrelationID == "probe-while-faulted" {
			select {
			case faultedRejectionCh <- evt:
			default:
			}
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runDone := make(chan error, 1)
	go func() {
		runDone <- a.Run(ctx)
	}()

	waitNetworkReady(t, netMod, cancel)

	_ = dialAndEnterStage(t, "http://"+netMod.Addr(), netMod.Addr(), "Aldric")
	<-aldricConnected

	// Trigger lifecycle overflow deterministically via 3 synthetic distinct SessionDisconnected events.
	for range 3 {
		bus.Publish(netevents.SessionDisconnected{SessionID: netevents.NewSessionID(), AccountID: uuid.New()})
	}

	select {
	case <-gameMod.Fatal():
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Game.Fatal()")
	}
	if !gameMod.IsFaulted() || !errors.Is(gameMod.FatalErr(), game.ErrLifecycleOverflow) {
		t.Fatalf("expected faulted Game with ErrLifecycleOverflow, faulted=%v err=%v", gameMod.IsFaulted(), gameMod.FatalErr())
	}

	// App must stop Network first, which closes Aldric's WS handler and triggers Aldric's SessionDisconnected.
	select {
	case <-aldricDiscEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("App did not initiate Network shutdown after Game.Fatal()")
	}

	// While Aldric's WS handler is kept alive at the barrier, Network is not quiescent and Game inbox must remain open.
	if netMod.IsQuiescent() {
		t.Fatal("Network reported quiescent prematurely while WS handler still in SessionDisconnected")
	}
	select {
	case err := <-runDone:
		t.Fatalf("App.Run exited prematurely before Network quiesced: %v", err)
	default:
	}

	// Game is still subscribed & faulted (not closed): a gameplay probe returns ActionRejected{RejectionServerBusy} over open bus.
	mu.Lock()
	sidCopy := aldricSID
	mu.Unlock()
	bus.Publish(gameevents.MoveRequested{SessionID: sidCopy, CorrelationID: "probe-while-faulted", X: 21, Z: 20})
	select {
	case rej := <-faultedRejectionCh:
		if rej.Code != gameevents.RejectionServerBusy {
			t.Fatalf("expected RejectionServerBusy while faulted, got %+v", rej)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected Game to remain subscribed (faulted, not closed) while Network shuts down")
	}

	// Release Aldric's WS handler -> Network finishes quiescence -> Game completes shutdown -> App returns original fatal error.
	releaseDisc()

	var runErr error
	select {
	case runErr = <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for App.Run completion after releasing handler")
	}

	if !errors.Is(runErr, game.ErrLifecycleOverflow) {
		t.Fatalf("expected App.Run to return game.ErrLifecycleOverflow, got %v", runErr)
	}
	if errors.Is(runErr, app.ErrIncompleteNetworkShutdown) || errors.Is(runErr, app.ErrIncompleteGameShutdown) {
		t.Fatalf("did not expect incomplete shutdown errors, got %v", runErr)
	}
	if !netMod.IsQuiescent() {
		t.Fatal("expected Network quiescent after App.Run finished")
	}
	if !discCompleted.Load() {
		t.Fatal("expected Aldric disconnect publication to finish before App shutdown returned")
	}
	mu.Lock()
	gotCount := aldricDiscCount
	mu.Unlock()
	if gotCount != 1 {
		t.Fatalf("expected 1 SessionDisconnected for Aldric, got %d", gotCount)
	}
}

func TestAppConcurrentSignalAndGameFatalPreservesFatalError(t *testing.T) {
	bus := events.NewBus()
	authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
	charSvc := character.New(character.NewMemoryCharacterStore())
	netMod := network.New(network.Options{
		Host:           "127.0.0.1",
		Port:           0,
		AllowedOrigins: []string{"*"},
		Logger:         logger.Nop(),
	}, bus, authSvc, charSvc)
	gameMod := game.New(game.Options{
		TickRateHz:         1,
		DataDir:            "../../../data",
		DefaultStage:       "town_square",
		LifecycleInboxSize: 2,
		Logger:             logger.Nop(),
	}, bus)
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

	_ = dialAndEnterStage(t, "http://"+netMod.Addr(), netMod.Addr(), "Aldric")

	startGate := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-startGate
		for range 3 {
			bus.Publish(netevents.SessionDisconnected{SessionID: netevents.NewSessionID(), AccountID: uuid.New()})
		}
	}()
	go func() {
		defer wg.Done()
		<-startGate
		cancel()
	}()
	close(startGate)
	wg.Wait()

	var runErr error
	select {
	case runErr = <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for App.Run completion under concurrent triggers")
	}

	if !errors.Is(runErr, game.ErrLifecycleOverflow) {
		t.Fatalf("expected App.Run to preserve game.ErrLifecycleOverflow when signal and fatal race, got %v", runErr)
	}
	if errors.Is(runErr, app.ErrIncompleteNetworkShutdown) || errors.Is(runErr, app.ErrIncompleteGameShutdown) {
		t.Fatalf("did not expect incomplete shutdown error, got %v", runErr)
	}
	if !netMod.IsQuiescent() {
		t.Fatal("expected Network quiescent")
	}
}

type stubFailListener struct {
	net.Listener
	acceptTrigger chan error
	closeErr      error
	closeOnce     sync.Once
}

func (l *stubFailListener) Accept() (net.Conn, error) {
	type res struct {
		c   net.Conn
		err error
	}
	ch := make(chan res, 1)
	go func() {
		c, err := l.Listener.Accept()
		ch <- res{c: c, err: err}
	}()
	select {
	case r := <-ch:
		return r.c, r.err
	case err := <-l.acceptTrigger:
		return nil, err
	}
}

func (l *stubFailListener) Close() error {
	l.closeOnce.Do(func() {
		_ = l.Listener.Close()
	})
	return l.closeErr
}

func TestAppNetworkShutdownNonTimeoutFailureAndFatalAccept(t *testing.T) {
	t.Run("non-timeout Network.Stop failure enters emergency stop without ErrNetworkShutdownTimeout", func(t *testing.T) {
		rawLn, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen failed: %v", err)
		}
		errCloseFail := errors.New("listener close failure")
		fl := &stubFailListener{Listener: rawLn, closeErr: errCloseFail}

		bus := events.NewBus()
		var postCloseCount atomic.Int32
		events.On(bus, func(_ gameevents.MoveResolved) {
			postCloseCount.Add(1)
		})

		authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
		charSvc := character.New(character.NewMemoryCharacterStore())
		netMod := network.New(network.Options{
			Host:           "127.0.0.1",
			Port:           0,
			Listener:       fl,
			AllowedOrigins: []string{"*"},
			Logger:         logger.Nop(),
		}, bus, authSvc, charSvc)
		gameMod := game.New(game.Options{
			TickRateHz:   20,
			DataDir:      "../../../data",
			DefaultStage: "town_square",
			Logger:       logger.Nop(),
		}, bus)
		a, err := app.New(app.Options{ShutdownTimeout: time.Second, Logger: logger.Nop()}, bus, netMod, gameMod)
		if err != nil {
			t.Fatalf("app.New failed: %v", err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		runDone := make(chan error, 1)
		go func() {
			runDone <- a.Run(ctx)
		}()
		waitNetworkReady(t, netMod, cancel)
		cancel()

		runErr := <-runDone
		if !errors.Is(runErr, app.ErrIncompleteNetworkShutdown) || !errors.Is(runErr, errCloseFail) {
			t.Fatalf("expected ErrIncompleteNetworkShutdown wrapping errCloseFail, got %v", runErr)
		}
		if errors.Is(runErr, app.ErrNetworkShutdownTimeout) {
			t.Fatalf("non-timeout failure must not wrap ErrNetworkShutdownTimeout, got %v", runErr)
		}
		bus.Publish(gameevents.MoveResolved{SessionID: netevents.NewSessionID(), CorrelationID: "after", Success: true})
		if postCloseCount.Load() != 0 {
			t.Fatalf("expected bus closed strictly last, got %d deliveries", postCloseCount.Load())
		}
	})

	t.Run("Network.Run fatal error coordinates clean shutdown and closes bus last", func(t *testing.T) {
		rawLn, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen failed: %v", err)
		}
		errAcceptFatal := errors.New("fatal accept error")
		fl := &stubFailListener{Listener: rawLn, acceptTrigger: make(chan error, 1)}

		bus := events.NewBus()
		var postCloseCount atomic.Int32
		events.On(bus, func(_ gameevents.MoveResolved) {
			postCloseCount.Add(1)
		})

		authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
		charSvc := character.New(character.NewMemoryCharacterStore())
		netMod := network.New(network.Options{
			Host:           "127.0.0.1",
			Port:           0,
			Listener:       fl,
			AllowedOrigins: []string{"*"},
			Logger:         logger.Nop(),
		}, bus, authSvc, charSvc)
		gameMod := game.New(game.Options{
			TickRateHz:   20,
			DataDir:      "../../../data",
			DefaultStage: "town_square",
			Logger:       logger.Nop(),
		}, bus)
		a, err := app.New(app.Options{ShutdownTimeout: time.Second, Logger: logger.Nop()}, bus, netMod, gameMod)
		if err != nil {
			t.Fatalf("app.New failed: %v", err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		runDone := make(chan error, 1)
		go func() {
			runDone <- a.Run(ctx)
		}()
		waitNetworkReady(t, netMod, cancel)

		fl.acceptTrigger <- errAcceptFatal

		var runErr error
		select {
		case runErr = <-runDone:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for App.Run after fatal Accept error")
		}
		if !errors.Is(runErr, errAcceptFatal) {
			t.Fatalf("expected fatal accept error preserved, got %v", runErr)
		}
		if errors.Is(runErr, app.ErrIncompleteNetworkShutdown) || errors.Is(runErr, app.ErrIncompleteGameShutdown) {
			t.Fatalf("unexpected incomplete shutdown error on clean teardown, got %v", runErr)
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected Network quiescent")
		}
		bus.Publish(gameevents.MoveResolved{SessionID: netevents.NewSessionID(), CorrelationID: "after", Success: true})
		if postCloseCount.Load() != 0 {
			t.Fatalf("expected bus closed after fatal network teardown")
		}
	})
}

func TestAppImmediateCancelStartupShutdownRace(t *testing.T) {
	for range 10 {
		bus, netMod, gameMod := newTestModules(t, 0, "../../../data")
		a, err := app.New(app.Options{ShutdownTimeout: time.Second, Logger: logger.Nop()}, bus, netMod, gameMod)
		if err != nil {
			t.Fatalf("app.New failed: %v", err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		if err := a.Run(ctx); err != nil {
			t.Fatalf("expected immediate cancelled Run to shut down cleanly with nil, got %v", err)
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected Network quiescent after immediate cancel")
		}
	}
}
