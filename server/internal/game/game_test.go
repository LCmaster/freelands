package game

import (
	"context"
	"errors"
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
	if len(snaps1) == 0 || !snaps1[0].Initial {
		t.Fatalf("expected initial snapshot for s1, got %+v", snaps1)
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
	if !ok || snap.StageID != uuid.UUID(townID) || snap.Initial {
		t.Fatalf("expected latest periodic tick snapshot in town_square, ok=%v snap=%+v", ok, snap)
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

	// Add an unsupported interactable action entity to verify snapshots omit invalid actions cleanly.
	invalidInteractID := uuid.New()
	town.SpawnEntity(invalidInteractID, stage.EntityObject, "mystery_object", stage.NewTransform(stage.Vec3{X: 22, Z: 20}))
	stage.Set(town.ECS, invalidInteractID, stage.InteractableComponent{Action: "custom.unsupported", Label: "Unknown", Range: 2.0})

	s1 := netevents.NewSessionID()
	acc1 := uuid.New()
	connectAndLoadStage(t, g, bus, rec, s1, acc1, "Aldric")
	initSnaps := rec.drainSnapshots(s1)
	if len(initSnaps) == 0 || !initSnaps[0].Initial {
		t.Fatalf("expected initial snapshot for s1, got %+v", initSnaps)
	}
	if doorEnt, ok := findEntity(initSnaps[0], toggleDoorID); !ok || doorEnt.Interactable == nil || doorEnt.Interactable.Action != gameevents.InteractionDoorOpen {
		t.Fatalf("expected typed InteractionDoorOpen in initial snapshot, got %+v", doorEnt)
	}
	townGuardID := uuid.MustParse("11111111-0000-4000-8000-000000000004")
	if npcEnt, ok := findEntity(initSnaps[0], townGuardID); !ok || npcEnt.Interactable == nil || npcEnt.Interactable.Action != gameevents.InteractionNPCTalk {
		t.Fatalf("expected typed InteractionNPCTalk in initial snapshot, got %+v", npcEnt)
	}
	if badEnt, ok := findEntity(initSnaps[0], invalidInteractID); !ok || badEnt.Interactable != nil {
		t.Fatalf("expected unsupported InteractableComponent action omitted from EntityView, got %+v", badEnt)
	}

	// Open & close non-portal door.
	bus.Publish(gameevents.DoorOpenRequested{SessionID: s1, CorrelationID: "open-1", TargetID: toggleDoorID})
	g.step(0.05)
	openRes := drainMap(&rec.mu, rec.interactions, s1)
	if len(openRes) != 1 || !openRes[0].Success || openRes[0].Action != gameevents.InteractionDoorOpen {
		t.Fatalf("expected open toggle door to succeed, got %+v", openRes)
	}
	doorComp, _ := stage.Get[stage.DoorComponent](town.ECS, toggleDoorID)
	if !doorComp.IsOpen {
		t.Fatal("expected DoorComponent.IsOpen to be true")
	}
	if snapAfterOpen, ok := rec.latestSnapshot(s1); !ok {
		t.Fatal("expected snapshot after open")
	} else if doorEnt, ok := findEntity(snapAfterOpen, toggleDoorID); !ok || doorEnt.Interactable == nil || doorEnt.Interactable.Action != gameevents.InteractionDoorClose {
		t.Fatalf("expected typed InteractionDoorClose after opening door, got %+v", doorEnt)
	}

	bus.Publish(gameevents.DoorCloseRequested{SessionID: s1, CorrelationID: "close-1", TargetID: toggleDoorID})
	g.step(0.05)
	closeRes := drainMap(&rec.mu, rec.interactions, s1)
	if len(closeRes) != 1 || !closeRes[0].Success || closeRes[0].Action != gameevents.InteractionDoorClose || doorComp.IsOpen {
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
	if len(talkRes) != 1 || !talkRes[0].Success || talkRes[0].Message == "" || talkRes[0].Action != gameevents.InteractionNPCTalk {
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

	sid := netevents.NewSessionID()
	accountID := uuid.New()
	stageLoadCh := make(chan uuid.UUID, 1)
	firstSnapCh := make(chan struct{})
	var snapOnce sync.Once

	events.On(bus, func(evt gameevents.StageLoadAssigned) {
		if evt.SessionID == sid {
			select {
			case stageLoadCh <- evt.StageID:
			default:
			}
		}
	})
	events.On(bus, func(evt gameevents.StageSnapshotUpdated) {
		for _, r := range evt.Recipients {
			if r == sid {
				snapOnce.Do(func() { close(firstSnapCh) })
			}
		}
	})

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

	bus.Publish(netevents.SessionConnected{SessionID: sid, AccountID: accountID, Username: "Aldric"})

	var stageID uuid.UUID
	select {
	case stageID = <-stageLoadCh:
	case <-time.After(2 * time.Second):
		cancelRun()
		t.Fatal("timed out waiting for StageLoadAssigned from Game.Run loop")
	}

	bus.Publish(gameevents.StageLoadedRequested{
		SessionID:     sid,
		CorrelationID: "load-1",
		StageID:       stageID,
	})

	select {
	case <-firstSnapCh:
	case <-time.After(2 * time.Second):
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

	if len(g.sessions.bySession) != 0 || len(g.sessions.byPlayer) != 0 {
		t.Fatalf("expected all sessions cleaned up on shutdown, got bySession=%d byPlayer=%d", len(g.sessions.bySession), len(g.sessions.byPlayer))
	}
	if town := g.stages[g.defaultStageID]; town.PlayerCount() != 0 {
		t.Fatalf("expected default stage empty after disconnect drain, got %d players", town.PlayerCount())
	}
}

func TestGameDoesNotSubscribeBeforeStart(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	g := New(Options{
		TickRateHz:   20,
		DataDir:      "./nonexistent-data-dir",
		DefaultStage: "town_square",
		Logger:       logger.Nop(),
	}, bus)

	bus.Publish(netevents.SessionConnected{SessionID: netevents.NewSessionID(), AccountID: uuid.New(), Username: "Early"})
	if items := g.inbox.takeBatch(); len(items) != 0 {
		t.Fatalf("expected zero queued items before Start, got %d", len(items))
	}

	if err := g.Start(context.Background()); err == nil {
		t.Fatal("expected Start to fail with nonexistent data dir")
	}
	bus.Publish(netevents.SessionConnected{SessionID: netevents.NewSessionID(), AccountID: uuid.New(), Username: "AfterFail"})
	if items := g.inbox.takeBatch(); len(items) != 0 {
		t.Fatalf("expected failed Start to leave zero bus subscriptions, got %d items", len(items))
	}
}

func TestGameInboxOverflowRejectsClientAndPreservesDisconnect(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()
	rec := newBusRecorder(bus)

	g := New(Options{
		TickRateHz:          20,
		DataDir:             "../../../data",
		DefaultStage:        "town_square",
		InboxBufferSize:     3,
		MaxSessionInboxSize: 2,
		Logger:              logger.Nop(),
	}, bus)
	if err := g.Start(context.Background()); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	t.Cleanup(func() {
		_ = g.Stop(context.Background())
	})

	s1 := netevents.NewSessionID()
	acc1 := uuid.New()
	s2 := netevents.NewSessionID()
	acc2 := uuid.New()

	connectAndLoadStage(t, g, bus, rec, s1, acc1, "Aldric")
	connectAndLoadStage(t, g, bus, rec, s2, acc2, "Lyra")

	// Session 1 floods beyond its per-session cap (2): 3rd request rejected with RejectionRateLimited.
	bus.Publish(gameevents.MoveRequested{SessionID: s1, CorrelationID: "s1-1", X: 21, Z: 20})
	bus.Publish(gameevents.MoveRequested{SessionID: s1, CorrelationID: "s1-2", X: 22, Z: 20})
	bus.Publish(gameevents.MoveRequested{SessionID: s1, CorrelationID: "s1-3", X: 23, Z: 20})

	s1Rejects := drainMap(&rec.mu, rec.rejections, s1)
	if len(s1Rejects) != 1 || s1Rejects[0].Code != gameevents.RejectionRateLimited || s1Rejects[0].CorrelationID != "s1-3" {
		t.Fatalf("expected RejectionRateLimited for s1-3, got %+v", s1Rejects)
	}

	// Session 2 can still consume the 3rd global slot; 4th request (StageLoadedRequested) hits global cap -> RejectionServerBusy.
	bus.Publish(gameevents.MoveRequested{SessionID: s2, CorrelationID: "s2-1", X: 21, Z: 20})
	bus.Publish(gameevents.StageLoadedRequested{SessionID: s2, CorrelationID: "s2-load-busy", StageID: uuid.UUID(g.defaultStageID)})

	s2Rejects := drainMap(&rec.mu, rec.rejections, s2)
	if len(s2Rejects) != 1 || s2Rejects[0].Code != gameevents.RejectionServerBusy || s2Rejects[0].CorrelationID != "s2-load-busy" {
		t.Fatalf("expected RejectionServerBusy for s2-load-busy, got %+v", s2Rejects)
	}

	// Even with global gameplay buffer full, SessionDisconnected for s1 is never dropped.
	bus.Publish(netevents.SessionDisconnected{SessionID: s1, AccountID: acc1})
	g.step(0.05)

	if _, ok := g.sessions.getBySession(s1); ok {
		t.Fatal("expected s1 to be disconnected even when gameplay inbox was saturated")
	}
	if _, ok := g.sessions.getBySession(s2); !ok {
		t.Fatal("expected s2 to remain connected")
	}
	if mv := drainMap(&rec.mu, rec.moves, s2); len(mv) != 1 || mv[0].CorrelationID != "s2-1" || !mv[0].Success {
		t.Fatalf("expected s2-1 move to complete, got %+v", mv)
	}
}

func TestGameShutdownDrainsDisconnectsSkipsGameplayAndRacesCleanly(t *testing.T) {
	t.Run("drains disconnect only", func(t *testing.T) {
		g, bus, rec := newStartedTestGame(t)
		s1 := netevents.NewSessionID()
		acc1 := uuid.New()
		connectAndLoadStage(t, g, bus, rec, s1, acc1, "Aldric")

		s2 := netevents.NewSessionID()
		acc2 := uuid.New()
		bus.Publish(gameevents.MoveRequested{SessionID: s1, CorrelationID: "mv-before-stop", X: 25, Z: 20})
		bus.Publish(netevents.SessionConnected{SessionID: s2, AccountID: acc2, Username: "Unprocessed"})
		bus.Publish(netevents.SessionDisconnected{SessionID: s1, AccountID: acc1})

		if err := g.Stop(context.Background()); err != nil {
			t.Fatalf("Stop failed: %v", err)
		}

		if mv := drainMap(&rec.mu, rec.moves, s1); len(mv) != 0 {
			t.Fatalf("expected queued gameplay request skipped on Stop, got %+v", mv)
		}
		if _, ok := g.sessions.getBySession(s2); ok {
			t.Fatal("expected queued SessionConnected skipped on Stop")
		}
		if _, ok := g.sessions.getBySession(s1); ok {
			t.Fatal("expected queued SessionDisconnected drained on Stop")
		}
		if town := g.stages[g.defaultStageID]; town.PlayerCount() != 0 {
			t.Fatalf("expected stage cleaned up by disconnect drain, got %d players", town.PlayerCount())
		}
	})

	t.Run("concurrent publishers Run and Stop", func(t *testing.T) {
		for range 5 {
			bus := events.NewBus()
			g := New(Options{
				TickRateHz:          100,
				DataDir:             "../../../data",
				DefaultStage:        "town_square",
				InboxBufferSize:     16,
				MaxSessionInboxSize: 4,
				Logger:              logger.Nop(),
			}, bus)
			if err := g.Start(context.Background()); err != nil {
				t.Fatalf("Start failed: %v", err)
			}

			runCtx, cancelRun := context.WithCancel(context.Background())
			runErrCh := make(chan error, 1)
			go func() {
				runErrCh <- g.Run(runCtx)
			}()
			<-g.runningCh

			var once sync.Once
			seenEvent := make(chan struct{})
			events.On(bus, func(_ gameevents.MoveRequested) {
				once.Do(func() { close(seenEvent) })
			})

			stopPub := make(chan struct{})
			var pubWG sync.WaitGroup
			for range 4 {
				pubWG.Add(1)
				go func() {
					defer pubWG.Done()
					sid := netevents.NewSessionID()
					acc := uuid.New()
					for {
						select {
						case <-stopPub:
							return
						default:
							bus.Publish(netevents.SessionConnected{SessionID: sid, AccountID: acc, Username: "Stress"})
							bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "c", X: 21, Z: 20})
							bus.Publish(netevents.SessionDisconnected{SessionID: sid, AccountID: acc})
						}
					}
				}()
			}

			<-seenEvent

			stopCtx, cancelStop := context.WithTimeout(context.Background(), 2*time.Second)
			if err := g.Stop(stopCtx); err != nil {
				cancelStop()
				cancelRun()
				t.Fatalf("Stop failed: %v", err)
			}
			cancelStop()

			close(stopPub)
			pubWG.Wait()
			cancelRun()

			if err := <-runErrCh; err != nil {
				t.Fatalf("Run failed: %v", err)
			}
			bus.Close()
		}
	})
}

func TestGameLifecycleOverflowAndClosedRejection(t *testing.T) {
	t.Run("connect overflow emits RejectionServerBusy and disconnect overflow fails closed", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()
		rec := newBusRecorder(bus)

		g := New(Options{
			TickRateHz:          1, // keep ticker from racing initial overflow setup
			DataDir:             "../../../data",
			DefaultStage:        "town_square",
			InboxBufferSize:     4,
			MaxSessionInboxSize: 2,
			LifecycleInboxSize:  2, // maxConnects = 1
			Logger:              logger.Nop(),
		}, bus)
		if err := g.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}

		connectRan := false
		sConn1 := netevents.NewSessionID()
		sConn2 := netevents.NewSessionID()
		if res := g.enqueueLifecycle(inboxKindConnect, "session.connected", sConn1, func() { connectRan = true }); res != enqueueOK {
			t.Fatalf("expected 1st connect enqueueOK, got %v", res)
		}
		if res := g.enqueueLifecycle(inboxKindConnect, "session.connected", sConn2, func() {}); res != enqueueFullLifecycle {
			t.Fatalf("expected 2nd connect enqueueFullLifecycle, got %v", res)
		}
		rejects := drainMap(&rec.mu, rec.rejections, sConn2)
		if len(rejects) != 1 || rejects[0].Code != gameevents.RejectionServerBusy {
			t.Fatalf("expected RejectionServerBusy on connect overflow, got %+v", rejects)
		}

		runCtx, cancelRun := context.WithCancel(context.Background())
		defer cancelRun()
		runDone := make(chan error, 1)
		go func() {
			runDone <- g.Run(runCtx)
		}()
		<-g.runningCh

		// Occupy remaining lifecycle capacity (1 connect + 1 disconnect = 2), then overflow with distinct disconnect -> faulted state (not self-closing inbox).
		firstDiscDone := make(chan struct{})
		if res := g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", netevents.NewSessionID(), func() { close(firstDiscDone) }); res != enqueueOK {
			t.Fatalf("expected 1st distinct disconnect enqueueOK, got %v", res)
		}
		if res := g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", netevents.NewSessionID(), func() {}); res != enqueueFullLifecycle {
			t.Fatalf("expected 2nd distinct disconnect enqueueFullLifecycle, got %v", res)
		}

		select {
		case <-g.Fatal():
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for g.Fatal() on disconnect overflow")
		}
		if !g.IsFaulted() || !errors.Is(g.FatalErr(), ErrLifecycleOverflow) {
			t.Fatalf("expected faulted state with ErrLifecycleOverflow, isFaulted=%v err=%v", g.IsFaulted(), g.FatalErr())
		}

		// Game.Run must NOT finalize/exit before coordinator stops it, and must still drain disconnects.
		select {
		case <-firstDiscDone:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for faulted Run loop to drain queued disconnect")
		}
		select {
		case err := <-runDone:
			t.Fatalf("Game.Run exited prematurely without coordinator Stop: %v", err)
		default:
		}
		if connectRan {
			t.Fatal("expected pending connect to be skipped while faulted")
		}

		// While faulted: gameplay & new connects get enqueueFaulted + RejectionServerBusy, disconnects still accepted & drained.
		lateSID := netevents.NewSessionID()
		if res := g.enqueueGameplay("player.move", lateSID, "corr-faulted", func() {}); res != enqueueFaulted {
			t.Fatalf("expected gameplay enqueueFaulted while faulted, got %v", res)
		}
		if res := g.enqueueLifecycle(inboxKindConnect, "session.connected", lateSID, func() {}); res != enqueueFaulted {
			t.Fatalf("expected connect enqueueFaulted while faulted, got %v", res)
		}
		if rejects := drainMap(&rec.mu, rec.rejections, lateSID); len(rejects) != 2 || rejects[0].Code != gameevents.RejectionServerBusy || rejects[1].Code != gameevents.RejectionServerBusy {
			t.Fatalf("expected 2 RejectionServerBusy rejections while faulted, got %+v", rejects)
		}

		lateDiscDone := make(chan struct{})
		if res := g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", netevents.NewSessionID(), func() { close(lateDiscDone) }); res != enqueueOK {
			t.Fatalf("expected late disconnect accepted while faulted, got %v", res)
		}
		select {
		case <-lateDiscDone:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for late disconnect to drain while faulted")
		}

		// Coordinator triggers Stop -> Run exits returning ErrLifecycleOverflow.
		if err := g.Stop(context.Background()); err != nil {
			t.Fatalf("Stop failed: %v", err)
		}
		select {
		case err := <-runDone:
			if !errors.Is(err, ErrLifecycleOverflow) {
				t.Fatalf("expected Game.Run to return ErrLifecycleOverflow, got %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for Game.Run exit after Stop")
		}
	})

	t.Run("post-closure enqueue returns enqueueClosed without publishing", func(t *testing.T) {
		g, _, rec := newStartedTestGame(t)
		if err := g.Stop(context.Background()); err != nil {
			t.Fatalf("Stop failed: %v", err)
		}

		sid := netevents.NewSessionID()
		if res := g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", sid, func() {}); res != enqueueClosed {
			t.Fatalf("expected enqueueClosed for lifecycle after Stop, got %v", res)
		}
		if res := g.enqueueGameplay("player.move", sid, "corr-1", func() {}); res != enqueueClosed {
			t.Fatalf("expected enqueueClosed for gameplay after Stop, got %v", res)
		}
		if rejects := drainMap(&rec.mu, rec.rejections, sid); len(rejects) != 0 {
			t.Fatalf("expected zero rejection events emitted after Stop, got %+v", rejects)
		}
		if stats := g.inbox.snapshotStats(); stats.rejectedClosed != 2 {
			t.Fatalf("expected rejectedClosed=2, got %+v", stats)
		}
	})
}

func TestGameDuplicateDisconnectIsSafe(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	s1 := netevents.NewSessionID()
	acc1 := uuid.New()
	connectAndLoadStage(t, g, bus, rec, s1, acc1, "Aldric")

	bus.Publish(netevents.SessionDisconnected{SessionID: s1, AccountID: acc1})
	bus.Publish(netevents.SessionDisconnected{SessionID: s1, AccountID: acc1})
	g.step(0.05)

	// Publish one more disconnect in a subsequent tick after session is already removed.
	bus.Publish(netevents.SessionDisconnected{SessionID: s1, AccountID: acc1})
	g.step(0.05)

	if _, ok := g.sessions.getBySession(s1); ok {
		t.Fatal("expected s1 removed")
	}
	if town := g.stages[g.defaultStageID]; town.PlayerCount() != 0 {
		t.Fatalf("expected empty stage, got %d", town.PlayerCount())
	}
}

func TestGameEmergencyStopAndRepeatedStopIdempotency(t *testing.T) {
	t.Run("EmergencyStop discards disconnects without draining", func(t *testing.T) {
		g, bus, rec := newStartedTestGame(t)
		s1 := netevents.NewSessionID()
		acc1 := uuid.New()
		connectAndLoadStage(t, g, bus, rec, s1, acc1, "Aldric")

		bus.Publish(netevents.SessionDisconnected{SessionID: s1, AccountID: acc1})

		if err := g.EmergencyStop(context.Background()); err != nil {
			t.Fatalf("EmergencyStop failed: %v", err)
		}
		if g.discardedDisconnects != 1 || g.drainedDisconnects != 0 {
			t.Fatalf("expected discardedDisconnects=1 drainedDisconnects=0, got discarded=%d drained=%d", g.discardedDisconnects, g.drainedDisconnects)
		}
		// Because disconnect drain was skipped under emergency stop, s1 was NOT removed via drain.
		if _, ok := g.sessions.getBySession(s1); !ok {
			t.Fatal("expected EmergencyStop to skip normal disconnect drain")
		}
	})

	t.Run("concurrent repeated Stop and EmergencyStop never panic or double-finalize", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()
		g := New(Options{
			TickRateHz:   20,
			DataDir:      "../../../data",
			DefaultStage: "town_square",
			Logger:       logger.Nop(),
		}, bus)
		if err := g.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}

		runCtx, cancelRun := context.WithCancel(context.Background())
		defer cancelRun()
		runDone := make(chan error, 1)
		go func() {
			runDone <- g.Run(runCtx)
		}()
		<-g.runningCh

		const callers = 8
		startGate := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(callers)
		for i := range callers {
			go func(idx int) {
				defer wg.Done()
				<-startGate
				if idx%2 == 0 {
					if err := g.Stop(context.Background()); err != nil {
						t.Errorf("concurrent Stop failed: %v", err)
					}
				} else {
					if err := g.EmergencyStop(context.Background()); err != nil {
						t.Errorf("concurrent EmergencyStop failed: %v", err)
					}
				}
			}(i)
		}
		close(startGate)
		wg.Wait()

		if err := <-runDone; err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		// Calling Stop again after already stopped must remain idempotent even with a cancelled context.
		cancelledCtx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := g.Stop(cancelledCtx); err != nil {
			t.Fatalf("repeated Stop after completion failed: %v", err)
		}
	})
}

func TestGameStopTimeoutReturnsDeadlineExceeded(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	g := New(Options{
		TickRateHz:   1,
		DataDir:      "../../../data",
		DefaultStage: "town_square",
		Logger:       logger.Nop(),
	}, bus)
	if err := g.Start(context.Background()); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	runDone := make(chan error, 1)
	go func() {
		runDone <- g.Run(context.Background())
	}()
	<-g.runningCh

	// Enqueue a disconnect callback that blocks until released, forcing Stop(shortCtx) to time out.
	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)

	g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", netevents.NewSessionID(), func() {
		close(entered)
		<-release
	})

	shortCtx, cancelShort := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancelShort()

	stopErr := g.Stop(shortCtx)
	if !errors.Is(stopErr, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded when Stop times out on drain, got %v", stopErr)
	}

	<-entered
	unblock()

	if err := g.Stop(context.Background()); err != nil {
		t.Fatalf("second Stop after release failed: %v", err)
	}
	if err := <-runDone; err != nil {
		t.Fatalf("Run failed: %v", err)
	}
}

func TestGameStoppingAdmissionDuringMidTickDrain(t *testing.T) {
	t.Run("graceful Stop rejects gameplay and connects during mid-tick drain and skips snapshots", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()
		rec := newBusRecorder(bus)

		g := New(Options{
			TickRateHz:   200,
			DataDir:      "../../../data",
			DefaultStage: "town_square",
			Logger:       logger.Nop(),
		}, bus)
		if err := g.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}

		// Connect a player on synchronous step so broadcasts would fire if step continued after stopCh.
		sLoaded := netevents.NewSessionID()
		accLoaded := uuid.New()
		connectAndLoadStage(t, g, bus, rec, sLoaded, accLoaded, "Aldric")
		_ = rec.drainSnapshots(sLoaded)

		runDone := make(chan error, 1)
		go func() {
			runDone <- g.Run(context.Background())
		}()
		<-g.runningCh

		entered := make(chan struct{})
		release := make(chan struct{})
		var relOnce sync.Once
		unblock := func() { relOnce.Do(func() { close(release) }) }
		t.Cleanup(unblock)

		// Queue gameplay barrier and wait until Game.Run is deterministically inside drainTickBatch.
		if res := g.enqueueGameplay("barrier", sLoaded, "c1", func() {
			close(entered)
			<-release
		}); res != enqueueOK {
			t.Fatalf("expected barrier enqueueOK, got %v", res)
		}
		<-entered

		// Enqueue connect + disconnect immediately before Stop while batch 1 is blocked.
		beforeDiscRan := make(chan struct{})
		beforeConnRan := false
		if res := g.enqueueLifecycle(inboxKindConnect, "session.connected", netevents.NewSessionID(), func() {
			beforeConnRan = true
		}); res != enqueueOK {
			t.Fatalf("expected pre-stop connect enqueueOK, got %v", res)
		}
		if res := g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", netevents.NewSessionID(), func() {
			close(beforeDiscRan)
		}); res != enqueueOK {
			t.Fatalf("expected pre-stop disconnect enqueueOK, got %v", res)
		}

		stopDone := make(chan error, 1)
		go func() {
			stopDone <- g.Stop(context.Background())
		}()

		select {
		case <-g.stopCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for stopCh to close")
		}

		// While stopping mid-tick: new gameplay and connects return enqueueStopping without publishing ActionRejected.
		lateSID := netevents.NewSessionID()
		if res := g.enqueueGameplay("player.move", lateSID, "c-stop", func() {}); res != enqueueStopping {
			t.Fatalf("expected enqueueStopping for gameplay during Stop, got %v", res)
		}
		if res := g.enqueueLifecycle(inboxKindConnect, "session.connected", lateSID, func() {}); res != enqueueStopping {
			t.Fatalf("expected enqueueStopping for connect during Stop, got %v", res)
		}
		if rejects := drainMap(&rec.mu, rec.rejections, lateSID); len(rejects) != 0 {
			t.Fatalf("expected no ActionRejected emitted during stopping, got %+v", rejects)
		}

		// Releases barrier -> step skips tick/snapshots -> finalizeShutdown drains pre-stop disconnect.
		unblock()

		select {
		case err := <-stopDone:
			if err != nil {
				t.Fatalf("Stop failed: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for Stop")
		}
		if err := <-runDone; err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		select {
		case <-beforeDiscRan:
		default:
			t.Fatal("expected disconnect admitted immediately before Stop to drain")
		}
		if beforeConnRan {
			t.Fatal("expected pre-stop connect still queued in batch? wait: batch already held it or skipped")
		}
		if snaps := rec.drainSnapshots(sLoaded); len(snaps) != 0 {
			t.Fatalf("expected step to skip broadcastSnapshots after stopCh closed mid-batch, got %d", len(snaps))
		}
	})

	t.Run("emergency Stop rejects even disconnects during mid-tick drain", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()

		g := New(Options{
			TickRateHz:   200,
			DataDir:      "../../../data",
			DefaultStage: "town_square",
			Logger:       logger.Nop(),
		}, bus)
		if err := g.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}

		runDone := make(chan error, 1)
		go func() {
			runDone <- g.Run(context.Background())
		}()
		<-g.runningCh

		entered := make(chan struct{})
		release := make(chan struct{})
		var relOnce sync.Once
		unblock := func() { relOnce.Do(func() { close(release) }) }
		t.Cleanup(unblock)

		g.enqueueGameplay("barrier", netevents.NewSessionID(), "c1", func() {
			close(entered)
			<-release
		})
		<-entered

		stopDone := make(chan error, 1)
		go func() {
			stopDone <- g.EmergencyStop(context.Background())
		}()
		<-g.stopCh

		if res := g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", netevents.NewSessionID(), func() {}); res != enqueueStopping {
			t.Fatalf("expected enqueueStopping for disconnect during EmergencyStop, got %v", res)
		}

		unblock()
		if err := <-stopDone; err != nil {
			t.Fatalf("EmergencyStop failed: %v", err)
		}
		if err := <-runDone; err != nil {
			t.Fatalf("Run failed: %v", err)
		}
	})
}

func TestGameStopBeforeRunRaceAndFaultedBeforeRun(t *testing.T) {
	t.Run("Stop before Run returns nil from both Stop and delayed Run", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()

		g := New(Options{
			TickRateHz:   20,
			DataDir:      "../../../data",
			DefaultStage: "town_square",
			Logger:       logger.Nop(),
		}, bus)
		if err := g.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}

		if err := g.Stop(context.Background()); err != nil {
			t.Fatalf("Stop before Run failed: %v", err)
		}
		if err := g.Run(context.Background()); err != nil {
			t.Fatalf("delayed first Run after Stop expected nil, got %v", err)
		}
		if err := g.Run(context.Background()); err == nil {
			t.Fatal("expected second Run after stopped to return error")
		}
	})

	t.Run("Faulted before Run drains disconnect on Stop and preserves FatalErr on delayed Run", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()

		g := New(Options{
			TickRateHz:         20,
			DataDir:            "../../../data",
			DefaultStage:       "town_square",
			LifecycleInboxSize: 2,
			Logger:             logger.Nop(),
		}, bus)
		if err := g.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}

		discDrained := false
		g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", netevents.NewSessionID(), func() {
			discDrained = true
		})
		g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", netevents.NewSessionID(), func() {})
		g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", netevents.NewSessionID(), func() {})

		if !g.IsFaulted() || !errors.Is(g.FatalErr(), ErrLifecycleOverflow) {
			t.Fatalf("expected faulted ErrLifecycleOverflow before Run, faulted=%v err=%v", g.IsFaulted(), g.FatalErr())
		}

		if err := g.Stop(context.Background()); err != nil {
			t.Fatalf("Stop failed: %v", err)
		}
		if !discDrained {
			t.Fatal("expected queued disconnect to drain on Stop")
		}
		if err := g.Run(context.Background()); !errors.Is(err, ErrLifecycleOverflow) {
			t.Fatalf("expected delayed Run to return ErrLifecycleOverflow, got %v", err)
		}
	})
}

func TestGameActiveBatchShutdownSemantics(t *testing.T) {
	t.Run("graceful Stop mid-batch completes in-flight item skips remaining gameplay and connects and drains disconnects", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()
		rec := newBusRecorder(bus)

		g := New(Options{
			TickRateHz:   200,
			DataDir:      "../../../data",
			DefaultStage: "town_square",
			Logger:       logger.Nop(),
		}, bus)
		if err := g.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}

		sLoaded := netevents.NewSessionID()
		connectAndLoadStage(t, g, bus, rec, sLoaded, uuid.New(), "Aldric")
		_ = rec.drainSnapshots(sLoaded)

		entered := make(chan struct{})
		release := make(chan struct{})
		var relOnce sync.Once
		unblock := func() { relOnce.Do(func() { close(release) }) }
		t.Cleanup(unblock)

		var (
			barrierFinished  bool
			activeGameplay   bool
			activeConnect    bool
			activeDisconnect bool
			lateDisconnect   bool
		)

		g.enqueueGameplay("barrier", sLoaded, "c0", func() {
			close(entered)
			<-release
			barrierFinished = true
		})
		g.enqueueGameplay("active-gp", sLoaded, "c1", func() { activeGameplay = true })
		g.enqueueLifecycle(inboxKindConnect, "session.connected", netevents.NewSessionID(), func() { activeConnect = true })
		g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", netevents.NewSessionID(), func() { activeDisconnect = true })

		runDone := make(chan error, 1)
		go func() {
			runDone <- g.Run(context.Background())
		}()
		<-entered

		stopDone := make(chan error, 1)
		go func() {
			stopDone <- g.Stop(context.Background())
		}()
		<-g.stopCh

		if res := g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", netevents.NewSessionID(), func() {
			lateDisconnect = true
		}); res != enqueueOK {
			unblock()
			t.Fatalf("expected late disconnect accepted during graceful stop, got %v", res)
		}

		unblock()

		if err := <-stopDone; err != nil {
			t.Fatalf("Stop failed: %v", err)
		}
		if err := <-runDone; err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		if !barrierFinished {
			t.Fatal("expected in-flight item to finish to completion")
		}
		if activeGameplay {
			t.Fatal("expected remaining active-batch gameplay to be skipped after Stop")
		}
		if activeConnect {
			t.Fatal("expected remaining active-batch connect to be skipped after Stop")
		}
		if !activeDisconnect || !lateDisconnect {
			t.Fatalf("expected both active-batch and waiting disconnects to drain, active=%v late=%v", activeDisconnect, lateDisconnect)
		}
		g.mu.Lock()
		drained, discarded := g.drainedDisconnects, g.discardedDisconnects
		g.mu.Unlock()
		if drained != 2 || discarded != 0 {
			t.Fatalf("expected drainedDisconnects=2 discardedDisconnects=0, got drained=%d discarded=%d", drained, discarded)
		}
		if snaps := rec.drainSnapshots(sLoaded); len(snaps) != 0 {
			t.Fatalf("expected zero snapshots after mid-batch Stop, got %d", len(snaps))
		}
	})

	t.Run("EmergencyStop mid-batch stops immediately after in-flight item and discards remaining batch and inbox disconnects", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()

		g := New(Options{
			TickRateHz:   200,
			DataDir:      "../../../data",
			DefaultStage: "town_square",
			Logger:       logger.Nop(),
		}, bus)
		if err := g.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}

		entered := make(chan struct{})
		release := make(chan struct{})
		var relOnce sync.Once
		unblock := func() { relOnce.Do(func() { close(release) }) }
		t.Cleanup(unblock)

		var (
			barrierFinished   bool
			activeGameplay    bool
			activeConnect     bool
			activeDisconnect  bool
			waitingDisconnect bool
		)

		sid := netevents.NewSessionID()
		g.enqueueGameplay("barrier", sid, "c0", func() {
			close(entered)
			<-release
			barrierFinished = true
		})
		g.enqueueGameplay("active-gp", sid, "c1", func() { activeGameplay = true })
		g.enqueueLifecycle(inboxKindConnect, "session.connected", netevents.NewSessionID(), func() { activeConnect = true })
		g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", netevents.NewSessionID(), func() { activeDisconnect = true })

		runDone := make(chan error, 1)
		go func() {
			runDone <- g.Run(context.Background())
		}()
		<-entered

		// Queue another disconnect in the waiting inbox before EmergencyStop begins.
		if res := g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", netevents.NewSessionID(), func() {
			waitingDisconnect = true
		}); res != enqueueOK {
			unblock()
			t.Fatalf("expected waiting disconnect OK, got %v", res)
		}

		stopDone := make(chan error, 1)
		go func() {
			stopDone <- g.EmergencyStop(context.Background())
		}()
		<-g.stopCh

		if res := g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", netevents.NewSessionID(), func() {}); res != enqueueStopping {
			unblock()
			t.Fatalf("expected late disconnect rejected with enqueueStopping in EmergencyStop, got %v", res)
		}

		unblock()

		if err := <-stopDone; err != nil {
			t.Fatalf("EmergencyStop failed: %v", err)
		}
		if err := <-runDone; err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		if !barrierFinished {
			t.Fatal("expected in-flight item to finish to completion")
		}
		if activeGameplay || activeConnect || activeDisconnect || waitingDisconnect {
			t.Fatalf("expected all remaining active and waiting items discarded under EmergencyStop, got gp=%v conn=%v actDisc=%v waitDisc=%v",
				activeGameplay, activeConnect, activeDisconnect, waitingDisconnect)
		}
		g.mu.Lock()
		drained, discarded := g.drainedDisconnects, g.discardedDisconnects
		g.mu.Unlock()
		if drained != 0 || discarded != 2 {
			t.Fatalf("expected drainedDisconnects=0 discardedDisconnects=2, got drained=%d discarded=%d", drained, discarded)
		}
	})

	t.Run("failFatal mid-batch skips remaining gameplay and connects but drains active-batch disconnects", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()
		rec := newBusRecorder(bus)

		g := New(Options{
			TickRateHz:   200,
			DataDir:      "../../../data",
			DefaultStage: "town_square",
			Logger:       logger.Nop(),
		}, bus)
		if err := g.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}

		sLoaded := netevents.NewSessionID()
		connectAndLoadStage(t, g, bus, rec, sLoaded, uuid.New(), "Aldric")
		_ = rec.drainSnapshots(sLoaded)

		entered := make(chan struct{})
		release := make(chan struct{})
		var relOnce sync.Once
		unblock := func() { relOnce.Do(func() { close(release) }) }
		t.Cleanup(unblock)

		var (
			barrierFinished bool
			activeGameplay  bool
			activeConnect   bool
		)
		activeDiscDone := make(chan struct{})

		g.enqueueGameplay("barrier", sLoaded, "c0", func() {
			close(entered)
			<-release
			barrierFinished = true
		})
		g.enqueueGameplay("active-gp", sLoaded, "c1", func() { activeGameplay = true })
		g.enqueueLifecycle(inboxKindConnect, "session.connected", netevents.NewSessionID(), func() { activeConnect = true })
		g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", netevents.NewSessionID(), func() {
			close(activeDiscDone)
		})

		runDone := make(chan error, 1)
		go func() {
			runDone <- g.Run(context.Background())
		}()
		<-entered

		g.failFatal(ErrLifecycleOverflow)
		unblock()

		select {
		case <-activeDiscDone:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for active-batch disconnect to drain while faulted")
		}

		if err := g.Stop(context.Background()); err != nil {
			t.Fatalf("Stop failed: %v", err)
		}
		if err := <-runDone; !errors.Is(err, ErrLifecycleOverflow) {
			t.Fatalf("expected ErrLifecycleOverflow from Run, got %v", err)
		}

		if !barrierFinished {
			t.Fatal("expected in-flight item to complete")
		}
		if activeGameplay || activeConnect {
			t.Fatalf("expected remaining active gameplay and connect skipped while faulted, got gp=%v conn=%v", activeGameplay, activeConnect)
		}
		g.mu.Lock()
		drained, discarded := g.drainedDisconnects, g.discardedDisconnects
		g.mu.Unlock()
		if drained != 1 || discarded != 0 {
			t.Fatalf("expected drainedDisconnects=1 discardedDisconnects=0, got drained=%d discarded=%d", drained, discarded)
		}
		if snaps := rec.drainSnapshots(sLoaded); len(snaps) != 0 {
			t.Fatalf("expected zero snapshots after mid-batch fault, got %d", len(snaps))
		}
	})
}
