package game

import (
	"context"
	"errors"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/google/uuid"
	"slices"
	"testing"
	"time"
)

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
	g.sys.damage.RespawnStageID = town.ID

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
	death, ok := ecs.Get[stage.DeathComponent](town.ECS, origEntityID)
	if !ok {
		t.Fatal("expected DeathComponent on dead player")
	}
	death.RespawnAt = time.Now().Add(-time.Second)
	ecs.Set(town.ECS, origEntityID, *death)

	loadsBefore := len(rec.stageLoads)
	g.step(0.05)

	if len(rec.stageLoads) != loadsBefore {
		t.Fatalf("same-stage respawn must NOT emit StageLoadAssigned")
	}
	if sess.state != sessionStateStageLoaded || sess.player.EntityID != origEntityID {
		t.Fatalf("expected preserved entity ID %s and StageLoaded state, got %s state=%d", origEntityID, sess.player.EntityID, sess.state)
	}
	if ecs.Has[stage.DeathComponent](town.ECS, origEntityID) {
		t.Fatal("expected DeathComponent removed after same-stage respawn")
	}
	hc, _ := ecs.Get[stage.HealthComponent](town.ECS, origEntityID)
	if hc.Current != 125 || hc.Maximum != 125 || sess.player.Health.Current != 125 || sess.player.Health.Maximum != 125 {
		t.Fatalf("expected full health 125/125 in ECS and Player, got ecs=%+v player=%+v", hc, sess.player.Health)
	}
	mc, _ := ecs.Get[stage.MovementComponent](town.ECS, origEntityID)
	if len(mc.Path) != 0 {
		t.Fatalf("expected movement path reset on respawn, got %+v", mc)
	}
	tr, _ := ecs.Get[spatial.Transform](town.ECS, origEntityID)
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

	death, ok := ecs.Get[stage.DeathComponent](town.ECS, oldEntityID)
	if !ok {
		t.Fatal("expected DeathComponent after lethal damage")
	}
	death.RespawnAt = time.Now().Add(-time.Second)
	ecs.Set(town.ECS, oldEntityID, *death)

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
	hc, ok := ecs.Get[stage.HealthComponent](inn.ECS, sess.player.EntityID)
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

	hc, _ := ecs.Get[stage.HealthComponent](town.ECS, sess.player.EntityID)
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
	g.sys.damage.RespawnStageID = town.ID

	ch := makeTestCharacter(t, "Aldric", 15)
	sid := connectAndEnterStage(t, g, bus, rec, ch)
	sess, _ := g.sessions.getBySession(sid)
	eid := sess.player.EntityID

	g.events.Emit(stage.DamageEvent{StageID: town.ID, Target: eid, RawAmount: 200})
	g.step(0.05)

	// Configure an invalid spawn point so respawn fails cleanly.
	death, _ := ecs.Get[stage.DeathComponent](town.ECS, eid)
	death.RespawnAt = time.Now().Add(-time.Second)
	death.SpawnPoint = "missing_spawn"
	ecs.Set(town.ECS, eid, *death)

	g.step(0.05)

	if len(rec.respawned) != 0 {
		t.Fatalf("failed respawn must NOT publish PlayerRespawned, got %+v", rec.respawned)
	}
	deathAfterFail, ok := ecs.Get[stage.DeathComponent](town.ECS, eid)
	if !ok {
		t.Fatal("expected DeathComponent retained after failed respawn")
	}
	if deathAfterFail.RespawnRequested {
		t.Fatal("expected RespawnRequested reset to false after failed respawn so retry can succeed")
	}

	// Repair spawn point and verify retry succeeds.
	deathAfterFail.SpawnPoint = stage.DefaultSpawnPoint
	ecs.Set(town.ECS, eid, *deathAfterFail)
	g.step(0.05)

	if len(rec.respawned) != 1 {
		t.Fatalf("expected retry respawn to publish PlayerRespawned, got %+v", rec.respawned)
	}
	if ecs.Has[stage.DeathComponent](town.ECS, eid) {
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
