package game

import (
	"context"
	"encoding/json"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/protocol"
	"github.com/google/uuid"
)

type busRecorder struct {
	mu        sync.Mutex
	reliable  map[events.ClientID][]protocol.Message
	snapshots map[events.ClientID][]protocol.Message
}

func newBusRecorder(bus *events.Bus) *busRecorder {
	rec := &busRecorder{
		reliable:  make(map[events.ClientID][]protocol.Message),
		snapshots: make(map[events.ClientID][]protocol.Message),
	}
	events.On(bus, func(evt events.SendMessage) {
		rec.mu.Lock()
		rec.reliable[evt.ClientID] = append(rec.reliable[evt.ClientID], evt.Message)
		rec.mu.Unlock()
	})
	events.On(bus, func(evt events.SendSnapshot) {
		rec.mu.Lock()
		rec.snapshots[evt.ClientID] = append(rec.snapshots[evt.ClientID], evt.Message)
		rec.mu.Unlock()
	})
	return rec
}

func (m *busRecorder) drainReliable(id events.ClientID) []protocol.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.reliable[id]
	m.reliable[id] = nil
	return out
}

func (m *busRecorder) latestSnapshot(id events.ClientID) (protocol.StageSnapshotPayload, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	snaps := m.snapshots[id]
	if len(snaps) == 0 {
		return protocol.StageSnapshotPayload{}, false
	}
	payload, err := protocol.DecodePayload[protocol.StageSnapshotPayload](snaps[len(snaps)-1])
	if err != nil {
		return protocol.StageSnapshotPayload{}, false
	}
	return payload, true
}

func (m *busRecorder) snapshotCount(id events.ClientID) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.snapshots[id])
}

func newStartedTestGame(t *testing.T) (*Game, *events.Bus, *busRecorder) {
	t.Helper()
	bus := events.NewBus()
	rec := newBusRecorder(bus)
	g := New(Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "town_square",
		Logger:       logger.Nop(),
	}, bus)
	if err := g.Start(context.Background()); err != nil {
		t.Fatalf("Game.Start failed: %v", err)
	}
	t.Cleanup(func() {
		_ = g.Stop(context.Background())
		bus.Close()
	})
	return g, bus, rec
}

func newReqMsg(t *testing.T, action, reqID string, payload any) protocol.Message {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    action,
		RequestID: reqID,
		Payload:   raw,
	}
}

func connectAndLoadStage(t *testing.T, g *Game, bus *events.Bus, rec *busRecorder, cid events.ClientID, accountID uuid.UUID, username string) stage.StageID {
	t.Helper()
	bus.Publish(events.ClientConnected{ClientID: cid, AccountID: accountID, Username: username})
	g.step(0.05)

	msgs := rec.drainReliable(cid)
	if len(msgs) != 1 || msgs[0].Action != protocol.ActionStageLoad {
		t.Fatalf("expected single stage.load message on connect, got %+v", msgs)
	}
	loadPayload, err := protocol.DecodePayload[protocol.LoadStagePayload](msgs[0])
	if err != nil {
		t.Fatalf("decode stage.load: %v", err)
	}
	sid := stage.StageID(uuid.MustParse(loadPayload.StageID))

	bus.Publish(events.ClientMessage{
		ClientID: cid,
		Message: newReqMsg(t, protocol.ActionStageLoaded, "req-loaded", protocol.StageLoadedPayload{
			StageID: loadPayload.StageID,
		}),
	})
	g.step(0.05)
	return sid
}

func findEntity(snap protocol.StageSnapshotPayload, id string) (protocol.EntitySnapshot, bool) {
	for _, ent := range snap.Entities {
		if ent.ID == id {
			return ent, true
		}
	}
	return protocol.EntitySnapshot{}, false
}

func TestConnectLoadMoveChatAndDuplicateHandshake(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)

	c1 := events.NewClientID()
	acc1 := uuid.New()
	c2 := events.NewClientID()
	acc2 := uuid.New()

	townID := connectAndLoadStage(t, g, bus, rec, c1, acc1, "Aldric")
	msgs1 := rec.drainReliable(c1)
	if len(msgs1) != 1 || msgs1[0].Action != protocol.ActionSnapshot {
		t.Fatalf("expected initial snapshot for c1, got %+v", msgs1)
	}

	// Second player joining triggers player.joined broadcast to c1.
	connectAndLoadStage(t, g, bus, rec, c2, acc2, "Lyra")
	msgs1AfterJoin := rec.drainReliable(c1)
	if len(msgs1AfterJoin) != 1 || msgs1AfterJoin[0].Action != protocol.ActionPlayerJoined {
		t.Fatalf("expected player.joined broadcast to c1, got %+v", msgs1AfterJoin)
	}
	_ = rec.drainReliable(c2)

	// Duplicate handshake is rejected with ErrAlreadyHandshaked.
	bus.Publish(events.ClientMessage{
		ClientID: c1,
		Message: newReqMsg(t, protocol.ActionHandshake, "dup-hs", protocol.HandshakeRequestPayload{
			ProtocolVersion: protocol.ProtocolVersion,
			ClientVersion:   "0.1.0",
			Token:           "tok",
		}),
	})
	g.step(0.05)
	dupMsgs := rec.drainReliable(c1)
	if len(dupMsgs) != 1 || dupMsgs[0].Action != protocol.ActionError {
		t.Fatalf("expected error on duplicate handshake, got %+v", dupMsgs)
	}
	errPayload, _ := protocol.DecodePayload[protocol.ErrorPayload](dupMsgs[0])
	if errPayload.Code != protocol.ErrAlreadyHandshaked {
		t.Fatalf("expected ErrAlreadyHandshaked, got %+v", errPayload)
	}

	// Chat message broadcasts to both players in stage.
	bus.Publish(events.ClientMessage{
		ClientID: c1,
		Message: newReqMsg(t, protocol.ActionChatMessage, "chat-1", protocol.ChatSendPayload{
			Text: "Hail, travelers!",
		}),
	})
	g.step(0.05)
	c1Chat := rec.drainReliable(c1)
	c2Chat := rec.drainReliable(c2)
	if len(c1Chat) != 1 || len(c2Chat) != 1 || c1Chat[0].Action != protocol.ActionChatMessage {
		t.Fatalf("expected chat broadcast to both clients, c1=%+v c2=%+v", c1Chat, c2Chat)
	}

	// Move player c1 toward (25, 20) and advance several ticks.
	destX, destZ := 25.0, 20.0
	bus.Publish(events.ClientMessage{
		ClientID: c1,
		Message: newReqMsg(t, protocol.ActionPlayerMove, "mv-1", protocol.MoveRequestPayload{
			X: &destX,
			Z: &destZ,
		}),
	})
	for range 25 {
		g.step(0.05)
	}
	mvResp := rec.drainReliable(c1)
	if len(mvResp) != 1 || mvResp[0].Action != protocol.ActionPlayerMove {
		t.Fatalf("expected player.move response, got %+v", mvResp)
	}

	snap, ok := rec.latestSnapshot(c1)
	if !ok || snap.StageID != townID.String() {
		t.Fatalf("expected latest snapshot in town_square, ok=%v snap=%+v", ok, snap)
	}
	p1Ent, ok := findEntity(snap, acc1.String())
	if !ok {
		t.Fatal("expected c1 entity in snapshot")
	}
	if math.Abs(p1Ent.Position.X-25.0) > 0.05 || math.Abs(p1Ent.Position.Z-20.0) > 0.05 {
		t.Fatalf("expected player to reach (25, 20), got %+v", p1Ent.Position)
	}
}

func TestPortalTransitionLockedDoorToggleAndNPCTalk(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)

	// Add a non-portal unlocked door near town_square default spawn (20, 20) to verify open/close toggle.
	town := g.stages[g.defaultStageID]
	toggleDoorID := uuid.New()
	town.SpawnEntity(toggleDoorID, stage.EntityObject, "test_door", stage.NewTransform(stage.Vec3{X: 21, Z: 20}))
	stage.Set(town.ECS, toggleDoorID, stage.DoorComponent{IsOpen: false})
	stage.Set(town.ECS, toggleDoorID, stage.InteractableComponent{Action: protocol.ActionDoorOpen, Label: "Open", Range: 3.5})

	c1 := events.NewClientID()
	acc1 := uuid.New()
	connectAndLoadStage(t, g, bus, rec, c1, acc1, "Aldric")
	_ = rec.drainReliable(c1)

	// Open & close non-portal door.
	bus.Publish(events.ClientMessage{
		ClientID: c1,
		Message:  newReqMsg(t, protocol.ActionDoorOpen, "open-1", protocol.InteractRequestPayload{TargetID: toggleDoorID.String()}),
	})
	g.step(0.05)
	openResp, _ := protocol.DecodePayload[protocol.InteractResponsePayload](rec.drainReliable(c1)[0])
	if !openResp.Success {
		t.Fatalf("expected open toggle door to succeed, got %+v", openResp)
	}
	doorComp, _ := stage.Get[stage.DoorComponent](town.ECS, toggleDoorID)
	if !doorComp.IsOpen {
		t.Fatal("expected DoorComponent.IsOpen to be true")
	}

	bus.Publish(events.ClientMessage{
		ClientID: c1,
		Message:  newReqMsg(t, protocol.ActionDoorClose, "close-1", protocol.InteractRequestPayload{TargetID: toggleDoorID.String()}),
	})
	g.step(0.05)
	closeResp, _ := protocol.DecodePayload[protocol.InteractResponsePayload](rec.drainReliable(c1)[0])
	if !closeResp.Success || doorComp.IsOpen {
		t.Fatalf("expected close toggle door to succeed and IsOpen=false, resp=%+v", closeResp)
	}

	// Move next to Inn Door portal (28, 16) and interact -> transitions to inn.
	px, pz := 27.0, 16.0
	bus.Publish(events.ClientMessage{
		ClientID: c1,
		Message:  newReqMsg(t, protocol.ActionPlayerMove, "mv-door", protocol.MoveRequestPayload{X: &px, Z: &pz}),
	})
	for range 40 {
		g.step(0.05)
	}
	_ = rec.drainReliable(c1)

	innDoorID := "11111111-0000-4000-8000-000000000003"
	bus.Publish(events.ClientMessage{
		ClientID: c1,
		Message:  newReqMsg(t, protocol.ActionDoorOpen, "portal-1", protocol.InteractRequestPayload{TargetID: innDoorID}),
	})
	g.step(0.05)

	portalMsgs := rec.drainReliable(c1)
	if len(portalMsgs) != 2 || portalMsgs[1].Action != protocol.ActionStageLoad {
		t.Fatalf("expected interact response + stage.load on portal open, got %+v", portalMsgs)
	}
	innLoad, _ := protocol.DecodePayload[protocol.LoadStagePayload](portalMsgs[1])
	innID := "22222222-2222-4222-8222-222222222222"
	if innLoad.StageID != innID {
		t.Fatalf("expected transition to inn (%s), got %+v", innID, innLoad)
	}

	// Finish loading into the inn.
	bus.Publish(events.ClientMessage{
		ClientID: c1,
		Message:  newReqMsg(t, protocol.ActionStageLoaded, "inn-loaded", protocol.StageLoadedPayload{StageID: innID}),
	})
	g.step(0.05)
	_ = rec.drainReliable(c1)

	// Walk to locked Cellar Door (18, 8) and try opening -> Success=false with locked message.
	cx, cz := 16.5, 8.0
	bus.Publish(events.ClientMessage{
		ClientID: c1,
		Message:  newReqMsg(t, protocol.ActionPlayerMove, "mv-cellar", protocol.MoveRequestPayload{X: &cx, Z: &cz}),
	})
	for range 60 {
		g.step(0.05)
	}
	_ = rec.drainReliable(c1)

	cellarDoorID := "22222222-0000-4000-8000-000000000006"
	bus.Publish(events.ClientMessage{
		ClientID: c1,
		Message:  newReqMsg(t, protocol.ActionDoorOpen, "cellar-1", protocol.InteractRequestPayload{TargetID: cellarDoorID}),
	})
	g.step(0.05)
	cellarResp, _ := protocol.DecodePayload[protocol.InteractResponsePayload](rec.drainReliable(c1)[0])
	if cellarResp.Success || cellarResp.Message == "" {
		t.Fatalf("expected locked cellar response with message, got %+v", cellarResp)
	}

	// Walk to Innkeeper (10, 5) and talk.
	kx, kz := 10.0, 7.0
	bus.Publish(events.ClientMessage{
		ClientID: c1,
		Message:  newReqMsg(t, protocol.ActionPlayerMove, "mv-npc", protocol.MoveRequestPayload{X: &kx, Z: &kz}),
	})
	for range 40 {
		g.step(0.05)
	}
	_ = rec.drainReliable(c1)

	innkeeperID := "22222222-0000-4000-8000-000000000002"
	bus.Publish(events.ClientMessage{
		ClientID: c1,
		Message:  newReqMsg(t, protocol.ActionNPCTalk, "talk-1", protocol.InteractRequestPayload{TargetID: innkeeperID}),
	})
	g.step(0.05)
	talkResp, _ := protocol.DecodePayload[protocol.InteractResponsePayload](rec.drainReliable(c1)[0])
	if !talkResp.Success || talkResp.Message == "" {
		t.Fatalf("expected npc.talk greeting, got %+v", talkResp)
	}
}

func TestKickOldLateDisconnectDoesNotEvictReplacementSession(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)

	accountID := uuid.New()
	c1 := events.NewClientID()
	c2 := events.NewClientID()

	connectAndLoadStage(t, g, bus, rec, c1, accountID, "Aldric")
	_ = rec.drainReliable(c1)

	// New client connects for the same account BEFORE old client's ClientDisconnected arrives.
	connectAndLoadStage(t, g, bus, rec, c2, accountID, "Aldric")
	_ = rec.drainReliable(c2)

	// Late ClientDisconnected arrives for kicked c1.
	bus.Publish(events.ClientDisconnected{ClientID: c1, AccountID: accountID})
	g.step(0.05)

	sess, ok := g.sessions.getByClient(c2)
	if !ok || sess.state != sessionStateStageLoaded {
		t.Fatalf("expected replacement session c2 to remain loaded, ok=%v sess=%+v", ok, sess)
	}
	town := g.stages[g.defaultStageID]
	if town.PlayerCount() != 1 {
		t.Fatalf("expected 1 active player in stage, got %d", town.PlayerCount())
	}
}

func TestGameRunAndStopLifecycleConcurrency(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()
	rec := newBusRecorder(bus)

	g := New(Options{
		TickRateHz:   50,
		DataDir:      "../../../data",
		DefaultStage: "town_square",
		Logger:       logger.Nop(),
	}, bus)

	if err := g.Start(context.Background()); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	runCtx, cancelRun := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- g.Run(runCtx)
	}()

	cid := events.NewClientID()
	accountID := uuid.New()
	bus.Publish(events.ClientConnected{ClientID: cid, AccountID: accountID, Username: "Aldric"})

	deadline := time.Now().Add(time.Second)
	var stageID string
	for time.Now().Before(deadline) {
		for _, m := range rec.drainReliable(cid) {
			if m.Action == protocol.ActionStageLoad {
				lp, _ := protocol.DecodePayload[protocol.LoadStagePayload](m)
				stageID = lp.StageID
			}
		}
		if stageID != "" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if stageID == "" {
		cancelRun()
		t.Fatal("timed out waiting for stage.load from Game.Run loop")
	}

	bus.Publish(events.ClientMessage{
		ClientID: cid,
		Message:  newReqMsg(t, protocol.ActionStageLoaded, "load-1", protocol.StageLoadedPayload{StageID: stageID}),
	})

	deadline = time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if rec.snapshotCount(cid) > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if rec.snapshotCount(cid) == 0 {
		cancelRun()
		t.Fatal("timed out waiting for simulation snapshots")
	}

	bus.Publish(events.ClientDisconnected{ClientID: cid, AccountID: accountID})

	stopCtx, cancelStop := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelStop()
	if err := g.Stop(stopCtx); err != nil {
		cancelRun()
		t.Fatalf("Stop failed: %v", err)
	}

	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("Run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		cancelRun()
		t.Fatal("timed out waiting for Run to exit after Stop")
	}
	cancelRun()
}
