package game

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/storage"
	"github.com/google/uuid"
)

type gameTestRecorder struct {
	mu             sync.Mutex
	stageLoads     []gameevents.StageLoadAssigned
	snapshots      []gameevents.StageSnapshotUpdated
	joined         []gameevents.PlayerJoinedStage
	left           []gameevents.PlayerLeftStage
	died           []gameevents.EntityDied
	respawned      []gameevents.PlayerRespawned
	moveRes        []gameevents.MoveResolved
	interactRes    []gameevents.InteractionResolved
	rejected       []gameevents.ActionRejected
	sessionRejects []gameevents.SessionRejected
	resources      []gameevents.PlayerResourcesUpdated
	inventories    []gameevents.PlayerInventoryUpdated
	containers     []gameevents.ContainerResolved
	merchants      []gameevents.MerchantResolved
	consumableUses []gameevents.InventoryUseResolved
	drops          []gameevents.InventoryDropResolved
}

func newRecorder(bus *events.Bus) (*gameTestRecorder, func()) {
	r := &gameTestRecorder{}
	unsubs := []func(){
		events.On(bus, func(e gameevents.StageLoadAssigned) {
			r.mu.Lock()
			r.stageLoads = append(r.stageLoads, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.StageSnapshotUpdated) {
			r.mu.Lock()
			r.snapshots = append(r.snapshots, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.PlayerJoinedStage) {
			r.mu.Lock()
			r.joined = append(r.joined, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.PlayerLeftStage) {
			r.mu.Lock()
			r.left = append(r.left, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.EntityDied) {
			r.mu.Lock()
			r.died = append(r.died, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.PlayerRespawned) {
			r.mu.Lock()
			r.respawned = append(r.respawned, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.MoveResolved) {
			r.mu.Lock()
			r.moveRes = append(r.moveRes, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.InteractionResolved) {
			r.mu.Lock()
			r.interactRes = append(r.interactRes, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.ActionRejected) {
			r.mu.Lock()
			r.rejected = append(r.rejected, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.SessionRejected) {
			r.mu.Lock()
			r.sessionRejects = append(r.sessionRejects, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.PlayerResourcesUpdated) {
			r.mu.Lock()
			r.resources = append(r.resources, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.PlayerInventoryUpdated) {
			r.mu.Lock()
			r.inventories = append(r.inventories, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.ContainerResolved) {
			r.mu.Lock()
			r.containers = append(r.containers, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.MerchantResolved) {
			r.mu.Lock()
			r.merchants = append(r.merchants, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.InventoryUseResolved) {
			r.mu.Lock()
			r.consumableUses = append(r.consumableUses, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.InventoryDropResolved) {
			r.mu.Lock()
			r.drops = append(r.drops, e)
			r.mu.Unlock()
		}),
	}
	return r, func() {
		for _, u := range unsubs {
			u()
		}
	}
}

func newStartedTestGame(t *testing.T) (*Game, *events.Bus, *gameTestRecorder) {
	t.Helper()
	bus := events.NewBus()
	rec, unsub := newRecorder(bus)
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
		unsub()
		bus.Close()
	})
	return g, bus, rec
}

func makeTestCharacter(t *testing.T, name string, vigor int32) character.Character {
	t.Helper()
	resolve := int32(30 - vigor)
	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		name,
		character.CharacterAttributes{Vigor: vigor, Might: 15, Quickness: 15, Acuity: 15, Resolve: resolve},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}
	return ch
}

func connectAndEnterStage(t *testing.T, g *Game, bus *events.Bus, rec *gameTestRecorder, ch character.Character) netevents.SessionID {
	t.Helper()
	sid := netevents.NewSessionID()
	beforeLoads := len(rec.stageLoads)
	bus.Publish(netevents.SessionConnected{
		SessionID: sid,
		AccountID: uuid.UUID(ch.OwnerID),
		Character: ch,
	})
	g.step(0.05)

	if len(rec.stageLoads) <= beforeLoads {
		t.Fatalf("expected StageLoadAssigned for session %s", sid)
	}
	loadEvt := rec.stageLoads[len(rec.stageLoads)-1]
	bus.Publish(gameevents.StageLoadedRequested{
		SessionID:     sid,
		CorrelationID: "loaded-" + ch.Name,
		StageID:       loadEvt.StageID,
	})
	g.step(0.05)
	return sid
}

func findSnapshotEntity(snap gameevents.StageSnapshotUpdated, entityID uuid.UUID) (gameevents.EntityView, bool) {
	for _, e := range snap.Entities {
		if e.ID == entityID {
			return e, true
		}
	}
	return gameevents.EntityView{}, false
}

func latestStageSnapshot(snaps []gameevents.StageSnapshotUpdated, stageID stage.StageID, initial bool) (gameevents.StageSnapshotUpdated, bool) {
	for i := len(snaps) - 1; i >= 0; i-- {
		if snaps[i].StageID == uuid.UUID(stageID) && snaps[i].Initial == initial {
			return snaps[i], true
		}
	}
	return gameevents.StageSnapshotUpdated{}, false
}

func countPlayerStageRegistrations(g *Game, charID character.CharacterID) int {
	count := 0
	for _, s := range g.stages {
		if _, ok := s.Players[charID]; ok {
			count++
		}
	}
	return count
}

func TestGameLifecycleJoinMoveInteractAndPortalTransition(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	town := g.findStageBySlug("town_square")
	inn := g.findStageBySlug("inn")
	if town == nil || inn == nil {
		t.Fatal("expected town_square and inn stages loaded")
	}

	ch1 := makeTestCharacter(t, "Aldric", 15)
	ch2 := makeTestCharacter(t, "Lyra", 10)

	sid1 := connectAndEnterStage(t, g, bus, rec, ch1)
	if len(rec.snapshots) == 0 {
		t.Fatal("expected initial snapshot")
	}
	initSnap := rec.snapshots[0]
	if !initSnap.Initial || initSnap.LocalEntityID == uuid.Nil || initSnap.LocalEntityID == uuid.UUID(ch1.ID) {
		t.Fatalf("unexpected initial snapshot: %+v", initSnap)
	}
	if ent, ok := findSnapshotEntity(initSnap, initSnap.LocalEntityID); !ok || ent.Health == nil || ent.Health.Current != 125 || ent.Health.Maximum != 125 {
		t.Fatalf("expected local player entity with 125/125 health, got %+v ok=%v", ent, ok)
	}

	// Second player joining emits PlayerJoinedStage to Aldric.
	_ = connectAndEnterStage(t, g, bus, rec, ch2)
	if len(rec.joined) != 1 || rec.joined[0].CharacterID != uuid.UUID(ch2.ID) || !slices.Contains(rec.joined[0].Recipients, sid1) {
		t.Fatalf("expected PlayerJoinedStage for Lyra sent to Aldric, got %+v", rec.joined)
	}

	// Move toward Town Guard (26, 0, 18) and Inn Door (28, 0, 16), then talk to Town Guard.
	bus.Publish(gameevents.MoveRequested{SessionID: sid1, CorrelationID: "mv-1", X: 25, Z: 17})
	for i := 0; i < 40; i++ {
		g.step(0.05)
	}
	if len(rec.moveRes) != 1 || !rec.moveRes[0].Success {
		t.Fatalf("expected successful MoveResolved, got %+v", rec.moveRes)
	}

	guardID := uuid.MustParse("11111111-0000-4000-8000-000000000004")
	bus.Publish(gameevents.NPCTalkRequested{SessionID: sid1, CorrelationID: "talk-1", TargetID: guardID})
	g.step(0.05)
	if len(rec.interactRes) != 1 || !rec.interactRes[0].Success || rec.interactRes[0].Action != gameevents.InteractionNPCTalk {
		t.Fatalf("expected successful NPCTalk InteractionResolved, got %+v", rec.interactRes)
	}

	// Partial damage is preserved across normal portal transition.
	sess1, _ := g.sessions.getBySession(sid1)
	g.events.Emit(stage.DamageEvent{StageID: town.ID, Target: sess1.player.EntityID, RawAmount: 30})
	g.step(0.05)

	innDoorID := uuid.MustParse("11111111-0000-4000-8000-000000000003")
	beforeLoads := len(rec.stageLoads)
	bus.Publish(gameevents.DoorOpenRequested{SessionID: sid1, CorrelationID: "door-1", TargetID: innDoorID})
	g.step(0.05)

	if len(rec.left) != 1 || rec.left[0].StageID != uuid.UUID(town.ID) {
		t.Fatalf("expected 1 PlayerLeftStage for town_square, got %+v", rec.left)
	}
	if len(rec.stageLoads) != beforeLoads+1 || rec.stageLoads[len(rec.stageLoads)-1].StageID != uuid.UUID(inn.ID) {
		t.Fatalf("expected StageLoadAssigned for inn, got %+v", rec.stageLoads)
	}
	if countPlayerStageRegistrations(g, ch1.ID) != 0 {
		t.Fatalf("expected 0 stage registrations while transitioning, got %d", countPlayerStageRegistrations(g, ch1.ID))
	}

	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid1, CorrelationID: "loaded-inn", StageID: uuid.UUID(inn.ID)})
	g.step(0.05)
	if countPlayerStageRegistrations(g, ch1.ID) != 1 {
		t.Fatalf("expected player registered in exactly 1 stage, got %d", countPlayerStageRegistrations(g, ch1.ID))
	}
	if _, inInn := inn.Players[ch1.ID]; !inInn {
		t.Fatal("expected Aldric registered in inn")
	}
	if sess1.player.Health.Current != 95 || sess1.player.Health.Maximum != 125 {
		t.Fatalf("expected living partial health 95/125 preserved across portal, got %+v", sess1.player.Health)
	}

	// Unlocked cellar door inside inn transitions player to inn_cellar.
	cellar := g.findStageBySlug("inn_cellar")
	if cellar == nil {
		t.Fatal("expected inn_cellar stage loaded")
	}
	cellarDoorID := uuid.MustParse("22222222-0000-4000-8000-000000000006")
	bus.Publish(gameevents.MoveRequested{SessionID: sid1, CorrelationID: "mv-cellar", X: 17, Z: 8})
	for i := 0; i < 60; i++ {
		g.step(0.05)
	}
	beforeCellarLoads := len(rec.stageLoads)
	bus.Publish(gameevents.DoorOpenRequested{SessionID: sid1, CorrelationID: "door-cellar", TargetID: cellarDoorID})
	g.step(0.05)
	lastInteract := rec.interactRes[len(rec.interactRes)-1]
	if lastInteract.CorrelationID != "door-cellar" || !lastInteract.Success {
		t.Fatalf("expected unlocked cellar door success, got %+v", lastInteract)
	}
	if len(rec.stageLoads) != beforeCellarLoads+1 || rec.stageLoads[len(rec.stageLoads)-1].StageID != uuid.UUID(cellar.ID) {
		t.Fatalf("expected StageLoadAssigned for inn_cellar, got %+v", rec.stageLoads)
	}
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid1, CorrelationID: "loaded-cellar", StageID: uuid.UUID(cellar.ID)})
	g.step(0.05)
	if _, inCellar := cellar.Players[ch1.ID]; !inCellar {
		t.Fatal("expected Aldric registered in inn_cellar")
	}
	if _, inInn := inn.Players[ch1.ID]; inInn {
		t.Fatal("expected Aldric removed from inn after entering cellar")
	}
}

func TestGameSameStageRespawnAndHealthResetRegression(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	town := g.findStageBySlug("town_square")
	// Configure same-stage respawn.
	g.damageSys.RespawnStageID = town.ID

	ch := makeTestCharacter(t, "Aldric", 15) // 125 max HP
	sid := connectAndEnterStage(t, g, bus, rec, ch)
	sess, _ := g.sessions.getBySession(sid)
	origEntityID := sess.player.EntityID

	// Move player away from default spawn, then apply partial + lethal damage.
	bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "mv", X: 30, Z: 30})
	g.step(0.05)
	g.events.Emit(stage.DamageEvent{StageID: town.ID, Target: origEntityID, RawAmount: 40})
	g.step(0.05)
	if sess.player.Health.Current != 85 {
		t.Fatalf("expected intermediate health 85, got %d", sess.player.Health.Current)
	}

	killerID := uuid.New()
	g.events.Emit(stage.DamageEvent{StageID: town.ID, Target: origEntityID, Source: killerID, RawAmount: 200})
	g.step(0.05)

	if len(rec.died) != 1 || rec.died[0].EntityID != uuid.UUID(origEntityID) || rec.died[0].KillerID != killerID {
		t.Fatalf("expected EntityDied event, got %+v", rec.died)
	}

	// Dead player cannot move or interact.
	bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "mv-dead", X: 5, Z: 5})
	g.step(0.05)
	if len(rec.rejected) == 0 || rec.rejected[len(rec.rejected)-1].Code != gameevents.RejectionCannotMove {
		t.Fatalf("expected RejectionCannotMove while dead, got %+v", rec.rejected)
	}

	// Fast-forward DeathComponent.RespawnAt so next tick triggers respawn.
	death, ok := stage.Get[stage.DeathComponent](town.ECS, origEntityID)
	if !ok {
		t.Fatal("expected DeathComponent on dead player")
	}
	death.RespawnAt = time.Now().Add(-time.Second)
	stage.Set(town.ECS, origEntityID, *death)

	loadsBefore := len(rec.stageLoads)
	g.step(0.05)

	if len(rec.stageLoads) != loadsBefore {
		t.Fatalf("same-stage respawn must NOT emit StageLoadAssigned")
	}
	if sess.state != sessionStateStageLoaded || sess.player.EntityID != origEntityID {
		t.Fatalf("expected preserved entity ID %s and StageLoaded state, got %s state=%d", origEntityID, sess.player.EntityID, sess.state)
	}
	if stage.Has[stage.DeathComponent](town.ECS, origEntityID) {
		t.Fatal("expected DeathComponent removed after same-stage respawn")
	}
	hc, _ := stage.Get[stage.HealthComponent](town.ECS, origEntityID)
	if hc.Current != 125 || hc.Maximum != 125 || sess.player.Health.Current != 125 || sess.player.Health.Maximum != 125 {
		t.Fatalf("expected full health 125/125 in ECS and Player, got ecs=%+v player=%+v", hc, sess.player.Health)
	}
	mc, _ := stage.Get[stage.MovementComponent](town.ECS, origEntityID)
	if len(mc.Path) != 0 {
		t.Fatalf("expected movement path reset on respawn, got %+v", mc)
	}
	tr, _ := stage.Get[stage.Transform](town.ECS, origEntityID)
	defSpawn := town.ResolveSpawnPoint(stage.DefaultSpawnPoint)
	if tr.Position != defSpawn.Position {
		t.Fatalf("expected relocation to %+v, got %+v", defSpawn.Position, tr.Position)
	}
	if len(rec.respawned) != 1 || rec.respawned[0].EntityID != uuid.UUID(origEntityID) {
		t.Fatalf("expected PlayerRespawned for entity %s, got %+v", origEntityID, rec.respawned)
	}

	// Next periodic snapshot exposes restored health.
	lastSnap := rec.snapshots[len(rec.snapshots)-1]
	ent, found := findSnapshotEntity(lastSnap, uuid.UUID(origEntityID))
	if !found || ent.Health == nil || ent.Health.Current != 125 || ent.Health.Maximum != 125 {
		t.Fatalf("expected next snapshot health 125/125, got %+v found=%v", ent, found)
	}
}

func TestGameCrossStageRespawnAndHealthResetRegression(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	town := g.findStageBySlug("town_square")
	inn := g.findStageBySlug("inn")
	// RespawnStageID defaults to inn when DamageEvent fires.

	ch := makeTestCharacter(t, "Aldric", 15) // 125 max HP
	ch2 := makeTestCharacter(t, "Lyra", 10)
	sid := connectAndEnterStage(t, g, bus, rec, ch)
	_ = connectAndEnterStage(t, g, bus, rec, ch2)

	sess, _ := g.sessions.getBySession(sid)
	oldEntityID := sess.player.EntityID

	// Damage below max, then lethal damage.
	g.events.Emit(stage.DamageEvent{StageID: town.ID, Target: oldEntityID, RawAmount: 50})
	g.step(0.05)
	g.events.Emit(stage.DamageEvent{StageID: town.ID, Target: oldEntityID, RawAmount: 100})
	g.step(0.05)

	death, ok := stage.Get[stage.DeathComponent](town.ECS, oldEntityID)
	if !ok {
		t.Fatal("expected DeathComponent after lethal damage")
	}
	death.RespawnAt = time.Now().Add(-time.Second)
	stage.Set(town.ECS, oldEntityID, *death)

	leftBefore := len(rec.left)
	g.step(0.05)

	// Cross-stage respawn emits PlayerLeftStage ONCE and sends StageLoadAssigned(inn).
	if len(rec.left) != leftBefore+1 {
		t.Fatalf("expected exactly 1 PlayerLeftStage on cross-stage respawn, got %d", len(rec.left)-leftBefore)
	}
	if _, stillInTown := town.Players[ch.ID]; stillInTown {
		t.Fatal("expected player removed from town_square")
	}
	if town.ECS.HasEntity(oldEntityID) {
		t.Fatalf("expected old entity %s destroyed in town_square", oldEntityID)
	}
	if sess.state != sessionStateStageLoading || sess.pendingStageID != inn.ID {
		t.Fatalf("expected session pending load of inn, got state=%d pending=%s", sess.state, sess.pendingStageID)
	}

	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "respawn-inn", StageID: uuid.UUID(inn.ID)})
	g.step(0.05)

	if countPlayerStageRegistrations(g, ch.ID) != 1 {
		t.Fatalf("expected player in exactly 1 stage after cross-stage respawn, got %d", countPlayerStageRegistrations(g, ch.ID))
	}
	if sess.player.EntityID == uuid.Nil || sess.player.EntityID == oldEntityID {
		t.Fatalf("expected new destination entity ID, got %s (old %s)", sess.player.EntityID, oldEntityID)
	}
	hc, ok := stage.Get[stage.HealthComponent](inn.ECS, sess.player.EntityID)
	if !ok || hc.Current != 125 || hc.Maximum != 125 || sess.player.Health.Current != 125 {
		t.Fatalf("expected restored 125/125 health after cross-stage respawn, got ecs=%+v player=%+v", hc, sess.player.Health)
	}

	initSnap, ok := latestStageSnapshot(rec.snapshots, inn.ID, true)
	if !ok {
		t.Fatal("expected initial snapshot for inn after cross-stage respawn")
	}
	if ent, found := findSnapshotEntity(initSnap, uuid.UUID(sess.player.EntityID)); !found || ent.Health == nil || ent.Health.Current != 125 || ent.Health.Maximum != 125 {
		t.Fatalf("expected initial destination snapshot health 125/125, got %+v found=%v", ent, found)
	}
	periodicSnap, ok := latestStageSnapshot(rec.snapshots, inn.ID, false)
	if !ok {
		t.Fatal("expected periodic snapshot for inn after cross-stage respawn")
	}
	ent, found := findSnapshotEntity(periodicSnap, uuid.UUID(sess.player.EntityID))
	if !found || ent.Health == nil || ent.Health.Current != 125 || ent.Health.Maximum != 125 {
		t.Fatalf("expected periodic destination snapshot health 125/125, got %+v found=%v", ent, found)
	}
}

func TestGameLivingRelocationPreservesHealthAndComponents(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	town := g.findStageBySlug("town_square")

	ch := makeTestCharacter(t, "Aldric", 15)
	sid := connectAndEnterStage(t, g, bus, rec, ch)
	sess, _ := g.sessions.getBySession(sid)

	g.events.Emit(stage.DamageEvent{StageID: town.ID, Target: sess.player.EntityID, RawAmount: 50})
	g.step(0.05)

	g.events.Emit(stage.StageTransitionEvent{
		FromStage:     town,
		CharacterID:   ch.ID,
		TargetID:      sess.player.EntityID,
		TargetStageID: town.ID,
		TargetSpawn:   "north_gate",
	})
	g.step(0.05)

	hc, _ := stage.Get[stage.HealthComponent](town.ECS, sess.player.EntityID)
	if hc.Current != 75 || hc.Maximum != 125 || sess.player.Health.Current != 75 {
		t.Fatalf("expected living relocation to keep 75/125 health, got ecs=%+v player=%+v", hc, sess.player.Health)
	}
	if len(rec.respawned) != 1 || rec.respawned[0].EntityID != uuid.UUID(sess.player.EntityID) {
		t.Fatalf("expected PlayerRespawned for living relocation, got %+v", rec.respawned)
	}
	lastSnap := rec.snapshots[len(rec.snapshots)-1]
	ent, _ := findSnapshotEntity(lastSnap, uuid.UUID(sess.player.EntityID))
	if ent.Health == nil || ent.Health.Current != 75 {
		t.Fatalf("expected snapshot to show living health 75, got %+v", ent.Health)
	}
}

func TestGameFailedRespawnResetsRequestedAndRecovers(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	town := g.findStageBySlug("town_square")
	g.damageSys.RespawnStageID = town.ID

	ch := makeTestCharacter(t, "Aldric", 15)
	sid := connectAndEnterStage(t, g, bus, rec, ch)
	sess, _ := g.sessions.getBySession(sid)
	eid := sess.player.EntityID

	g.events.Emit(stage.DamageEvent{StageID: town.ID, Target: eid, RawAmount: 200})
	g.step(0.05)

	// Configure an invalid spawn point so respawn fails cleanly.
	death, _ := stage.Get[stage.DeathComponent](town.ECS, eid)
	death.RespawnAt = time.Now().Add(-time.Second)
	death.SpawnPoint = "missing_spawn"
	stage.Set(town.ECS, eid, *death)

	g.step(0.05)

	if len(rec.respawned) != 0 {
		t.Fatalf("failed respawn must NOT publish PlayerRespawned, got %+v", rec.respawned)
	}
	deathAfterFail, ok := stage.Get[stage.DeathComponent](town.ECS, eid)
	if !ok {
		t.Fatal("expected DeathComponent retained after failed respawn")
	}
	if deathAfterFail.RespawnRequested {
		t.Fatal("expected RespawnRequested reset to false after failed respawn so retry can succeed")
	}

	// Repair spawn point and verify retry succeeds.
	deathAfterFail.SpawnPoint = stage.DefaultSpawnPoint
	stage.Set(town.ECS, eid, *deathAfterFail)
	g.step(0.05)

	if len(rec.respawned) != 1 {
		t.Fatalf("expected retry respawn to publish PlayerRespawned, got %+v", rec.respawned)
	}
	if stage.Has[stage.DeathComponent](town.ECS, eid) {
		t.Fatal("expected DeathComponent removed after retry succeeded")
	}
}

func TestGameDuplicateStaleStageLoadedAndTransitions(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	town := g.findStageBySlug("town_square")
	inn := g.findStageBySlug("inn")

	ch := makeTestCharacter(t, "Aldric", 15)
	sid := netevents.NewSessionID()
	bus.Publish(netevents.SessionConnected{SessionID: sid, AccountID: uuid.UUID(ch.OwnerID), Character: ch})
	g.step(0.05)

	// Stale/wrong stage ID while pending town_square.
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "bad-stage", StageID: uuid.UUID(inn.ID)})
	g.step(0.05)
	if len(rec.rejected) != 1 || rec.rejected[0].Code != gameevents.RejectionInvalidStageState {
		t.Fatalf("expected RejectionInvalidStageState for wrong pending stage, got %+v", rec.rejected)
	}

	// Valid stage.loaded.
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "ok-stage", StageID: uuid.UUID(town.ID)})
	g.step(0.05)

	// Duplicate stage.loaded after already loaded.
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "dup-stage", StageID: uuid.UUID(town.ID)})
	g.step(0.05)
	if len(rec.rejected) != 2 || rec.rejected[1].Code != gameevents.RejectionInvalidStageState {
		t.Fatalf("expected RejectionInvalidStageState for duplicate stage.loaded, got %+v", rec.rejected)
	}
	if countPlayerStageRegistrations(g, ch.ID) != 1 {
		t.Fatalf("expected exactly 1 stage registration, got %d", countPlayerStageRegistrations(g, ch.ID))
	}

	// Stale StageTransitionEvent with wrong TargetID is ignored without corrupting session.
	g.events.Emit(stage.StageTransitionEvent{
		FromStage:     town,
		CharacterID:   ch.ID,
		TargetID:      uuid.New(),
		TargetStageID: inn.ID,
	})
	g.step(0.05)
	sess, _ := g.sessions.getBySession(sid)
	if sess.state != sessionStateStageLoaded || sess.stageID != town.ID {
		t.Fatalf("expected session unaffected by stale transition, got state=%d stage=%s", sess.state, sess.stageID)
	}
}

func TestGameDisconnectGraceExpireAndReconnectScenarios(t *testing.T) {
	// Scenario A: Disconnect during pending stage transition -> expires cleanly.
	{
		g, bus, _ := newStartedTestGame(t)
		ch := makeTestCharacter(t, "PendingDisc", 10)
		sid := netevents.NewSessionID()
		bus.Publish(netevents.SessionConnected{SessionID: sid, AccountID: uuid.UUID(ch.OwnerID), Character: ch})
		g.step(0.05)

		bus.Publish(netevents.SessionDisconnected{SessionID: sid, AccountID: uuid.UUID(ch.OwnerID)})
		g.step(0.05)
		sess, ok := g.sessions.getBySession(sid)
		if !ok || sess.disconnectedAt.IsZero() {
			t.Fatal("expected session marked disconnected during grace period")
		}

		// Force grace expiration.
		sess.disconnectedAt = time.Now().Add(-defaultGracePeriod - time.Second)
		g.step(0.05)
		if _, exists := g.sessions.getBySession(sid); exists {
			t.Fatal("expected expired pending session removed")
		}
		if _, exists := g.sessions.getByPlayer(ch.ID); exists {
			t.Fatal("expected expired player index removed")
		}
	}

	// Scenario B: Reconnect with invalid pending transition data falls back to default stage.
	{
		g, bus, rec := newStartedTestGame(t)
		town := g.findStageBySlug("town_square")
		ch := makeTestCharacter(t, "BadPending", 10)
		sid1 := netevents.NewSessionID()
		bus.Publish(netevents.SessionConnected{SessionID: sid1, AccountID: uuid.UUID(ch.OwnerID), Character: ch})
		g.step(0.05)

		sess1, _ := g.sessions.getBySession(sid1)
		sess1.pendingStageID = stage.NewStageID() // bogus stage ID
		sess1.pendingSpawn = "bogus_spawn"
		bus.Publish(netevents.SessionDisconnected{SessionID: sid1, AccountID: uuid.UUID(ch.OwnerID)})
		g.step(0.05)

		sid2 := netevents.NewSessionID()
		bus.Publish(netevents.SessionConnected{SessionID: sid2, AccountID: uuid.UUID(ch.OwnerID), Character: ch})
		g.step(0.05)

		lastLoad := rec.stageLoads[len(rec.stageLoads)-1]
		if lastLoad.StageID != uuid.UUID(town.ID) {
			t.Fatalf("expected fallback to default town_square stage, got %s", lastLoad.StageID)
		}
		if _, oldExists := g.sessions.getBySession(sid1); oldExists {
			t.Fatal("expected stale session ID removed on reconnect")
		}
	}

	// Scenario C: Disconnect while dead -> grace expires cleanly, or reconnect spawns alive without orphaned dead entity.
	{
		g, bus, rec := newStartedTestGame(t)
		town := g.findStageBySlug("town_square")
		inn := g.findStageBySlug("inn")
		ch := makeTestCharacter(t, "DeadReconn", 15)
		sid1 := connectAndEnterStage(t, g, bus, rec, ch)
		sess1, _ := g.sessions.getBySession(sid1)
		deadEID := sess1.player.EntityID

		g.events.Emit(stage.DamageEvent{StageID: town.ID, Target: deadEID, RawAmount: 200})
		g.step(0.05)
		bus.Publish(netevents.SessionDisconnected{SessionID: sid1, AccountID: uuid.UUID(ch.OwnerID)})
		g.step(0.05)

		// Reconnect before grace expires.
		sid2 := netevents.NewSessionID()
		bus.Publish(netevents.SessionConnected{SessionID: sid2, AccountID: uuid.UUID(ch.OwnerID), Character: ch})
		g.step(0.05)

		if town.ECS.HasEntity(deadEID) {
			t.Fatalf("expected old dead entity %s destroyed on reconnect", deadEID)
		}
		if _, inTown := town.Players[ch.ID]; inTown {
			t.Fatal("expected old dead player removed from town_square on reconnect")
		}
		lastLoad := rec.stageLoads[len(rec.stageLoads)-1]
		if lastLoad.StageID != uuid.UUID(inn.ID) {
			t.Fatalf("expected dead reconnect routed to inn, got %s", lastLoad.StageID)
		}
		bus.Publish(gameevents.StageLoadedRequested{SessionID: sid2, CorrelationID: "loaded-reconn", StageID: uuid.UUID(inn.ID)})
		g.step(0.05)
		sess2, _ := g.sessions.getBySession(sid2)
		if sess2.player.Health.Current != 125 || sess2.player.Health.Maximum != 125 {
			t.Fatalf("expected reconnected dead player restored to 125/125, got %+v", sess2.player.Health)
		}
		if countPlayerStageRegistrations(g, ch.ID) != 1 {
			t.Fatalf("expected player in exactly 1 stage, got %d", countPlayerStageRegistrations(g, ch.ID))
		}
	}

	// Scenario D: Living player disconnects in inn with 80/125 HP and reconnects within grace period -> resumes inn with 80/125 HP and no duplicate entity.
	{
		g, bus, rec := newStartedTestGame(t)
		town := g.findStageBySlug("town_square")
		inn := g.findStageBySlug("inn")
		ch := makeTestCharacter(t, "InnReconn", 15)
		sid1 := connectAndEnterStage(t, g, bus, rec, ch)

		// Move into inn and take damage.
		innDoorID := uuid.MustParse("11111111-0000-4000-8000-000000000003")
		bus.Publish(gameevents.MoveRequested{SessionID: sid1, CorrelationID: "mv", X: 26, Z: 16})
		for i := 0; i < 40; i++ {
			g.step(0.05)
		}
		bus.Publish(gameevents.DoorOpenRequested{SessionID: sid1, CorrelationID: "enter", TargetID: innDoorID})
		g.step(0.05)
		bus.Publish(gameevents.StageLoadedRequested{SessionID: sid1, CorrelationID: "load-inn", StageID: uuid.UUID(inn.ID)})
		g.step(0.05)

		sess1, _ := g.sessions.getBySession(sid1)
		oldInnEID := sess1.player.EntityID
		g.events.Emit(stage.DamageEvent{StageID: inn.ID, Target: oldInnEID, RawAmount: 45})
		g.step(0.05)

		bus.Publish(netevents.SessionDisconnected{SessionID: sid1, AccountID: uuid.UUID(ch.OwnerID)})
		g.step(0.05)

		sid2 := netevents.NewSessionID()
		bus.Publish(netevents.SessionConnected{SessionID: sid2, AccountID: uuid.UUID(ch.OwnerID), Character: ch})
		g.step(0.05)

		if inn.ECS.HasEntity(oldInnEID) {
			t.Fatalf("expected old inn entity %s cleaned up on reconnect", oldInnEID)
		}
		lastLoad := rec.stageLoads[len(rec.stageLoads)-1]
		if lastLoad.StageID != uuid.UUID(inn.ID) {
			t.Fatalf("expected living reconnect to resume inn, got %s", lastLoad.StageID)
		}
		bus.Publish(gameevents.StageLoadedRequested{SessionID: sid2, CorrelationID: "reload-inn", StageID: uuid.UUID(inn.ID)})
		g.step(0.05)
		sess2, _ := g.sessions.getBySession(sid2)
		if sess2.player.Health.Current != 80 || sess2.player.Health.Maximum != 125 {
			t.Fatalf("expected living reconnect to preserve 80/125 health, got %+v", sess2.player.Health)
		}
		if _, inTown := town.Players[ch.ID]; inTown {
			t.Fatal("expected player not registered in town_square")
		}
		if countPlayerStageRegistrations(g, ch.ID) != 1 {
			t.Fatalf("expected player registered in exactly 1 stage, got %d", countPlayerStageRegistrations(g, ch.ID))
		}
	}

	// Scenario E: Disconnect while dead and let grace period expire -> entity destroyed, PlayerLeftStage emitted, zero orphaned state.
	{
		g, bus, rec := newStartedTestGame(t)
		town := g.findStageBySlug("town_square")
		ch1 := makeTestCharacter(t, "DeadExpire", 15)
		ch2 := makeTestCharacter(t, "Observer", 10)
		sid1 := connectAndEnterStage(t, g, bus, rec, ch1)
		sid2 := connectAndEnterStage(t, g, bus, rec, ch2)

		sess1, _ := g.sessions.getBySession(sid1)
		deadEID := sess1.player.EntityID
		g.events.Emit(stage.DamageEvent{StageID: town.ID, Target: deadEID, RawAmount: 200})
		g.step(0.05)

		bus.Publish(netevents.SessionDisconnected{SessionID: sid1, AccountID: uuid.UUID(ch1.OwnerID)})
		g.step(0.05)
		sess1.disconnectedAt = time.Now().Add(-defaultGracePeriod - time.Second)
		leftBefore := len(rec.left)
		g.step(0.05)

		if town.ECS.HasEntity(deadEID) {
			t.Fatalf("expected dead entity %s destroyed on grace expiration", deadEID)
		}
		if _, inTown := town.Players[ch1.ID]; inTown {
			t.Fatal("expected expired dead player removed from town_square")
		}
		if len(rec.left) != leftBefore+1 || !slices.Contains(rec.left[len(rec.left)-1].Recipients, sid2) {
			t.Fatalf("expected PlayerLeftStage broadcast to observer on dead grace expiration, got %+v", rec.left)
		}
	}
}

func TestMoveCancelsActiveAttack(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	var stopped []gameevents.AttackStopped
	unsub := events.On(bus, func(e gameevents.AttackStopped) {
		stopped = append(stopped, e)
	})
	defer unsub()

	ch := makeTestCharacter(t, "Fighter", 15)
	sid := connectAndEnterStage(t, g, bus, rec, ch)

	sess, ok := g.sessions.getBySession(sid)
	if !ok {
		t.Fatal("expected active session")
	}
	town := g.findStageBySlug("town_square")
	playerTr, _ := stage.Get[stage.Transform](town.ECS, sess.player.EntityID)

	targetPos := stage.Vec3{X: playerTr.Position.X + 1.5, Y: playerTr.Position.Y, Z: playerTr.Position.Z}
	targetID := town.SpawnEntity(uuid.New(), "Dummy", stage.EntityCreature, "", stage.NewTransform(targetPos))
	stage.Set(town.ECS, targetID, stage.AttackableComponent{})
	stage.Set(town.ECS, targetID, stage.InteractableComponent{
		Action: stage.ActionTargetAttack,
		Label:  "Attack",
		Range:  3.5,
	})
	stage.Set(town.ECS, targetID, stage.HealthComponent{Current: 50, Maximum: 50})

	bus.Publish(gameevents.TargetAttackRequested{
		SessionID:     sid,
		CorrelationID: "atk-1",
		TargetID:      uuid.UUID(targetID),
	})
	g.step(0.05)

	if !stage.Has[stage.AttackComponent](town.ECS, sess.player.EntityID) {
		t.Fatal("expected AttackComponent on player after TargetAttackRequested")
	}

	bus.Publish(gameevents.MoveRequested{
		SessionID:     sid,
		CorrelationID: "mv-cancel",
		X:             30,
		Z:             30,
	})
	g.step(0.05)

	if stage.Has[stage.AttackComponent](town.ECS, sess.player.EntityID) || stage.Has[stage.TargetComponent](town.ECS, sess.player.EntityID) {
		t.Fatal("expected AttackComponent and TargetComponent removed after MoveRequested")
	}
	mc, ok := stage.Get[stage.MovementComponent](town.ECS, sess.player.EntityID)
	if !ok || len(mc.Path) != 1 || mc.Path[0].X != 30 || mc.Path[0].Z != 30 {
		t.Fatalf("expected requested move path preserved, got %+v", mc)
	}
	if len(stopped) != 1 || stopped[0].AttackerID != uuid.UUID(sess.player.EntityID) || stopped[0].TargetID != uuid.UUID(targetID) {
		t.Fatalf("expected 1 AttackStopped event for manual move disengage, got %+v", stopped)
	}
}

func TestLockedDoorReturnsSoftFailure(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	ch := makeTestCharacter(t, "DoorTester", 15)
	sid := connectAndEnterStage(t, g, bus, rec, ch)

	sess, ok := g.sessions.getBySession(sid)
	if !ok {
		t.Fatal("expected active session")
	}
	town := g.findStageBySlug("town_square")
	playerTr, _ := stage.Get[stage.Transform](town.ECS, sess.player.EntityID)

	doorPos := stage.Vec3{X: playerTr.Position.X + 1.5, Y: playerTr.Position.Y, Z: playerTr.Position.Z}
	doorID := town.SpawnEntity(uuid.New(), "Locked Gate", stage.EntityObject, "/structures/doors/wooden/inn_door", stage.NewTransform(doorPos))
	stage.Set(town.ECS, doorID, stage.DoorComponent{})
	stage.Set(town.ECS, doorID, stage.InteractableComponent{
		Action: stage.ActionDoorOpen,
		Label:  "Open Locked Gate",
		Range:  3.5,
	})
	stage.Set(town.ECS, doorID, stage.LockComponent{
		Locked:        true,
		LockedMessage: "The gate is bolted shut.",
	})

	bus.Publish(gameevents.DoorOpenRequested{
		SessionID:     sid,
		CorrelationID: "door-locked",
		TargetID:      uuid.UUID(doorID),
	})
	g.step(0.05)

	lastInteract := rec.interactRes[len(rec.interactRes)-1]
	if lastInteract.CorrelationID != "door-locked" || lastInteract.Success || lastInteract.Message != "The gate is bolted shut." {
		t.Fatalf("expected locked door soft failure with message, got %+v", lastInteract)
	}
}

func TestDefensiveRatRetaliatesInGameLoop(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	var executed []gameevents.AttackExecuted
	unsub := events.On(bus, func(e gameevents.AttackExecuted) {
		executed = append(executed, e)
	})
	defer unsub()

	ch := makeTestCharacter(t, "RatHunter", 15) // 125 max HP
	sid := connectAndEnterStage(t, g, bus, rec, ch)
	inn := g.findStageBySlug("inn")
	cellar := g.findStageBySlug("inn_cellar")

	// Move player through town -> inn -> inn_cellar.
	innDoorID := uuid.MustParse("11111111-0000-4000-8000-000000000003")
	bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "mv-inn", X: 26, Z: 16})
	for i := 0; i < 40; i++ {
		g.step(0.05)
	}
	bus.Publish(gameevents.DoorOpenRequested{SessionID: sid, CorrelationID: "open-inn", TargetID: innDoorID})
	g.step(0.05)
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "load-inn", StageID: uuid.UUID(inn.ID)})
	g.step(0.05)

	cellarDoorID := uuid.MustParse("22222222-0000-4000-8000-000000000006")
	bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "mv-cellar", X: 17, Z: 8})
	for i := 0; i < 60; i++ {
		g.step(0.05)
	}
	bus.Publish(gameevents.DoorOpenRequested{SessionID: sid, CorrelationID: "open-cellar", TargetID: cellarDoorID})
	g.step(0.05)
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "load-cellar", StageID: uuid.UUID(cellar.ID)})
	g.step(0.05)

	sess, _ := g.sessions.getBySession(sid)
	playerID := sess.player.EntityID
	playerTr, _ := stage.Get[stage.Transform](cellar.ECS, playerID)

	// Find a spawned rat and place it 3.0 units from the player (within player range 3.5, outside rat range 2.5).
	var ratID stage.EntityID
	for id := range cellar.ECS.Entities() {
		if ident, ok := stage.Get[stage.IdentityComponent](cellar.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/rat" {
			ratID = id
			break
		}
	}
	if ratID == uuid.Nil {
		t.Fatal("expected spawned rat in inn_cellar")
	}
	ratTr, _ := stage.Get[stage.Transform](cellar.ECS, ratID)
	ratTr.Position = stage.Vec3{X: playerTr.Position.X + 3.0, Y: playerTr.Position.Y, Z: playerTr.Position.Z}

	bus.Publish(gameevents.TargetAttackRequested{
		SessionID:     sid,
		CorrelationID: "atk-rat",
		TargetID:      uuid.UUID(ratID),
	})
	ratHealth, _ := stage.Get[stage.HealthComponent](cellar.ECS, ratID)
	// Player starts 3.0 units away (within 3.5 interact range, outside 2.5 attack range) and closes in to land the hit.
	for i := 0; i < 15 && ratHealth.Current == 15; i++ {
		g.step(0.05)
	}
	if ratHealth.Current != 7 {
		t.Fatalf("expected rat HP reduced from 15 to 7, got %d", ratHealth.Current)
	}
	ratState, _ := stage.Get[stage.AIStateComponent](cellar.ECS, ratID)
	if ratState.State != stage.AIStateCombat {
		t.Fatalf("expected rat to enter combat state after taking damage, got %q", ratState.State)
	}
	ratTarget, ok := stage.Get[stage.TargetComponent](cellar.ECS, ratID)
	if !ok || ratTarget.TargetID != playerID {
		t.Fatalf("expected rat to target player %s, got %+v", playerID, ratTarget)
	}

	// Step until rat closes into 2.5 range, then advance past its 1s windup so it counter-hits.
	for i := 0; i < 10; i++ {
		g.step(0.05)
	}
	stage.Set(cellar.ECS, ratID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-2 * time.Second)})
	g.step(0.05)

	playerHealth, _ := stage.Get[stage.HealthComponent](cellar.ECS, playerID)
	if playerHealth.Current != 120 {
		t.Fatalf("expected rat counter-hit to reduce player HP from 125 to 120, got %d", playerHealth.Current)
	}
	foundRatHit := false
	for _, ev := range executed {
		if ev.AttackerID == uuid.UUID(ratID) && ev.TargetID == uuid.UUID(playerID) && ev.Damage == 5 {
			foundRatHit = true
			break
		}
	}
	if !foundRatHit {
		t.Fatalf("expected AttackExecuted event from rat %s to player %s, got %+v", ratID, playerID, executed)
	}
}

func TestFleeingRabbitBoltsInGameLoop(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	ch := makeTestCharacter(t, "RabbitChaser", 15)
	sid := connectAndEnterStage(t, g, bus, rec, ch)

	forest := g.findStageBySlug("town_skirt_forest")
	if forest == nil {
		t.Fatal("expected town_skirt_forest stage loaded")
	}

	// Move player in town_square to the north gate leading to town_skirt_forest.
	forestGateID := uuid.MustParse("11111111-0000-4000-8000-000000000005")
	bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "mv-forest", X: 20, Z: 2})
	for i := 0; i < 80; i++ {
		g.step(0.05)
	}
	bus.Publish(gameevents.DoorOpenRequested{SessionID: sid, CorrelationID: "open-forest", TargetID: forestGateID})
	g.step(0.05)
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "load-forest", StageID: uuid.UUID(forest.ID)})
	g.step(0.05)

	sess, _ := g.sessions.getBySession(sid)
	playerID := sess.player.EntityID
	playerTr, _ := stage.Get[stage.Transform](forest.ECS, playerID)
	playerTr.Position = stage.Vec3{X: 20, Y: 0, Z: 20}

	var rabbitID stage.EntityID
	for id := range forest.ECS.Entities() {
		if ident, ok := stage.Get[stage.IdentityComponent](forest.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/rabbit" {
			rabbitID = id
			break
		}
	}
	if rabbitID == uuid.Nil {
		t.Fatal("expected spawned rabbit in town_skirt_forest")
	}
	rabbitTr, _ := stage.Get[stage.Transform](forest.ECS, rabbitID)
	rabbitTr.Position = stage.Vec3{X: 22, Y: 0, Z: 20}
	if rabbitMove, ok := stage.Get[stage.MovementComponent](forest.ECS, rabbitID); ok {
		rabbitMove.Path = nil
		rabbitMove.NextWaypoint = 0
	}

	bus.Publish(gameevents.TargetAttackRequested{
		SessionID:     sid,
		CorrelationID: "atk-rabbit",
		TargetID:      uuid.UUID(rabbitID),
	})
	rabbitHealth, _ := stage.Get[stage.HealthComponent](forest.ECS, rabbitID)
	for i := 0; i < 10 && rabbitHealth.Current == 20; i++ {
		g.step(0.05)
	}
	if rabbitHealth.Current != 12 {
		t.Fatalf("expected rabbit HP reduced from 20 to 12, got %d", rabbitHealth.Current)
	}

	rabbitState, _ := stage.Get[stage.AIStateComponent](forest.ECS, rabbitID)
	if rabbitState.State != stage.AIStateFlee {
		t.Fatalf("expected rabbit AIState=flee after taking damage, got %q", rabbitState.State)
	}
	if stage.Has[stage.AttackComponent](forest.ECS, rabbitID) {
		t.Fatal("expected fleeing rabbit not to gain AttackComponent")
	}
	rabbitMove, _ := stage.Get[stage.MovementComponent](forest.ECS, rabbitID)
	if len(rabbitMove.Path) != 1 || rabbitMove.Path[0].X <= rabbitTr.Position.X {
		t.Fatalf("expected rabbit to bolt east away from player, got path=%+v from %v", rabbitMove.Path, rabbitTr.Position)
	}
}

func TestAggressiveWolfInForestGameLoop(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	var started []gameevents.AttackStarted
	var executed []gameevents.AttackExecuted
	var stopped []gameevents.AttackStopped
	unsubStart := events.On(bus, func(e gameevents.AttackStarted) {
		started = append(started, e)
	})
	defer unsubStart()
	unsubExec := events.On(bus, func(e gameevents.AttackExecuted) {
		executed = append(executed, e)
	})
	defer unsubExec()
	unsubStop := events.On(bus, func(e gameevents.AttackStopped) {
		stopped = append(stopped, e)
	})
	defer unsubStop()

	ch := makeTestCharacter(t, "WolfChallenger", 15) // 125 max HP
	sid := connectAndEnterStage(t, g, bus, rec, ch)

	skirt := g.findStageBySlug("town_skirt_forest")
	forest := g.findStageBySlug("forest")
	if skirt == nil || forest == nil {
		t.Fatalf("expected town_skirt_forest and forest stages loaded (skirt=%v forest=%v)", skirt != nil, forest != nil)
	}

	// Transition town_square -> town_skirt_forest.
	northGateID := uuid.MustParse("11111111-0000-4000-8000-000000000005")
	bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "mv-skirt", X: 20, Z: 2})
	for i := 0; i < 80; i++ {
		g.step(0.05)
	}
	bus.Publish(gameevents.DoorOpenRequested{SessionID: sid, CorrelationID: "open-skirt", TargetID: northGateID})
	g.step(0.05)
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "load-skirt", StageID: uuid.UUID(skirt.ID)})
	g.step(0.05)

	// Transition town_skirt_forest -> forest.
	forestDoorID := uuid.MustParse("a83e9f21-0000-4000-8000-000000000001")
	bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "mv-forest", X: 20, Z: 2})
	for i := 0; i < 160; i++ {
		g.step(0.05)
	}
	bus.Publish(gameevents.DoorOpenRequested{SessionID: sid, CorrelationID: "open-forest", TargetID: forestDoorID})
	g.step(0.05)
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "load-forest", StageID: uuid.UUID(forest.ID)})
	g.step(0.05)

	sess, _ := g.sessions.getBySession(sid)
	if sess.stageID != forest.ID {
		t.Fatalf("expected player in forest stage, got %s", sess.stageID)
	}
	playerID := sess.player.EntityID

	// Find the single wolf in forest.
	var wolfID stage.EntityID
	for id := range forest.ECS.Entities() {
		if ident, ok := stage.Get[stage.IdentityComponent](forest.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/wolf" {
			wolfID = id
			break
		}
	}
	if wolfID == uuid.Nil {
		t.Fatal("expected spawned wolf in forest")
	}

	// Player enters at (20, 38), safely outside wolf detection range -> wolf does not aggro on entry.
	for range 10 {
		g.step(0.05)
	}
	if stage.Has[stage.AttackComponent](forest.ECS, wolfID) {
		t.Fatal("expected wolf not to aggro on player entering at forest spawn point")
	}

	// Move player to wolf's spawn origin (guaranteed within detection range 8 of any point in radius 5).
	wolfTr, _ := stage.Get[stage.Transform](forest.ECS, wolfID)
	wolfOrigin, _ := stage.Get[stage.SpawnOriginComponent](forest.ECS, wolfID)
	bus.Publish(gameevents.MoveRequested{
		SessionID:     sid,
		CorrelationID: "mv-aggro",
		X:             wolfOrigin.Position.X,
		Z:             wolfOrigin.Position.Z,
	})
	for i := 0; i < 100 && !stage.Has[stage.AttackComponent](forest.ECS, wolfID); i++ {
		g.step(0.05)
	}
	if !stage.Has[stage.AttackComponent](forest.ECS, wolfID) {
		t.Fatal("expected wolf to aggro once player moved inside detection range")
	}
	wolfState, _ := stage.Get[stage.AIStateComponent](forest.ECS, wolfID)
	if wolfState.State != stage.AIStateCombat {
		t.Fatalf("expected wolf AIStateCombat, got %q", wolfState.State)
	}
	foundStart := false
	for _, ev := range started {
		if ev.AttackerID == uuid.UUID(wolfID) && ev.TargetID == uuid.UUID(playerID) {
			foundStart = true
			break
		}
	}
	if !foundStart {
		t.Fatalf("expected AttackStarted from wolf %s to player %s, got %+v", wolfID, playerID, started)
	}

	// Step until player arrives at spawn origin and wolf (speed 3.5) closes into attack range (2.2),
	// then advance past its 1.2s cooldown to land an 8-damage hit.
	for range 60 {
		g.step(0.05)
	}
	stage.Set(forest.ECS, wolfID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-1500 * time.Millisecond)})
	g.step(0.05)

	playerHealth, _ := stage.Get[stage.HealthComponent](forest.ECS, playerID)
	if playerHealth.Current != 117 {
		t.Fatalf("expected wolf attack to reduce player HP from 125 to 117, got %d", playerHealth.Current)
	}
	foundHit := false
	for _, ev := range executed {
		if ev.AttackerID == uuid.UUID(wolfID) && ev.TargetID == uuid.UUID(playerID) && ev.Damage == 8 {
			foundHit = true
			break
		}
	}
	if !foundHit {
		t.Fatalf("expected AttackExecuted with damage 8 from wolf, got %+v", executed)
	}

	// Move player back past wolf leash range (16) -> wolf disengages, returns to spawn origin, and becomes idle.
	bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "mv-escape", X: 20, Z: 38})
	for i := 0; i < 120 && stage.Has[stage.AttackComponent](forest.ECS, wolfID); i++ {
		g.step(0.05)
	}
	if stage.Has[stage.AttackComponent](forest.ECS, wolfID) {
		t.Fatal("expected wolf to disengage once player exceeded leash range")
	}
	foundStop := false
	for _, ev := range stopped {
		if ev.AttackerID == uuid.UUID(wolfID) && ev.TargetID == uuid.UUID(playerID) {
			foundStop = true
			break
		}
	}
	if !foundStop {
		t.Fatalf("expected AttackStopped from wolf on leash break, got %+v", stopped)
	}
	if wolfState.State != stage.AIStateReturn && wolfState.State != stage.AIStateIdle {
		t.Fatalf("expected wolf to enter return/idle after disengage, got %q", wolfState.State)
	}

	// Step until wolf finishes returning home to its SpawnOrigin.
	for i := 0; i < 120 && wolfState.State == stage.AIStateReturn; i++ {
		g.step(0.05)
	}
	if wolfState.State != stage.AIStateIdle {
		t.Fatalf("expected wolf to reach AIStateIdle at spawn origin, got %q", wolfState.State)
	}
	dx := wolfTr.Position.X - wolfOrigin.Position.X
	dz := wolfTr.Position.Z - wolfOrigin.Position.Z
	if dx*dx+dz*dz > 0.05 {
		t.Fatalf("expected wolf back at spawn origin %v, got %v", wolfOrigin.Position, wolfTr.Position)
	}
}

func TestForestReturnPortalAndCombatCleanupOnStageExit(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	ch := makeTestCharacter(t, "ForestTraveler", 15)
	sid := connectAndEnterStage(t, g, bus, rec, ch)

	skirt := g.findStageBySlug("town_skirt_forest")
	forest := g.findStageBySlug("forest")
	if skirt == nil || forest == nil {
		t.Fatalf("expected town_skirt_forest and forest loaded")
	}

	// Transition town_square -> town_skirt_forest -> forest.
	northGateID := uuid.MustParse("11111111-0000-4000-8000-000000000005")
	bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "mv-skirt", X: 20, Z: 2})
	for i := 0; i < 80; i++ {
		g.step(0.05)
	}
	bus.Publish(gameevents.DoorOpenRequested{SessionID: sid, CorrelationID: "open-skirt", TargetID: northGateID})
	g.step(0.05)
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "load-skirt", StageID: uuid.UUID(skirt.ID)})
	g.step(0.05)

	forestDoorID := uuid.MustParse("a83e9f21-0000-4000-8000-000000000001")
	bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "mv-forest", X: 20, Z: 2})
	for i := 0; i < 160; i++ {
		g.step(0.05)
	}
	bus.Publish(gameevents.DoorOpenRequested{SessionID: sid, CorrelationID: "open-forest", TargetID: forestDoorID})
	g.step(0.05)
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "load-forest", StageID: uuid.UUID(forest.ID)})
	g.step(0.05)

	var wolfID stage.EntityID
	for id := range forest.ECS.Entities() {
		if ident, ok := stage.Get[stage.IdentityComponent](forest.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/wolf" {
			wolfID = id
			break
		}
	}
	if wolfID == uuid.Nil {
		t.Fatal("expected wolf in forest")
	}

	// Engage the wolf by moving to its spawn origin (guaranteed within detection range 8 of radius 5).
	wolfTr, _ := stage.Get[stage.Transform](forest.ECS, wolfID)
	wolfOrigin, _ := stage.Get[stage.SpawnOriginComponent](forest.ECS, wolfID)
	bus.Publish(gameevents.MoveRequested{
		SessionID:     sid,
		CorrelationID: "mv-aggro",
		X:             wolfOrigin.Position.X,
		Z:             wolfOrigin.Position.Z,
	})
	for i := 0; i < 100 && !stage.Has[stage.AttackComponent](forest.ECS, wolfID); i++ {
		g.step(0.05)
	}
	if !stage.Has[stage.AttackComponent](forest.ECS, wolfID) {
		t.Fatal("expected wolf to engage player")
	}
	for range 20 {
		g.step(0.05)
	}

	// Walk back to forest exit portal and return to town_skirt_forest.
	exitPortalID := uuid.MustParse("44444444-0000-4000-8000-000000000001")
	bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "mv-exit", X: 20, Z: 38})
	for i := 0; i < 120; i++ {
		g.step(0.05)
	}
	bus.Publish(gameevents.DoorOpenRequested{SessionID: sid, CorrelationID: "open-exit", TargetID: exitPortalID})
	g.step(0.05)
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "load-skirt-return", StageID: uuid.UUID(skirt.ID)})
	g.step(0.05)

	sess, _ := g.sessions.getBySession(sid)
	if sess.stageID != skirt.ID {
		t.Fatalf("expected player returned to town_skirt_forest, got stage %s", sess.stageID)
	}
	returnedPlayerID := sess.player.EntityID
	returnedTr, _ := stage.Get[stage.Transform](skirt.ECS, returnedPlayerID)
	if math.Abs(returnedTr.Position.X-20) > 1e-6 || math.Abs(returnedTr.Position.Z-2) > 1e-6 {
		t.Fatalf("expected player at forest_entrance spawn (20, 0, 2), got %+v", returnedTr.Position)
	}
	if stage.Has[stage.AttackComponent](skirt.ECS, returnedPlayerID) || stage.Has[stage.TargetComponent](skirt.ECS, returnedPlayerID) {
		t.Fatal("expected no stale Attack/Target components on returned player")
	}

	// Re-enter forest: wolf must clear any stale target from prior visit and return to origin/idle.
	bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "mv-reenter", X: 20, Z: 1.5})
	for i := 0; i < 10; i++ {
		g.step(0.05)
	}
	bus.Publish(gameevents.DoorOpenRequested{SessionID: sid, CorrelationID: "open-reenter", TargetID: forestDoorID})
	g.step(0.05)
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "load-forest-2", StageID: uuid.UUID(forest.ID)})
	g.step(0.05)

	for i := 0; i < 120; i++ {
		g.step(0.05)
	}
	if stage.Has[stage.AttackComponent](forest.ECS, wolfID) || stage.Has[stage.TargetComponent](forest.ECS, wolfID) {
		t.Fatal("expected wolf to have no stale combat components after player re-entered")
	}
	wolfState, _ := stage.Get[stage.AIStateComponent](forest.ECS, wolfID)
	if wolfState.State != stage.AIStateIdle && wolfState.State != stage.AIStateWander {
		t.Fatalf("expected wolf back in normal idle/wander state, got %q", wolfState.State)
	}
	if d := math.Hypot(wolfTr.Position.X-wolfOrigin.Position.X, wolfTr.Position.Z-wolfOrigin.Position.Z); d > float64(wolfOrigin.Radius)+1e-6 {
		t.Fatalf("expected wolf within spawn radius %d of %v, got %v (dist=%.4f)", wolfOrigin.Radius, wolfOrigin.Position, wolfTr.Position, d)
	}
}

func walkAndTransitionStage(
	t *testing.T,
	g *Game,
	bus *events.Bus,
	sid netevents.SessionID,
	doorID uuid.UUID,
	moveX, moveZ float64,
	walkTicks int,
	targetStageID stage.StageID,
) {
	t.Helper()
	bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "mv-" + doorID.String(), X: moveX, Z: moveZ})
	for range walkTicks {
		g.step(0.05)
	}
	bus.Publish(gameevents.DoorOpenRequested{SessionID: sid, CorrelationID: "open-" + doorID.String(), TargetID: doorID})
	g.step(0.05)
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "load-" + doorID.String(), StageID: uuid.UUID(targetStageID)})
	g.step(0.05)
}

func enterForestFromTownSquare(t *testing.T, g *Game, bus *events.Bus, sid netevents.SessionID) {
	t.Helper()
	skirt := g.findStageBySlug("town_skirt_forest")
	forest := g.findStageBySlug("forest")
	if skirt == nil || forest == nil {
		t.Fatal("expected town_skirt_forest and forest stages loaded")
	}
	northGateID := uuid.MustParse("11111111-0000-4000-8000-000000000005")
	walkAndTransitionStage(t, g, bus, sid, northGateID, 20, 2, 80, skirt.ID)
	forestDoorID := uuid.MustParse("a83e9f21-0000-4000-8000-000000000001")
	walkAndTransitionStage(t, g, bus, sid, forestDoorID, 20, 2, 160, forest.ID)
}

func enterCellarFromTownSquare(t *testing.T, g *Game, bus *events.Bus, sid netevents.SessionID) {
	t.Helper()
	inn := g.findStageBySlug("inn")
	cellar := g.findStageBySlug("inn_cellar")
	if inn == nil || cellar == nil {
		t.Fatal("expected inn and inn_cellar stages loaded")
	}
	innDoorID := uuid.MustParse("11111111-0000-4000-8000-000000000003")
	walkAndTransitionStage(t, g, bus, sid, innDoorID, 26, 16, 40, inn.ID)
	cellarDoorID := uuid.MustParse("22222222-0000-4000-8000-000000000006")
	walkAndTransitionStage(t, g, bus, sid, cellarDoorID, 17, 8, 60, cellar.ID)
}

func TestMoveCancelAndImmediateReattackPreservesCooldownInGameLoop(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	var executed []gameevents.AttackExecuted
	unsub := events.On(bus, func(e gameevents.AttackExecuted) {
		executed = append(executed, e)
	})
	defer unsub()

	ch := makeTestCharacter(t, "CancelTester", 15)
	sid := connectAndEnterStage(t, g, bus, rec, ch)
	sess, _ := g.sessions.getBySession(sid)
	town := g.findStageBySlug("town_square")
	playerID := sess.player.EntityID
	playerTr, _ := stage.Get[stage.Transform](town.ECS, playerID)

	targetPos := stage.Vec3{X: playerTr.Position.X + 1.5, Y: playerTr.Position.Y, Z: playerTr.Position.Z}
	targetID := town.SpawnEntity(uuid.New(), "Dummy", stage.EntityCreature, "", stage.NewTransform(targetPos))
	stage.Set(town.ECS, targetID, stage.AttackableComponent{})
	stage.Set(town.ECS, targetID, stage.InteractableComponent{Action: stage.ActionTargetAttack, Label: "Attack", Range: 3.5})
	stage.Set(town.ECS, targetID, stage.HealthComponent{Current: 50, Maximum: 50})

	// Initial attack executes hit #1 immediately.
	bus.Publish(gameevents.TargetAttackRequested{SessionID: sid, CorrelationID: "atk-1", TargetID: uuid.UUID(targetID)})
	g.step(0.05)
	if len(executed) != 1 {
		t.Fatalf("expected 1 initial hit, got %+v", executed)
	}

	// Cancel via move (just 0.2 units so player remains within attack range) and immediately re-attack.
	bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "mv-cancel", X: playerTr.Position.X + 0.2, Z: playerTr.Position.Z})
	g.step(0.05)
	if stage.Has[stage.AttackComponent](town.ECS, playerID) || stage.Has[stage.TargetComponent](town.ECS, playerID) {
		t.Fatal("expected AttackComponent and TargetComponent removed on MoveRequested")
	}
	if !stage.Has[stage.AttackCooldownComponent](town.ECS, playerID) {
		t.Fatal("expected AttackCooldownComponent preserved after MoveRequested")
	}

	bus.Publish(gameevents.TargetAttackRequested{SessionID: sid, CorrelationID: "atk-2", TargetID: uuid.UUID(targetID)})
	g.step(0.05)
	if len(executed) != 1 {
		t.Fatalf("expected cooldown preserved across move-cancel + re-attack, got %d hits", len(executed))
	}

	// Once cooldown elapses, the next hit lands.
	stage.Set(town.ECS, playerID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-2 * time.Second)})
	g.step(0.05)
	if len(executed) != 2 {
		t.Fatalf("expected 2nd hit after cooldown elapsed, got %+v", executed)
	}
}

func TestWolfCombatCleanedUpWhenPlayerLeavesEmptyForest(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	var stopped []gameevents.AttackStopped
	unsub := events.On(bus, func(e gameevents.AttackStopped) {
		stopped = append(stopped, e)
	})
	defer unsub()

	chA := makeTestCharacter(t, "WolfBaitA", 15)
	sidA := connectAndEnterStage(t, g, bus, rec, chA)
	enterForestFromTownSquare(t, g, bus, sidA)

	forest := g.findStageBySlug("forest")
	var wolfID stage.EntityID
	for id := range forest.ECS.Entities() {
		if ident, ok := stage.Get[stage.IdentityComponent](forest.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/wolf" {
			wolfID = id
			break
		}
	}
	if wolfID == uuid.Nil {
		t.Fatal("expected wolf in forest")
	}

	wolfTr, _ := stage.Get[stage.Transform](forest.ECS, wolfID)
	wolfOrigin, _ := stage.Get[stage.SpawnOriginComponent](forest.ECS, wolfID)
	wolfState, _ := stage.Get[stage.AIStateComponent](forest.ECS, wolfID)

	// Engage wolf and lure it south of SpawnOrigin so it is actively pursuing away from home.
	bus.Publish(gameevents.MoveRequested{SessionID: sidA, CorrelationID: "mv-aggro", X: wolfOrigin.Position.X, Z: wolfOrigin.Position.Z})
	for i := 0; i < 100 && !stage.Has[stage.AttackComponent](forest.ECS, wolfID); i++ {
		g.step(0.05)
	}
	if !stage.Has[stage.AttackComponent](forest.ECS, wolfID) {
		t.Fatal("expected wolf to engage player A")
	}
	bus.Publish(gameevents.MoveRequested{SessionID: sidA, CorrelationID: "mv-lure", X: wolfOrigin.Position.X, Z: wolfOrigin.Position.Z + 8})
	for range 30 {
		g.step(0.05)
	}
	if wolfState.State != stage.AIStateCombat {
		t.Fatalf("expected wolf in AIStateCombat before player A leaves, got %q", wolfState.State)
	}

	// Player A disconnects and grace expires -> forest becomes empty (PlayerCount == 0).
	bus.Publish(netevents.SessionDisconnected{SessionID: sidA, AccountID: uuid.UUID(chA.OwnerID)})
	g.step(0.05)
	sessA, _ := g.sessions.getBySession(sidA)
	sessA.disconnectedAt = time.Now().Add(-defaultGracePeriod - time.Second)
	g.step(0.05)

	if forest.PlayerCount() != 0 {
		t.Fatalf("expected forest empty after player A expired, got %d", forest.PlayerCount())
	}
	// Immediately verify cleanup while forest is empty & inactive (no ticking occurred on forest after removal).
	if stage.Has[stage.AttackComponent](forest.ECS, wolfID) || stage.Has[stage.TargetComponent](forest.ECS, wolfID) {
		t.Fatal("expected wolf AttackComponent and TargetComponent cleaned up immediately on empty stage departure")
	}
	if wolfState.State != stage.AIStateReturn {
		t.Fatalf("expected wolf to transition to AIStateReturn immediately, got %q", wolfState.State)
	}
	wolfMove, _ := stage.Get[stage.MovementComponent](forest.ECS, wolfID)
	if len(wolfMove.Path) != 1 || wolfMove.Path[0] != wolfOrigin.Position {
		t.Fatalf("expected wolf return path to SpawnOrigin %v, got %+v", wolfOrigin.Position, wolfMove.Path)
	}
	if len(stopped) != 0 {
		t.Fatalf("expected no AttackStopped broadcast when stage became empty, got %+v", stopped)
	}

	// Player B enters forest later: must NOT receive any obsolete AttackStopped event.
	chB := makeTestCharacter(t, "WolfScoutB", 15)
	sidB := connectAndEnterStage(t, g, bus, rec, chB)
	enterForestFromTownSquare(t, g, bus, sidB)

	for range 40 {
		g.step(0.05)
	}
	if len(stopped) != 0 {
		t.Fatalf("expected new player B not to receive obsolete AttackStopped event, got %+v", stopped)
	}
	if wolfState.State != stage.AIStateIdle && wolfState.State != stage.AIStateWander {
		t.Fatalf("expected wolf to finish returning to idle/wander, got %q", wolfState.State)
	}

	// Player B moves into detection range -> wolf engages Player B normally.
	sessB, _ := g.sessions.getBySession(sidB)
	playerBID := sessB.player.EntityID
	bus.Publish(gameevents.MoveRequested{SessionID: sidB, CorrelationID: "mv-aggro-b", X: wolfOrigin.Position.X, Z: wolfOrigin.Position.Z})
	for i := 0; i < 100 && !stage.Has[stage.AttackComponent](forest.ECS, wolfID); i++ {
		g.step(0.05)
	}
	targetCmp, ok := stage.Get[stage.TargetComponent](forest.ECS, wolfID)
	if !ok || targetCmp.TargetID != playerBID {
		t.Fatalf("expected wolf to acquire player B %s normally, got %+v (pos=%v)", playerBID, targetCmp, wolfTr.Position)
	}
}

func TestRatCombatCleanedUpWhenSolePlayerExitsEmptyCellar(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	var stopped []gameevents.AttackStopped
	unsub := events.On(bus, func(e gameevents.AttackStopped) {
		stopped = append(stopped, e)
	})
	defer unsub()

	chA := makeTestCharacter(t, "CellarVisitorA", 15)
	sidA := connectAndEnterStage(t, g, bus, rec, chA)
	enterCellarFromTownSquare(t, g, bus, sidA)

	inn := g.findStageBySlug("inn")
	cellar := g.findStageBySlug("inn_cellar")
	sessA, _ := g.sessions.getBySession(sidA)
	playerAID := sessA.player.EntityID

	var ratID stage.EntityID
	for id := range cellar.ECS.Entities() {
		if ident, ok := stage.Get[stage.IdentityComponent](cellar.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/rat" {
			ratID = id
			break
		}
	}
	if ratID == uuid.Nil {
		t.Fatal("expected rat in inn_cellar")
	}

	// Position rat near the cellar exit stairs (player is at (2.5, 10), exit door at (1, 10)).
	ratTr, _ := stage.Get[stage.Transform](cellar.ECS, ratID)
	ratTr.Position = stage.Vec3{X: 5.5, Y: 0, Z: 10}
	if mc, ok := stage.Get[stage.MovementComponent](cellar.ECS, ratID); ok {
		mc.Path = nil
		mc.NextWaypoint = 0
	}

	bus.Publish(gameevents.TargetAttackRequested{SessionID: sidA, CorrelationID: "atk-rat", TargetID: uuid.UUID(ratID)})
	ratHealth, _ := stage.Get[stage.HealthComponent](cellar.ECS, ratID)
	for i := 0; i < 15 && ratHealth.Current == 15; i++ {
		g.step(0.05)
	}
	ratState, _ := stage.Get[stage.AIStateComponent](cellar.ECS, ratID)
	if ratState.State != stage.AIStateCombat {
		t.Fatalf("expected rat in AIStateCombat targeting player A, got %q", ratState.State)
	}
	stoppedBeforeExit := len(stopped)

	// Player A steps to cellar stairs and returns to inn while rat is still in combat -> cellar becomes empty.
	stairsDoorID := uuid.MustParse("33333333-0000-4000-8000-000000000001")
	walkAndTransitionStage(t, g, bus, sidA, stairsDoorID, 2.5, 10, 10, inn.ID)

	if cellar.PlayerCount() != 0 {
		t.Fatalf("expected inn_cellar empty after player A exited, got %d", cellar.PlayerCount())
	}
	if stage.Has[stage.AttackComponent](cellar.ECS, ratID) || stage.Has[stage.TargetComponent](cellar.ECS, ratID) {
		t.Fatal("expected rat AttackComponent and TargetComponent cleared when sole player left cellar")
	}
	if ratState.State != stage.AIStateIdle {
		t.Fatalf("expected rat AIStateIdle after player departure, got %q", ratState.State)
	}
	if mc, _ := stage.Get[stage.MovementComponent](cellar.ECS, ratID); len(mc.Path) != 0 {
		t.Fatalf("expected rat movement path cleared, got %+v", mc.Path)
	}
	for _, ev := range stopped[stoppedBeforeExit:] {
		if ev.AttackerID == uuid.UUID(ratID) && ev.TargetID == uuid.UUID(playerAID) {
			t.Fatalf("expected no rat AttackStopped broadcast when cellar became empty, got %+v", ev)
		}
	}

	// Player B enters inn_cellar: no obsolete AttackStopped, and rat retaliates normally when attacked.
	chB := makeTestCharacter(t, "CellarVisitorB", 15)
	sidB := connectAndEnterStage(t, g, bus, rec, chB)
	enterCellarFromTownSquare(t, g, bus, sidB)
	g.step(0.05)

	for _, ev := range stopped[stoppedBeforeExit:] {
		if ev.AttackerID == uuid.UUID(ratID) && ev.TargetID == uuid.UUID(playerAID) {
			t.Fatalf("expected player B not to receive obsolete rat AttackStopped event, got %+v", ev)
		}
	}

	// Restore rat health in ECS before Player B's hit so an 11-damage unarmed strike leaves it alive to retaliate.
	ratHealth = stage.Set(cellar.ECS, ratID, stage.HealthComponent{Current: ratHealth.Maximum, Maximum: ratHealth.Maximum})
	sessB, _ := g.sessions.getBySession(sidB)
	playerBID := sessB.player.EntityID
	ratTr.Position = stage.Vec3{X: 4.5, Y: 0, Z: 10}
	bus.Publish(gameevents.TargetAttackRequested{SessionID: sidB, CorrelationID: "atk-rat-b", TargetID: uuid.UUID(ratID)})
	for i := 0; i < 15 && ratHealth.Current == ratHealth.Maximum; i++ {
		g.step(0.05)
	}
	if ratState.State != stage.AIStateCombat {
		t.Fatalf("expected rat to retaliate against player B, got %q", ratState.State)
	}
	ratTarget, ok := stage.Get[stage.TargetComponent](cellar.ECS, ratID)
	if !ok || ratTarget.TargetID != playerBID {
		t.Fatalf("expected rat to target player B %s, got %+v", playerBID, ratTarget)
	}
}

func TestDepartingPlayerCombatCleanupNotifiesRemainingStagePlayer(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	var stopped []gameevents.AttackStopped
	unsub := events.On(bus, func(e gameevents.AttackStopped) {
		stopped = append(stopped, e)
	})
	defer unsub()

	chA := makeTestCharacter(t, "StayLeaveA", 15)
	sidA := connectAndEnterStage(t, g, bus, rec, chA)
	enterCellarFromTownSquare(t, g, bus, sidA)

	chB := makeTestCharacter(t, "StayLeaveB", 15)
	sidB := connectAndEnterStage(t, g, bus, rec, chB)
	enterCellarFromTownSquare(t, g, bus, sidB)

	inn := g.findStageBySlug("inn")
	cellar := g.findStageBySlug("inn_cellar")
	sessA, _ := g.sessions.getBySession(sidA)
	playerAID := sessA.player.EntityID

	var ratID stage.EntityID
	for id := range cellar.ECS.Entities() {
		if ident, ok := stage.Get[stage.IdentityComponent](cellar.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/rat" {
			ratID = id
			break
		}
	}
	ratTr, _ := stage.Get[stage.Transform](cellar.ECS, ratID)
	ratTr.Position = stage.Vec3{X: 5.0, Y: 0, Z: 10}

	bus.Publish(gameevents.TargetAttackRequested{SessionID: sidA, CorrelationID: "atk-a", TargetID: uuid.UUID(ratID)})
	ratHealth, _ := stage.Get[stage.HealthComponent](cellar.ECS, ratID)
	for i := 0; i < 15 && ratHealth.Current == 15; i++ {
		g.step(0.05)
	}

	countBeforeExit := len(stopped)
	stairsDoorID := uuid.MustParse("33333333-0000-4000-8000-000000000001")
	walkAndTransitionStage(t, g, bus, sidA, stairsDoorID, 2.5, 10, 10, inn.ID)

	foundNotify := false
	for _, ev := range stopped[countBeforeExit:] {
		if ev.AttackerID == uuid.UUID(ratID) && ev.TargetID == uuid.UUID(playerAID) {
			if len(ev.Recipients) != 1 || ev.Recipients[0] != sidB {
				t.Fatalf("expected AttackStopped sent only to remaining session %s, got %+v", sidB, ev.Recipients)
			}
			foundNotify = true
			break
		}
	}
	if !foundNotify {
		t.Fatalf("expected AttackStopped sent to remaining player B when player A left, got %+v", stopped[countBeforeExit:])
	}

	// Player C enters cellar afterwards -> must NOT receive any additional AttackStopped for player A.
	afterExitCount := len(stopped)
	chC := makeTestCharacter(t, "LateEntrantC", 15)
	sidC := connectAndEnterStage(t, g, bus, rec, chC)
	enterCellarFromTownSquare(t, g, bus, sidC)
	g.step(0.05)

	for _, ev := range stopped[afterExitCount:] {
		if ev.TargetID == uuid.UUID(playerAID) {
			t.Fatalf("expected late entrant C not to receive stale AttackStopped for player A, got %+v", ev)
		}
	}
}

func TestPlayerAttributesAffectCombatInGameLoop(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	var executed []gameevents.AttackExecuted
	unsub := events.On(bus, func(e gameevents.AttackExecuted) {
		executed = append(executed, e)
	})
	defer unsub()

	chLow, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Baseline",
		character.CharacterAttributes{Vigor: 15, Might: 10, Quickness: 10, Acuity: 20, Resolve: 20},
	)
	if err != nil {
		t.Fatalf("NewCharacter chLow failed: %v", err)
	}
	chHigh, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Bruiser",
		character.CharacterAttributes{Vigor: 10, Might: 25, Quickness: 20, Acuity: 10, Resolve: 10},
	)
	if err != nil {
		t.Fatalf("NewCharacter chHigh failed: %v", err)
	}

	sidLow := connectAndEnterStage(t, g, bus, rec, chLow)
	enterForestFromTownSquare(t, g, bus, sidLow)
	sidHigh := connectAndEnterStage(t, g, bus, rec, chHigh)
	enterForestFromTownSquare(t, g, bus, sidHigh)

	forest := g.findStageBySlug("forest")
	var wolfID stage.EntityID
	for id := range forest.ECS.Entities() {
		if ident, ok := stage.Get[stage.IdentityComponent](forest.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/wolf" {
			wolfID = id
			break
		}
	}
	if wolfID == uuid.Nil {
		t.Fatal("expected wolf in forest")
	}

	wolfTr, _ := stage.Get[stage.Transform](forest.ECS, wolfID)
	wolfOrigin, _ := stage.Get[stage.SpawnOriginComponent](forest.ECS, wolfID)
	wolfHealth, _ := stage.Get[stage.HealthComponent](forest.ECS, wolfID)
	wolfTr.Position = wolfOrigin.Position
	if mc, ok := stage.Get[stage.MovementComponent](forest.ECS, wolfID); ok {
		mc.Path = nil
		mc.NextWaypoint = 0
	}

	sessLow, _ := g.sessions.getBySession(sidLow)
	lowID := sessLow.player.EntityID
	lowTr, _ := stage.Get[stage.Transform](forest.ECS, lowID)
	lowTr.Position = stage.Vec3{X: wolfOrigin.Position.X - 1.5, Y: 0, Z: wolfOrigin.Position.Z}

	bus.Publish(gameevents.TargetAttackRequested{SessionID: sidLow, CorrelationID: "atk-low", TargetID: uuid.UUID(wolfID)})
	for i := 0; i < 10 && wolfHealth.Current == 50; i++ {
		g.step(0.05)
		wolfHealth, _ = stage.Get[stage.HealthComponent](forest.ECS, wolfID)
	}
	if wolfHealth.Current != 42 {
		t.Fatalf("expected Might 10 hit to reduce wolf HP from 50 to 42, got %d", wolfHealth.Current)
	}
	atkLow, ok := stage.Get[stage.AttackComponent](forest.ECS, lowID)
	if !ok || atkLow.Cooldown != 1500*time.Millisecond {
		t.Fatalf("expected Quickness 10 AttackComponent cooldown 1500ms, got %+v ok=%v", atkLow, ok)
	}

	// Cancel baseline player's attack and move them away before testing high-stat player.
	bus.Publish(gameevents.MoveRequested{SessionID: sidLow, CorrelationID: "mv-low-away", X: 20, Z: 38})
	lowTr.Position = stage.Vec3{X: 20, Y: 0, Z: 38}
	g.step(0.05)

	sessHigh, _ := g.sessions.getBySession(sidHigh)
	highID := sessHigh.player.EntityID
	highTr, _ := stage.Get[stage.Transform](forest.ECS, highID)
	wolfTr.Position = wolfOrigin.Position
	highTr.Position = stage.Vec3{X: wolfOrigin.Position.X + 1.5, Y: 0, Z: wolfOrigin.Position.Z}

	wolfHealth, _ = stage.Get[stage.HealthComponent](forest.ECS, wolfID)
	beforeHP := wolfHealth.Current
	bus.Publish(gameevents.TargetAttackRequested{SessionID: sidHigh, CorrelationID: "atk-high", TargetID: uuid.UUID(wolfID)})
	for i := 0; i < 10 && wolfHealth.Current == beforeHP; i++ {
		g.step(0.05)
		wolfHealth, _ = stage.Get[stage.HealthComponent](forest.ECS, wolfID)
	}
	if beforeHP-wolfHealth.Current != 9 {
		t.Fatalf("expected Might 25 hit to deal 9 damage (%d -> %d), got delta %d", beforeHP, beforeHP-9, beforeHP-wolfHealth.Current)
	}
	atkHigh, ok := stage.Get[stage.AttackComponent](forest.ECS, highID)
	wantHighCD := 1363636364 * time.Nanosecond
	if !ok || atkHigh.Cooldown != wantHighCD {
		t.Fatalf("expected Quickness 20 AttackComponent cooldown %v, got %+v ok=%v", wantHighCD, atkHigh, ok)
	}

	var sawLow, sawHigh bool
	for _, ev := range executed {
		if ev.AttackerID == uuid.UUID(lowID) && ev.TargetID == uuid.UUID(wolfID) && ev.Damage == 8 {
			sawLow = true
		}
		if ev.AttackerID == uuid.UUID(highID) && ev.TargetID == uuid.UUID(wolfID) && ev.Damage == 9 {
			sawHigh = true
		}
	}
	if !sawLow || !sawHigh {
		t.Fatalf("expected AttackExecuted damages 8 and 9 (sawLow=%v sawHigh=%v), events=%+v", sawLow, sawHigh, executed)
	}
}

func TestPlayerResourcesPrivateReplicationAndPublicHealth(t *testing.T) {
	g, bus, rec := newStartedTestGame(t)
	chA := makeTestCharacter(t, "Alice", 15) // Health 125, Stamina 110
	chB, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Bob",
		character.CharacterAttributes{Vigor: 25, Might: 15, Quickness: 15, Acuity: 10, Resolve: 10},
	) // Health 175, Stamina 130
	if err != nil {
		t.Fatalf("NewCharacter Bob failed: %v", err)
	}

	sidA := connectAndEnterStage(t, g, bus, rec, chA)
	sidB := connectAndEnterStage(t, g, bus, rec, chB)

	sessA, _ := g.sessions.getBySession(sidA)
	sessB, _ := g.sessions.getBySession(sidB)
	idA := sessA.player.EntityID
	idB := sessB.player.EntityID

	// Each session receives only its own reliable PlayerResourcesUpdated on join.
	var sawAOnJoin, sawBOnJoin bool
	for _, ev := range rec.resources {
		switch ev.SessionID {
		case sidA:
			if ev.EntityID != uuid.UUID(idA) {
				t.Fatalf("sidA received another player's resources: %+v", ev)
			}
			if !ev.Reliable || ev.Stamina == nil || ev.Stamina.Current != 110 || ev.Stamina.Maximum != 110 {
				t.Fatalf("unexpected sidA join resources: %+v", ev)
			}
			sawAOnJoin = true
		case sidB:
			if ev.EntityID != uuid.UUID(idB) {
				t.Fatalf("sidB received another player's resources: %+v", ev)
			}
			if !ev.Reliable || ev.Stamina == nil || ev.Stamina.Current != 130 || ev.Stamina.Maximum != 130 {
				t.Fatalf("unexpected sidB join resources: %+v", ev)
			}
			sawBOnJoin = true
		}
	}
	if !sawAOnJoin || !sawBOnJoin {
		t.Fatalf("expected both players to receive join resources (A=%v B=%v)", sawAOnJoin, sawBOnJoin)
	}

	// Both players' public Health is present in snapshots and PlayerJoinedStage (visible to others).
	snapB, ok := latestStageSnapshot(rec.snapshots, sessB.stageID, true)
	if !ok {
		t.Fatal("expected initial snapshot for Bob")
	}
	viewAInSnapB, ok := findSnapshotEntity(snapB, uuid.UUID(idA))
	if !ok || viewAInSnapB.Health == nil || viewAInSnapB.Health.Current != 125 || viewAInSnapB.Health.Maximum != 125 {
		t.Fatalf("expected Alice health 125/125 in Bob's snapshot, got %+v ok=%v", viewAInSnapB, ok)
	}
	if len(rec.joined) == 0 || rec.joined[0].Entity.Health == nil || rec.joined[0].Entity.Health.Current != 175 || rec.joined[0].Entity.Health.Maximum != 175 {
		t.Fatalf("expected Bob health 175/175 in PlayerJoinedStage, got %+v", rec.joined)
	}

	// Runtime stamina change (with regen pause delay) emits an unreliable private update only to the owner, without duplicates.
	town := g.findStageBySlug("town_square")
	beforeMutCount := len(rec.resources)
	scA, _ := stage.Get[stage.StaminaComponent](town.ECS, idA)
	scA.Current = 80
	scA.RegenResumeAt = time.Now().Add(time.Second)
	g.step(0.05)

	afterFirstStep := rec.resources[beforeMutCount:]
	if len(afterFirstStep) != 1 || afterFirstStep[0].SessionID != sidA || afterFirstStep[0].Reliable ||
		afterFirstStep[0].Stamina == nil || afterFirstStep[0].Stamina.Current != 80 || afterFirstStep[0].Stamina.Maximum != 110 {
		t.Fatalf("expected single owner-only stamina update 80/110 for sidA, got %+v", afterFirstStep)
	}

	// No change on next tick -> no duplicate PlayerResourcesUpdated emitted.
	beforeIdleStep := len(rec.resources)
	g.step(0.05)
	if len(rec.resources) != beforeIdleStep {
		t.Fatalf("expected no duplicate PlayerResourcesUpdated when stamina unchanged, got %+v", rec.resources[beforeIdleStep:])
	}

	// Transition Alice to inn and respawn in same stage -> reliable PlayerResourcesUpdated restores 110/110.
	inn := g.findStageBySlug("inn")
	innDoorID := uuid.MustParse("11111111-0000-4000-8000-000000000003")
	walkAndTransitionStage(t, g, bus, sidA, innDoorID, 26, 16, 40, inn.ID)

	innPlayerID := sessA.player.EntityID
	innStam, _ := stage.Get[stage.StaminaComponent](inn.ECS, innPlayerID)
	innStam.Current = 25
	beforeRespawnCount := len(rec.resources)
	g.events.Emit(stage.DamageEvent{StageID: inn.ID, Target: innPlayerID, RawAmount: 200})
	g.step(0.05)

	deathCmp, ok := stage.Get[stage.DeathComponent](inn.ECS, innPlayerID)
	if !ok {
		t.Fatal("expected DeathComponent after lethal damage in inn")
	}
	deathCmp.RespawnAt = time.Now().Add(-time.Second)
	g.step(0.05)

	var sawRespawnRes bool
	for _, ev := range rec.resources[beforeRespawnCount:] {
		if ev.SessionID == sidA && ev.Reliable && ev.EntityID == uuid.UUID(innPlayerID) &&
			ev.Stamina != nil && ev.Stamina.Current == 110 && ev.Stamina.Maximum == 110 {
			sawRespawnRes = true
		}
		if ev.SessionID == sidB && ev.EntityID == uuid.UUID(innPlayerID) {
			t.Fatalf("expected Bob never to receive Alice's respawn resources, got %+v", ev)
		}
	}
	if !sawRespawnRes {
		t.Fatalf("expected reliable PlayerResourcesUpdated restoring 110/110 on same-stage respawn, got %+v", rec.resources[beforeRespawnCount:])
	}
}

func TestWorldItemsAppearInStageSnapshot(t *testing.T) {
	bus := events.NewBus()
	rec, unsub := newRecorder(bus)
	g := New(Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "outfitter",
		Logger:       logger.Nop(),
	}, bus)
	if err := g.Start(context.Background()); err != nil {
		t.Fatalf("Game.Start failed: %v", err)
	}
	t.Cleanup(func() {
		_ = g.Stop(context.Background())
		unsub()
		bus.Close()
	})
	if g.items == nil {
		t.Fatal("expected Game.items catalog to be loaded")
	}

	ch := makeTestCharacter(t, "Shopper", 15)
	_ = connectAndEnterStage(t, g, bus, rec, ch)

	outfitter := g.findStageBySlug("outfitter")
	if outfitter == nil {
		t.Fatal("expected outfitter stage loaded")
	}
	snap, ok := latestStageSnapshot(rec.snapshots, outfitter.ID, true)
	if !ok {
		t.Fatal("expected initial snapshot for outfitter")
	}

	daggerID := uuid.MustParse("55555555-0000-4000-8000-000000000007")
	daggerView, ok := findSnapshotEntity(snap, daggerID)
	if !ok {
		t.Fatalf("expected dagger item entity %s in snapshot", daggerID)
	}
	if daggerView.Kind != string(stage.EntityItem) ||
		daggerView.ItemID != "/weapons/rusty_dagger" ||
		daggerView.Quantity != 1 ||
		daggerView.Name != "Rusty Dagger" {
		t.Fatalf("unexpected dagger EntityView: %+v", daggerView)
	}
	if daggerView.Interactable == nil || daggerView.Interactable.Action != gameevents.InteractionItemPickup {
		t.Fatalf("expected dagger Interactable with InteractionItemPickup, got %+v", daggerView.Interactable)
	}

	capID := uuid.MustParse("55555555-0000-4000-8000-000000000008")
	capView, ok := findSnapshotEntity(snap, capID)
	if !ok {
		t.Fatalf("expected cap item entity %s in snapshot", capID)
	}
	if capView.Kind != string(stage.EntityItem) ||
		capView.ItemID != "/armor/leather_cap" ||
		capView.Quantity != 1 ||
		capView.Name != "Leather Cap" {
		t.Fatalf("unexpected cap EntityView: %+v", capView)
	}
	if capView.Interactable != nil {
		t.Fatalf("expected non-interactable display cap Interactable == nil, got %+v", capView.Interactable)
	}
}

func TestItemInventoryEquipmentLootMerchantSQLiteLoop(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "inventory_e2e.db")
	db, err := storage.Open(ctx, storage.Options{Driver: storage.DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("storage.Open failed: %v", err)
	}
	defer db.Close()

	accID := uuid.New()
	if err := db.Accounts().Create(ctx, auth.Account{
		ID:           auth.AccountID(accID),
		Username:     "inventoryhero",
		PasswordHash: "$2a$04$dummyhash0000000000000000000000000000000000000000000",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Accounts().Create failed: %v", err)
	}
	ch, err := character.NewCharacter(
		character.AccountID(accID),
		"InventoryHero",
		character.CharacterAttributes{Vigor: 15, Might: 20, Quickness: 15, Acuity: 10, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}
	if err := db.Characters().Create(ctx, ch); err != nil {
		t.Fatalf("Characters().Create failed: %v", err)
	}
	if err := db.CharacterItems().SaveCharacterState(ctx, ch.ID, []character.ItemRecord{
		{
			Container:    character.ContainerInventory,
			Slot:         "5",
			DefinitionID: string(item.GoldCoinDefinitionID),
			Quantity:     50,
		},
	}); err != nil {
		t.Fatalf("seed Gold Coins failed: %v", err)
	}

	bus := events.NewBus()
	rec, unsub := newRecorder(bus)
	g := New(Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "inn_cellar",
		ItemStore:    db.CharacterItems(),
		Logger:       logger.Nop(),
	}, bus)
	if err := g.Start(ctx); err != nil {
		t.Fatalf("Game.Start failed: %v", err)
	}

	// Deterministic 100% loot drops for test reliability.
	g.lootSys.RandFloat = func() float64 { return 0.0 }
	g.lootSys.RandIntN = func(int) int { return 0 }

	sid := connectAndEnterStage(t, g, bus, rec, ch)
	sess, _ := g.sessions.getBySession(sid)
	cellar := g.findStageBySlug("inn_cellar")

	// Find a living rat, kill it, locate its spawned loot bag, open it, and take rat_tail.
	var ratID stage.EntityID
	for id := range cellar.ECS.Entities() {
		if ident, ok := stage.Get[stage.IdentityComponent](cellar.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/rat" {
			ratID = id
			break
		}
	}
	if ratID == uuid.Nil {
		t.Fatal("expected cellar rat")
	}
	ratTr, _ := stage.Get[stage.Transform](cellar.ECS, ratID)
	stage.Set(cellar.ECS, sess.player.EntityID, stage.NewTransform(ratTr.Position))

	g.events.Emit(stage.DamageEvent{StageID: cellar.ID, Target: ratID, Source: sess.player.EntityID, RawAmount: 50, FromAttack: true})
	g.step(0.05)

	var lootBagID stage.EntityID
	for id := range cellar.ECS.Entities() {
		if ident, ok := stage.Get[stage.IdentityComponent](cellar.ECS, id); ok && ident.ArchetypeID == stage.ArchetypeLootBag {
			lootBagID = id
			break
		}
	}
	if lootBagID == uuid.Nil {
		t.Fatal("expected loot bag spawned near defeated rat")
	}

	bus.Publish(gameevents.ContainerOpenRequested{SessionID: sid, CorrelationID: "open-bag", TargetID: lootBagID})
	g.step(0.05)
	if len(rec.containers) == 0 || rec.containers[len(rec.containers)-1].Action != gameevents.ContainerActionOpen || len(rec.containers[len(rec.containers)-1].Items) == 0 {
		t.Fatalf("expected container.open contents for loot bag, got %+v", rec.containers)
	}

	bus.Publish(gameevents.ContainerTakeRequested{SessionID: sid, CorrelationID: "take-tail", TargetID: lootBagID, Slot: 0})
	g.step(0.05)
	if rec.containers[len(rec.containers)-1].Action != gameevents.ContainerActionTake {
		t.Fatalf("expected container.take action on take response, got %+v", rec.containers[len(rec.containers)-1])
	}
	if cellar.ECS.HasEntity(lootBagID) {
		t.Fatal("expected loot bag despawned once empty")
	}

	// Open static Supply Crate (slot 1 has rusty_dagger) and take both rat_tail (merges!) and dagger.
	crateID := uuid.MustParse("33333333-0000-4000-8000-000000000006")
	crateTr, _ := stage.Get[stage.Transform](cellar.ECS, crateID)
	stage.Set(cellar.ECS, sess.player.EntityID, stage.NewTransform(crateTr.Position))
	bus.Publish(gameevents.ContainerOpenRequested{SessionID: sid, CorrelationID: "open-crate", TargetID: crateID})
	g.step(0.05)
	bus.Publish(gameevents.ContainerTakeRequested{SessionID: sid, CorrelationID: "take-crate-tail", TargetID: crateID, Slot: 0})
	g.step(0.05)
	bus.Publish(gameevents.ContainerTakeRequested{SessionID: sid, CorrelationID: "take-crate-dagger", TargetID: crateID, Slot: 0})
	g.step(0.05)

	// Player inventory now has slot 0 = 3x /materials/rat_tail, slot 1 = 1x stackable Rusty Dagger.
	inv, _ := stage.Get[stage.InventoryComponent](cellar.ECS, sess.player.EntityID)
	if inv.Slots[0].Quantity != 3 || inv.Slots[1].DefinitionID != "/weapons/rusty_dagger" || !inv.Slots[1].InstanceID.IsNil() || inv.Slots[1].Quantity != 1 {
		t.Fatalf("expected 3x rat_tail + stackable dagger in inventory, got slots %+v", inv.Slots[:2])
	}

	// Equip Rusty Dagger in slot 1 -> moves out of slot 1 into EquipmentComponent[main_hand].
	bus.Publish(gameevents.InventoryEquipRequested{SessionID: sid, CorrelationID: "equip-dagger", Slot: 1})
	g.step(0.05)
	eq, _ := stage.Get[stage.EquipmentComponent](cellar.ECS, sess.player.EntityID)
	if got, ok := eq.Get("/weapons/rusty_dagger"); ok {
		t.Fatalf("unexpected key %+v", got)
	}
	if eqDagger, ok := eq.Get("main_hand"); !ok || eqDagger.DefinitionID != "/weapons/rusty_dagger" || !eqDagger.InstanceID.IsNil() || eqDagger.Quantity != 1 {
		t.Fatalf("expected stackable dagger equipped in main_hand, got %+v ok=%v", eqDagger, ok)
	}

	// Simulate travel to Outfitter: place player directly into outfitter via stage transition event + StageLoaded.
	outfitter := g.findStageBySlug("outfitter")
	g.events.Emit(stage.StageTransitionEvent{
		FromStage:     cellar,
		CharacterID:   sess.player.ID,
		TargetID:      sess.player.EntityID,
		TargetStageID: outfitter.ID,
		TargetSpawn:   stage.DefaultSpawnPoint,
	})
	g.step(0.05)
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "load-outfitter", StageID: uuid.UUID(outfitter.ID)})
	g.step(0.05)

	// In Outfitter: pick up world Rusty Dagger -> slot 1 gets unique InstanceID != equipped dagger.
	worldDaggerID := uuid.MustParse("55555555-0000-4000-8000-000000000007")
	stage.Set(outfitter.ECS, sess.player.EntityID, stage.NewTransform(stage.Vec3{X: 8.8, Z: 7.6}))
	bus.Publish(gameevents.ItemPickupRequested{SessionID: sid, CorrelationID: "pickup-world-dagger", TargetID: worldDaggerID})
	g.step(0.05)

	// Walk to Shop Keeper at (10, 5): sell 3x rat_tail in slot 0 (+9 gold -> 59 gold) and buy Leather Cap (-15 gold -> 44 gold).
	shopkeeperID := uuid.MustParse("55555555-0000-4000-8000-000000000002")
	stage.Set(outfitter.ECS, sess.player.EntityID, stage.NewTransform(stage.Vec3{X: 10, Z: 6.5}))
	bus.Publish(gameevents.MerchantOpenRequested{SessionID: sid, CorrelationID: "open-shop", TargetID: shopkeeperID})
	g.step(0.05)
	if len(rec.merchants) == 0 || rec.merchants[len(rec.merchants)-1].Action != gameevents.MerchantActionOpen || len(rec.merchants[len(rec.merchants)-1].Offers) != 6 {
		t.Fatalf("expected merchant.open with 6 offers, got %+v", rec.merchants)
	}
	bus.Publish(gameevents.MerchantSellRequested{SessionID: sid, CorrelationID: "sell-tails", TargetID: shopkeeperID, Slot: 0, Quantity: 3})
	g.step(0.05)
	bus.Publish(gameevents.MerchantBuyRequested{SessionID: sid, CorrelationID: "buy-cap", TargetID: shopkeeperID, ItemID: "/armor/leather_cap", Quantity: 1})
	g.step(0.05)

	// Equip bought Leather Cap from slot 0 (freed after selling tails).
	bus.Publish(gameevents.InventoryEquipRequested{SessionID: sid, CorrelationID: "equip-cap", Slot: 0})
	g.step(0.05)

	outInv, _ := stage.Get[stage.InventoryComponent](outfitter.ECS, sess.player.EntityID)
	outEq, _ := stage.Get[stage.EquipmentComponent](outfitter.ECS, sess.player.EntityID)
	capEq, hasCap := outEq.Get("head")
	if !hasCap || outInv.TotalQuantity64(item.GoldCoinDefinitionID) != 44 || outInv.Slots[1].DefinitionID != "/weapons/rusty_dagger" {
		t.Fatalf("unexpected pre-restart state: gold=%d eqCap=%+v invSlot1=%+v", outInv.TotalQuantity64(item.GoldCoinDefinitionID), capEq, outInv.Slots[1])
	}

	// Shut down first Game instance (simulating server restart).
	_ = g.Stop(ctx)
	unsub()
	bus.Close()

	// Boot fresh Game against same SQLite DB -> reconnect player -> verify equipped weapon/armor, inventory, InstanceIDs, and gold survived!
	bus2 := events.NewBus()
	rec2, unsub2 := newRecorder(bus2)
	g2 := New(Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "outfitter",
		ItemStore:    db.CharacterItems(),
		Logger:       logger.Nop(),
	}, bus2)
	if err := g2.Start(ctx); err != nil {
		t.Fatalf("Game2.Start failed: %v", err)
	}
	defer func() {
		_ = g2.Stop(ctx)
		unsub2()
		bus2.Close()
	}()

	sid2 := connectAndEnterStage(t, g2, bus2, rec2, ch)
	if len(rec2.inventories) == 0 {
		t.Fatal("expected private PlayerInventoryUpdated emitted on login/stage load")
	}
	latestInv := rec2.inventories[len(rec2.inventories)-1]
	if latestInv.SessionID != sid2 || len(latestInv.Slots) != 2 || len(latestInv.Equipment) != 2 {
		t.Fatalf("unexpected restored PlayerInventoryUpdated after restart: %+v", latestInv)
	}
	var restoredCoins int32
	for _, slot := range latestInv.Slots {
		if slot.Item.DefinitionID == string(item.GoldCoinDefinitionID) && slot.Slot == 5 {
			restoredCoins = slot.Item.Quantity
		}
	}
	if restoredCoins != 44 {
		t.Fatalf("expected 44 Gold Coins in slot 5 after restart, got slots %+v", latestInv.Slots)
	}
	if latestInv.Equipment["main_hand"].DefinitionID != "/weapons/rusty_dagger" || latestInv.Equipment["main_hand"].InstanceID != "" {
		t.Fatalf("expected equipped stackable dagger preserved, got %+v", latestInv.Equipment["main_hand"])
	}
	if latestInv.Equipment["head"].DefinitionID != "/armor/leather_cap" || latestInv.Equipment["head"].InstanceID != "" {
		t.Fatalf("expected equipped stackable cap preserved, got %+v", latestInv.Equipment["head"])
	}
}

type failingItemStore struct {
	records []character.ItemRecord
	loadErr error
	saves   int
}

func (s *failingItemStore) LoadCharacterItems(_ context.Context, _ character.CharacterID) ([]character.ItemRecord, error) {
	if s.loadErr != nil {
		return nil, s.loadErr
	}
	out := make([]character.ItemRecord, len(s.records))
	copy(out, s.records)
	return out, nil
}

func (s *failingItemStore) SaveCharacterState(_ context.Context, _ character.CharacterID, _ []character.ItemRecord) error {
	s.saves++
	return nil
}

func TestHandleConnectRejectsSessionWhenItemLoadFails(t *testing.T) {
	cases := []struct {
		name  string
		store *failingItemStore
	}{
		{
			name:  "store load error",
			store: &failingItemStore{loadErr: errors.New("db unavailable")},
		},
		{
			name: "corrupted persisted item definition",
			store: &failingItemStore{
				records: []character.ItemRecord{
					{
						Container:    character.ContainerInventory,
						Slot:         "0",
						DefinitionID: "/does/not/exist",
						Quantity:     1,
					},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bus := events.NewBus()
			rec, unsub := newRecorder(bus)
			g := New(Options{
				TickRateHz:   20,
				DataDir:      "../../../data",
				DefaultStage: "town_square",
				ItemStore:    tc.store,
				Logger:       logger.Nop(),
			}, bus)
			if err := g.Start(context.Background()); err != nil {
				t.Fatalf("Game.Start failed: %v", err)
			}
			defer func() {
				_ = g.Stop(context.Background())
				unsub()
				bus.Close()
			}()

			ch := makeTestCharacter(t, "BrokenInventory", 15)
			sid := netevents.NewSessionID()
			bus.Publish(netevents.SessionConnected{
				SessionID: sid,
				AccountID: uuid.UUID(ch.OwnerID),
				Character: ch,
			})
			g.step(0.05)

			rec.mu.Lock()
			rejects := append([]gameevents.SessionRejected(nil), rec.sessionRejects...)
			stageLoads := append([]gameevents.StageLoadAssigned(nil), rec.stageLoads...)
			rec.mu.Unlock()

			if len(rejects) != 1 || rejects[0].SessionID != sid || rejects[0].Code != gameevents.RejectionInternal {
				t.Fatalf("expected 1 internal SessionRejected for %s, got %+v", sid, rejects)
			}
			if len(stageLoads) != 0 {
				t.Fatalf("expected no StageLoadAssigned when item load fails, got %+v", stageLoads)
			}
			if _, ok := g.sessions.getBySession(sid); ok {
				t.Fatal("expected rejected session not to be registered by session ID")
			}
			if _, ok := g.sessions.getByPlayer(ch.ID); ok {
				t.Fatal("expected rejected character not to be registered in session registry")
			}

			// Subsequent StageLoadedRequested and SessionDisconnected must not spawn or overwrite persistence.
			bus.Publish(gameevents.StageLoadedRequested{
				SessionID: sid,
				StageID:   uuid.UUID(g.defaultStageID),
			})
			bus.Publish(netevents.SessionDisconnected{
				SessionID: sid,
				AccountID: uuid.UUID(ch.OwnerID),
			})
			g.step(0.05)

			if tc.store.saves != 0 {
				t.Fatalf("expected 0 SaveCharacterState calls for rejected session, got %d", tc.store.saves)
			}
		})
	}
}

func TestInnkeeperConsumablesBuyUseCooldownAndPersistence(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "consumables-e2e.db")
	db, err := storage.Open(ctx, storage.Options{Driver: storage.DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("Open sqlite failed: %v", err)
	}
	defer db.Close()

	accID := uuid.New()
	if err := db.Accounts().Create(ctx, auth.Account{
		ID:           auth.AccountID(accID),
		Username:     "inn_hero",
		PasswordHash: "$2a$04$dummyhash0000000000000000000000000000000000000000000",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Accounts().Create failed: %v", err)
	}
	ch, err := character.NewCharacter(
		character.AccountID(accID),
		"InnPatron",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}
	if err := db.Characters().Create(ctx, ch); err != nil {
		t.Fatalf("Characters().Create failed: %v", err)
	}
	if err := db.CharacterItems().SaveCharacterState(ctx, ch.ID, []character.ItemRecord{
		{
			Container:    character.ContainerInventory,
			Slot:         "0",
			DefinitionID: string(item.GoldCoinDefinitionID),
			Quantity:     30,
		},
	}); err != nil {
		t.Fatalf("seed Gold Coins failed: %v", err)
	}

	bus := events.NewBus()
	rec, unsub := newRecorder(bus)
	g := New(Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "inn",
		ItemStore:    db.CharacterItems(),
		Logger:       logger.Nop(),
	}, bus)
	if err := g.Start(ctx); err != nil {
		t.Fatalf("Game.Start failed: %v", err)
	}
	now := time.Unix(5000, 0).UTC()
	g.consumableSys.Now = func() time.Time { return now }

	sid := connectAndEnterStage(t, g, bus, rec, ch)
	sess, _ := g.sessions.getBySession(sid)
	inn := g.findStageBySlug("inn")

	innkeeperID := uuid.MustParse("22222222-0000-4000-8000-000000000002")
	stage.Set(inn.ECS, sess.player.EntityID, stage.NewTransform(stage.Vec3{X: 10, Z: 7.5}))

	bus.Publish(gameevents.MerchantOpenRequested{SessionID: sid, CorrelationID: "open-inn", TargetID: innkeeperID})
	g.step(0.05)
	if len(rec.merchants) == 0 || len(rec.merchants[len(rec.merchants)-1].Offers) != 3 {
		t.Fatalf("expected 3 Innkeeper consumable offers, got %+v", rec.merchants)
	}

	// Buy 2 Minor Healing Potions (24g -> 6g remaining in slot 0, 2 potions in slot 1).
	bus.Publish(gameevents.MerchantBuyRequested{
		SessionID:     sid,
		CorrelationID: "buy-potions",
		TargetID:      innkeeperID,
		ItemID:        "/consumables/minor_healing_potion",
		Quantity:      2,
	})
	g.step(0.05)

	inv, _ := stage.Get[stage.InventoryComponent](inn.ECS, sess.player.EntityID)
	if inv.Slots[1].DefinitionID != "/consumables/minor_healing_potion" || inv.Slots[1].Quantity != 2 || inv.TotalQuantity64(item.GoldCoinDefinitionID) != 6 {
		t.Fatalf("unexpected inventory after buying potions: %+v", inv.Slots[:2])
	}

	// Using at full HP rejects cleanly without consuming a potion.
	beforeRej := len(rec.rejected)
	bus.Publish(gameevents.InventoryUseRequested{SessionID: sid, CorrelationID: "use-full", Slot: 1})
	g.step(0.05)
	if len(rec.rejected) != beforeRej+1 || inv.Slots[1].Quantity != 2 {
		t.Fatalf("expected rejection at full HP without consuming potion, rejected=%+v qty=%d", rec.rejected, inv.Slots[1].Quantity)
	}

	// Apply 50 damage -> use 1 potion -> heals +35 HP, consumes 1 potion, sets 5s cooldown.
	health, _ := stage.Get[stage.HealthComponent](inn.ECS, sess.player.EntityID)
	startHP := health.Current - 50
	health.Current = startHP
	sess.player.Health = *health

	bus.Publish(gameevents.InventoryUseRequested{SessionID: sid, CorrelationID: "use-heal", Slot: 1})
	g.step(0.05)

	if len(rec.consumableUses) != 1 || rec.consumableUses[0].HealthRestored != 35 || rec.consumableUses[0].CooldownMs != 5000 {
		t.Fatalf("unexpected consumable use response: %+v", rec.consumableUses)
	}
	if health.Current != startHP+35 || inv.Slots[1].Quantity != 1 {
		t.Fatalf("expected HP=%d and 1 potion left, got HP=%d qty=%d", startHP+35, health.Current, inv.Slots[1].Quantity)
	}

	// Immediate second use hits shared consumable cooldown.
	beforeCDRej := len(rec.rejected)
	bus.Publish(gameevents.InventoryUseRequested{SessionID: sid, CorrelationID: "use-cd", Slot: 1})
	g.step(0.05)
	if len(rec.rejected) != beforeCDRej+1 || inv.Slots[1].Quantity != 1 {
		t.Fatalf("expected cooldown rejection without consuming 2nd potion, rejected=%+v qty=%d", rec.rejected, inv.Slots[1].Quantity)
	}

	// Reboot Game against same SQLite DB -> verify remaining 1 potion & 6 gold coins persisted.
	_ = g.Stop(ctx)
	unsub()
	bus.Close()

	bus2 := events.NewBus()
	rec2, unsub2 := newRecorder(bus2)
	g2 := New(Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "inn",
		ItemStore:    db.CharacterItems(),
		Logger:       logger.Nop(),
	}, bus2)
	if err := g2.Start(ctx); err != nil {
		t.Fatalf("Game2.Start failed: %v", err)
	}
	defer func() {
		_ = g2.Stop(ctx)
		unsub2()
		bus2.Close()
	}()

	connectAndEnterStage(t, g2, bus2, rec2, ch)
	if len(rec2.inventories) == 0 {
		t.Fatal("expected restored PlayerInventoryUpdated after restart")
	}
	restored := rec2.inventories[len(rec2.inventories)-1]
	var restoredPotions int32
	for _, s := range restored.Slots {
		if s.Item.DefinitionID == "/consumables/minor_healing_potion" {
			restoredPotions += s.Item.Quantity
		}
	}
	if restoredPotions != 1 {
		t.Fatalf("expected 1 potion persisted across restart, got slots %+v", restored.Slots)
	}
}

func TestInventoryDropGathersNearbySplitsFarAndReLoots(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "drop-e2e.db")
	db, err := storage.Open(ctx, storage.Options{Driver: storage.DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("Open sqlite failed: %v", err)
	}
	defer db.Close()

	accID := uuid.New()
	if err := db.Accounts().Create(ctx, auth.Account{
		ID:           auth.AccountID(accID),
		Username:     "drop_hero",
		PasswordHash: "$2a$04$dummyhash0000000000000000000000000000000000000000000",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Accounts().Create failed: %v", err)
	}
	ch := makeTestCharacter(t, "DropHero", 15)
	ch.OwnerID = character.AccountID(accID)
	if err := db.Characters().Create(ctx, ch); err != nil {
		t.Fatalf("Characters().Create failed: %v", err)
	}
	if err := db.CharacterItems().SaveCharacterState(ctx, ch.ID, []character.ItemRecord{
		{
			Container:    character.ContainerInventory,
			Slot:         "0",
			DefinitionID: "/weapons/rusty_dagger",
			Quantity:     1,
		},
		{
			Container:    character.ContainerInventory,
			Slot:         "1",
			DefinitionID: string(item.GoldCoinDefinitionID),
			Quantity:     20,
		},
	}); err != nil {
		t.Fatalf("SaveCharacterState failed: %v", err)
	}

	bus := events.NewBus()
	rec, unsub := newRecorder(bus)
	g := New(Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "town_square",
		ItemStore:    db.CharacterItems(),
		Logger:       logger.Nop(),
	}, bus)
	if err := g.Start(ctx); err != nil {
		t.Fatalf("Game.Start failed: %v", err)
	}
	defer func() {
		_ = g.Stop(ctx)
		unsub()
		bus.Close()
	}()

	sid := connectAndEnterStage(t, g, bus, rec, ch)
	sess, _ := g.sessions.getBySession(sid)
	town := g.findStageBySlug("town_square")

	// Drop dagger (slot 0) and 5 coins (slot 1) at (20, 20) -> gathers into 1 bag.
	bus.Publish(gameevents.InventoryDropRequested{SessionID: sid, CorrelationID: "drop-1", Slot: 0})
	bus.Publish(gameevents.InventoryDropRequested{SessionID: sid, CorrelationID: "drop-2", Slot: 1, Quantity: 5})
	g.step(0.05)

	if len(rec.drops) != 2 || rec.drops[0].BagID == uuid.Nil || rec.drops[0].BagID != rec.drops[1].BagID {
		t.Fatalf("expected 2 drops gathered in same Loot Bag, got %+v", rec.drops)
	}
	bag1ID := rec.drops[0].BagID

	// Move across square to (30, 30) and drop remaining 15 coins -> distinct 2nd bag.
	stage.Set(town.ECS, sess.player.EntityID, stage.NewTransform(stage.Vec3{X: 30, Z: 30}))
	bus.Publish(gameevents.InventoryDropRequested{SessionID: sid, CorrelationID: "drop-3", Slot: 1})
	g.step(0.05)

	if len(rec.drops) != 3 || rec.drops[2].BagID == uuid.Nil || rec.drops[2].BagID == bag1ID {
		t.Fatalf("expected 3rd drop at far location to spawn new bag, got %+v", rec.drops)
	}

	// Walk back to bag 1 and re-loot dagger -> persists cleanly as stackable equipment.
	stage.Set(town.ECS, sess.player.EntityID, stage.NewTransform(stage.Vec3{X: 20, Z: 20}))
	bus.Publish(gameevents.ContainerOpenRequested{SessionID: sid, CorrelationID: "open-drop-bag", TargetID: bag1ID})
	bus.Publish(gameevents.ContainerTakeRequested{SessionID: sid, CorrelationID: "take-dagger", TargetID: bag1ID, Slot: 0})
	g.step(0.05)

	inv, _ := stage.Get[stage.InventoryComponent](town.ECS, sess.player.EntityID)
	if inv.TotalQuantity("/weapons/rusty_dagger") != 1 {
		t.Fatalf("expected re-looted dagger in inventory, got %+v", inv.Slots)
	}
	persisted, err := db.CharacterItems().LoadCharacterItems(ctx, ch.ID)
	if err != nil || len(persisted) != 1 || persisted[0].DefinitionID != "/weapons/rusty_dagger" || persisted[0].InstanceID != "" {
		t.Fatalf("expected only re-looted stackable dagger persisted in SQLite, got %+v err=%v", persisted, err)
	}
}
