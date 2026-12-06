package game

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/google/uuid"
)

type busRecorder struct {
	mu           sync.Mutex
	stageLoads   map[uuid.UUID][]gameevents.StageLoadAssigned
	snapshots    map[uuid.UUID][]gameevents.StageSnapshotUpdated
	joins        map[uuid.UUID][]gameevents.PlayerJoinedStage
	leaves       map[uuid.UUID][]gameevents.PlayerLeftStage
	chats        map[uuid.UUID][]gameevents.ChatMessageBroadcast
	moves        map[uuid.UUID][]gameevents.MoveResolved
	interactions map[uuid.UUID][]gameevents.InteractionResolved
	rejections   map[uuid.UUID][]gameevents.ActionRejected
}

func newBusRecorder(bus *events.Bus) *busRecorder {
	rec := &busRecorder{
		stageLoads:   make(map[uuid.UUID][]gameevents.StageLoadAssigned),
		snapshots:    make(map[uuid.UUID][]gameevents.StageSnapshotUpdated),
		joins:        make(map[uuid.UUID][]gameevents.PlayerJoinedStage),
		leaves:       make(map[uuid.UUID][]gameevents.PlayerLeftStage),
		chats:        make(map[uuid.UUID][]gameevents.ChatMessageBroadcast),
		moves:        make(map[uuid.UUID][]gameevents.MoveResolved),
		interactions: make(map[uuid.UUID][]gameevents.InteractionResolved),
		rejections:   make(map[uuid.UUID][]gameevents.ActionRejected),
	}
	events.On(bus, func(evt gameevents.StageLoadAssigned) {
		rec.mu.Lock()
		rec.stageLoads[evt.SessionID] = append(rec.stageLoads[evt.SessionID], evt)
		rec.mu.Unlock()
	})
	events.On(bus, func(evt gameevents.StageSnapshotUpdated) {
		rec.mu.Lock()
		for _, sid := range evt.Recipients {
			rec.snapshots[sid] = append(rec.snapshots[sid], evt)
		}
		rec.mu.Unlock()
	})
	events.On(bus, func(evt gameevents.PlayerJoinedStage) {
		rec.mu.Lock()
		for _, sid := range evt.Recipients {
			rec.joins[sid] = append(rec.joins[sid], evt)
		}
		rec.mu.Unlock()
	})
	events.On(bus, func(evt gameevents.PlayerLeftStage) {
		rec.mu.Lock()
		for _, sid := range evt.Recipients {
			rec.leaves[sid] = append(rec.leaves[sid], evt)
		}
		rec.mu.Unlock()
	})
	events.On(bus, func(evt gameevents.ChatMessageBroadcast) {
		rec.mu.Lock()
		for _, sid := range evt.Recipients {
			rec.chats[sid] = append(rec.chats[sid], evt)
		}
		rec.mu.Unlock()
	})
	events.On(bus, func(evt gameevents.MoveResolved) {
		rec.mu.Lock()
		rec.moves[evt.SessionID] = append(rec.moves[evt.SessionID], evt)
		rec.mu.Unlock()
	})
	events.On(bus, func(evt gameevents.InteractionResolved) {
		rec.mu.Lock()
		rec.interactions[evt.SessionID] = append(rec.interactions[evt.SessionID], evt)
		rec.mu.Unlock()
	})
	events.On(bus, func(evt gameevents.ActionRejected) {
		rec.mu.Lock()
		rec.rejections[evt.SessionID] = append(rec.rejections[evt.SessionID], evt)
		rec.mu.Unlock()
	})
	return rec
}

func drainMap[T any](mu *sync.Mutex, m map[uuid.UUID][]T, id uuid.UUID) []T {
	mu.Lock()
	defer mu.Unlock()
	out := m[id]
	m[id] = nil
	return out
}

func (r *busRecorder) drainStageLoads(id uuid.UUID) []gameevents.StageLoadAssigned {
	return drainMap(&r.mu, r.stageLoads, id)
}

func (r *busRecorder) drainSnapshots(id uuid.UUID) []gameevents.StageSnapshotUpdated {
	return drainMap(&r.mu, r.snapshots, id)
}

func (r *busRecorder) latestSnapshot(id uuid.UUID) (gameevents.StageSnapshotUpdated, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	snaps := r.snapshots[id]
	if len(snaps) == 0 {
		return gameevents.StageSnapshotUpdated{}, false
	}
	return snaps[len(snaps)-1], true
}

func (r *busRecorder) snapshotCount(id uuid.UUID) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.snapshots[id])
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

func connectAndLoadStage(t *testing.T, g *Game, bus *events.Bus, rec *busRecorder, sid netevents.SessionID, accountID uuid.UUID, username string) stage.StageID {
	t.Helper()
	bus.Publish(netevents.SessionConnected{SessionID: sid, AccountID: accountID, Username: username})
	g.step(0.05)

	loads := rec.drainStageLoads(sid)
	if len(loads) != 1 {
		t.Fatalf("expected single StageLoadAssigned on connect, got %+v", loads)
	}
	stageID := loads[0].StageID

	bus.Publish(gameevents.StageLoadedRequested{
		SessionID:     sid,
		CorrelationID: "req-loaded",
		StageID:       stageID,
	})
	g.step(0.05)
	return stage.StageID(stageID)
}

func findEntity(snap gameevents.StageSnapshotUpdated, id uuid.UUID) (gameevents.EntityView, bool) {
	for _, ent := range snap.Entities {
		if ent.ID == id {
			return ent, true
		}
	}
	return gameevents.EntityView{}, false
}

func TestConnectLoadMoveChatAndStageStateGuard(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)

	s1 := netevents.NewSessionID()
	acc1 := uuid.New()
	s2 := netevents.NewSessionID()
	acc2 := uuid.New()

	// Action before StageLoadedRequested finishes is rejected with RejectionInvalidStageState.
	bus.Publish(netevents.SessionConnected{SessionID: s1, AccountID: acc1, Username: "Aldric"})
	g.step(0.05)
	loads := rec.drainStageLoads(s1)
	if len(loads) != 1 {
		t.Fatalf("expected StageLoadAssigned, got %+v", loads)
	}
	bus.Publish(gameevents.MoveRequested{SessionID: s1, CorrelationID: "early-mv", X: 1, Z: 1})
	g.step(0.05)
	rejects := drainMap(&rec.mu, rec.rejections, s1)
	if len(rejects) != 1 || rejects[0].Code != gameevents.RejectionInvalidStageState || rejects[0].CorrelationID != "early-mv" {
		t.Fatalf("expected RejectionInvalidStageState, got %+v", rejects)
	}

	bus.Publish(gameevents.StageLoadedRequested{SessionID: s1, CorrelationID: "load-1", StageID: loads[0].StageID})
	g.step(0.05)
	townID := stage.StageID(loads[0].StageID)

	snaps1 := rec.drainSnapshots(s1)
	if len(snaps1) == 0 || !snaps1[0].Reliable {
		t.Fatalf("expected reliable initial snapshot for s1, got %+v", snaps1)
	}

	// Second player joining emits PlayerJoinedStage to s1.
	connectAndLoadStage(t, g, bus, rec, s2, acc2, "Lyra")
	joins1 := drainMap(&rec.mu, rec.joins, s1)
	if len(joins1) != 1 || joins1[0].PlayerName != "Lyra" {
		t.Fatalf("expected PlayerJoinedStage for Lyra to s1, got %+v", joins1)
	}
	_ = rec.drainSnapshots(s2)

	// Chat broadcasts to both players in stage.
	bus.Publish(gameevents.ChatRequested{SessionID: s1, CorrelationID: "chat-1", Text: "Hail, travelers!"})
	g.step(0.05)
	s1Chats := drainMap(&rec.mu, rec.chats, s1)
	s2Chats := drainMap(&rec.mu, rec.chats, s2)
	if len(s1Chats) != 1 || len(s2Chats) != 1 || s1Chats[0].Text != "Hail, travelers!" {
		t.Fatalf("expected chat broadcast to both sessions, s1=%+v s2=%+v", s1Chats, s2Chats)
	}

	// Move player s1 toward (25, 20) and advance several ticks.
	bus.Publish(gameevents.MoveRequested{SessionID: s1, CorrelationID: "mv-1", X: 25.0, Z: 20.0})
	for range 25 {
		g.step(0.05)
	}
	mvRes := drainMap(&rec.mu, rec.moves, s1)
	if len(mvRes) != 1 || !mvRes[0].Success || mvRes[0].CorrelationID != "mv-1" {
		t.Fatalf("expected MoveResolved success, got %+v", mvRes)
	}

	snap, ok := rec.latestSnapshot(s1)
	if !ok || snap.StageID != uuid.UUID(townID) || snap.Reliable {
		t.Fatalf("expected latest droppable tick snapshot in town_square, ok=%v snap=%+v", ok, snap)
	}
	p1Ent, ok := findEntity(snap, acc1)
	if !ok {
		t.Fatal("expected s1 entity in snapshot")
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
	stage.Set(town.ECS, toggleDoorID, stage.InteractableComponent{Action: stage.ActionDoorOpen, Label: "Open", Range: 3.5})

	s1 := netevents.NewSessionID()
	acc1 := uuid.New()
	connectAndLoadStage(t, g, bus, rec, s1, acc1, "Aldric")
	_ = rec.drainSnapshots(s1)

	// Open & close non-portal door.
	bus.Publish(gameevents.DoorOpenRequested{SessionID: s1, CorrelationID: "open-1", TargetID: toggleDoorID})
	g.step(0.05)
	openRes := drainMap(&rec.mu, rec.interactions, s1)
	if len(openRes) != 1 || !openRes[0].Success || openRes[0].Action != stage.ActionDoorOpen {
		t.Fatalf("expected open toggle door to succeed, got %+v", openRes)
	}
	doorComp, _ := stage.Get[stage.DoorComponent](town.ECS, toggleDoorID)
	if !doorComp.IsOpen {
		t.Fatal("expected DoorComponent.IsOpen to be true")
	}

	bus.Publish(gameevents.DoorCloseRequested{SessionID: s1, CorrelationID: "close-1", TargetID: toggleDoorID})
	g.step(0.05)
	closeRes := drainMap(&rec.mu, rec.interactions, s1)
	if len(closeRes) != 1 || !closeRes[0].Success || closeRes[0].Action != stage.ActionDoorClose || doorComp.IsOpen {
		t.Fatalf("expected close toggle door to succeed and IsOpen=false, res=%+v", closeRes)
	}

	// Move next to Inn Door portal (28, 16) and interact -> transitions to inn.
	bus.Publish(gameevents.MoveRequested{SessionID: s1, CorrelationID: "mv-door", X: 27.0, Z: 16.0})
	for range 40 {
		g.step(0.05)
	}
	_ = drainMap(&rec.mu, rec.moves, s1)

	innDoorID := uuid.MustParse("11111111-0000-4000-8000-000000000003")
	bus.Publish(gameevents.DoorOpenRequested{SessionID: s1, CorrelationID: "portal-1", TargetID: innDoorID})
	g.step(0.05)

	interRes := drainMap(&rec.mu, rec.interactions, s1)
	portalLoads := rec.drainStageLoads(s1)
	innID := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	if len(interRes) != 1 || !interRes[0].Success || len(portalLoads) != 1 || portalLoads[0].StageID != innID {
		t.Fatalf("expected portal success + StageLoadAssigned to inn, inter=%+v loads=%+v", interRes, portalLoads)
	}

	// Finish loading into the inn.
	bus.Publish(gameevents.StageLoadedRequested{SessionID: s1, CorrelationID: "inn-loaded", StageID: innID})
	g.step(0.05)
	_ = rec.drainSnapshots(s1)

	// Walk to locked Cellar Door (18, 8) and try opening -> Success=false with locked message.
	bus.Publish(gameevents.MoveRequested{SessionID: s1, CorrelationID: "mv-cellar", X: 16.5, Z: 8.0})
	for range 60 {
		g.step(0.05)
	}
	_ = drainMap(&rec.mu, rec.moves, s1)

	cellarDoorID := uuid.MustParse("22222222-0000-4000-8000-000000000006")
	bus.Publish(gameevents.DoorOpenRequested{SessionID: s1, CorrelationID: "cellar-1", TargetID: cellarDoorID})
	g.step(0.05)
	cellarRes := drainMap(&rec.mu, rec.interactions, s1)
	if len(cellarRes) != 1 || cellarRes[0].Success || cellarRes[0].Message == "" {
		t.Fatalf("expected locked cellar response with message, got %+v", cellarRes)
	}

	// Walk to Innkeeper (10, 5) and talk.
	bus.Publish(gameevents.MoveRequested{SessionID: s1, CorrelationID: "mv-npc", X: 10.0, Z: 7.0})
	for range 40 {
		g.step(0.05)
	}
	_ = drainMap(&rec.mu, rec.moves, s1)

	innkeeperID := uuid.MustParse("22222222-0000-4000-8000-000000000002")
	bus.Publish(gameevents.NPCTalkRequested{SessionID: s1, CorrelationID: "talk-1", TargetID: innkeeperID})
	g.step(0.05)
	talkRes := drainMap(&rec.mu, rec.interactions, s1)
	if len(talkRes) != 1 || !talkRes[0].Success || talkRes[0].Message == "" || talkRes[0].Action != stage.ActionNPCTalk {
		t.Fatalf("expected npc.talk greeting, got %+v", talkRes)
	}
}

func TestKickOldLateDisconnectDoesNotEvictReplacementSession(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)

	accountID := uuid.New()
	s1 := netevents.NewSessionID()
	s2 := netevents.NewSessionID()

	connectAndLoadStage(t, g, bus, rec, s1, accountID, "Aldric")
	_ = rec.drainSnapshots(s1)

	// New session connects for the same account BEFORE old session's SessionDisconnected arrives.
	connectAndLoadStage(t, g, bus, rec, s2, accountID, "Aldric")
	_ = rec.drainSnapshots(s2)

	// Late SessionDisconnected arrives for kicked s1.
	bus.Publish(netevents.SessionDisconnected{SessionID: s1, AccountID: accountID})
	g.step(0.05)

	sess, ok := g.sessions.getBySession(s2)
	if !ok || sess.state != sessionStateStageLoaded {
		t.Fatalf("expected replacement session s2 to remain loaded, ok=%v sess=%+v", ok, sess)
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

	sid := netevents.NewSessionID()
	accountID := uuid.New()
	bus.Publish(netevents.SessionConnected{SessionID: sid, AccountID: accountID, Username: "Aldric"})

	deadline := time.Now().Add(time.Second)
	var stageID uuid.UUID
	for time.Now().Before(deadline) {
		for _, m := range rec.drainStageLoads(sid) {
			stageID = m.StageID
		}
		if stageID != uuid.Nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if stageID == uuid.Nil {
		cancelRun()
		t.Fatal("timed out waiting for StageLoadAssigned from Game.Run loop")
	}

	bus.Publish(gameevents.StageLoadedRequested{
		SessionID:     sid,
		CorrelationID: "load-1",
		StageID:       stageID,
	})

	deadline = time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if rec.snapshotCount(sid) > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if rec.snapshotCount(sid) == 0 {
		cancelRun()
		t.Fatal("timed out waiting for simulation snapshots")
	}

	bus.Publish(netevents.SessionDisconnected{SessionID: sid, AccountID: accountID})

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
