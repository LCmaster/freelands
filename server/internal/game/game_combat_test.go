package game

import (
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/google/uuid"
	"math"
	"testing"
	"time"
)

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
	playerTr, _ := ecs.Get[spatial.Transform](cellar.ECS, playerID)

	// Find a spawned rat and place it 3.0 units from the player (within player range 3.5, outside rat range 2.5).
	var ratID ecs.EntityID
	for id := range cellar.ECS.Entities() {
		if ident, ok := ecs.Get[stage.IdentityComponent](cellar.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/rat" {
			ratID = id
			break
		}
	}
	if ratID == uuid.Nil {
		t.Fatal("expected spawned rat in inn_cellar")
	}
	ratTr, _ := ecs.Get[spatial.Transform](cellar.ECS, ratID)
	ratTr.Position = spatial.Vec3{X: playerTr.Position.X + 3.0, Y: playerTr.Position.Y, Z: playerTr.Position.Z}

	bus.Publish(gameevents.TargetAttackRequested{
		SessionID:     sid,
		CorrelationID: "atk-rat",
		TargetID:      uuid.UUID(ratID),
	})
	ratHealth, _ := ecs.Get[stage.HealthComponent](cellar.ECS, ratID)
	// Player starts 3.0 units away (within 3.5 interact range, outside 2.5 attack range) and closes in to land the hit.
	for i := 0; i < 15 && ratHealth.Current == 15; i++ {
		g.step(0.05)
	}
	if ratHealth.Current != 7 {
		t.Fatalf("expected rat HP reduced from 15 to 7, got %d", ratHealth.Current)
	}
	ratState, _ := ecs.Get[stage.AIStateComponent](cellar.ECS, ratID)
	if ratState.State != stage.AIStateCombat {
		t.Fatalf("expected rat to enter combat state after taking damage, got %q", ratState.State)
	}
	ratTarget, ok := ecs.Get[stage.TargetComponent](cellar.ECS, ratID)
	if !ok || ratTarget.TargetID != playerID {
		t.Fatalf("expected rat to target player %s, got %+v", playerID, ratTarget)
	}

	// Step until rat closes into 2.5 range, then advance past its 1s windup so it counter-hits.
	for i := 0; i < 10; i++ {
		g.step(0.05)
	}
	ecs.Set(cellar.ECS, ratID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-2 * time.Second)})
	g.step(0.05)

	playerHealth, _ := ecs.Get[stage.HealthComponent](cellar.ECS, playerID)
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
	playerTr, _ := ecs.Get[spatial.Transform](forest.ECS, playerID)
	playerTr.Position = spatial.Vec3{X: 20, Y: 0, Z: 20}

	var rabbitID ecs.EntityID
	for id := range forest.ECS.Entities() {
		if ident, ok := ecs.Get[stage.IdentityComponent](forest.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/rabbit" {
			rabbitID = id
			break
		}
	}
	if rabbitID == uuid.Nil {
		t.Fatal("expected spawned rabbit in town_skirt_forest")
	}
	rabbitTr, _ := ecs.Get[spatial.Transform](forest.ECS, rabbitID)
	rabbitTr.Position = spatial.Vec3{X: 22, Y: 0, Z: 20}
	if rabbitMove, ok := ecs.Get[stage.MovementComponent](forest.ECS, rabbitID); ok {
		rabbitMove.Path = nil
		rabbitMove.NextWaypoint = 0
	}

	bus.Publish(gameevents.TargetAttackRequested{
		SessionID:     sid,
		CorrelationID: "atk-rabbit",
		TargetID:      uuid.UUID(rabbitID),
	})
	rabbitHealth, _ := ecs.Get[stage.HealthComponent](forest.ECS, rabbitID)
	for i := 0; i < 10 && rabbitHealth.Current == 20; i++ {
		g.step(0.05)
	}
	if rabbitHealth.Current != 12 {
		t.Fatalf("expected rabbit HP reduced from 20 to 12, got %d", rabbitHealth.Current)
	}

	rabbitState, _ := ecs.Get[stage.AIStateComponent](forest.ECS, rabbitID)
	if rabbitState.State != stage.AIStateFlee {
		t.Fatalf("expected rabbit AIState=flee after taking damage, got %q", rabbitState.State)
	}
	if ecs.Has[stage.AttackComponent](forest.ECS, rabbitID) {
		t.Fatal("expected fleeing rabbit not to gain AttackComponent")
	}
	rabbitMove, _ := ecs.Get[stage.MovementComponent](forest.ECS, rabbitID)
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
	var wolfID ecs.EntityID
	for id := range forest.ECS.Entities() {
		if ident, ok := ecs.Get[stage.IdentityComponent](forest.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/wolf" {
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
	if ecs.Has[stage.AttackComponent](forest.ECS, wolfID) {
		t.Fatal("expected wolf not to aggro on player entering at forest spawn point")
	}

	// Move player to wolf's spawn origin (guaranteed within detection range 8 of any point in radius 5).
	wolfTr, _ := ecs.Get[spatial.Transform](forest.ECS, wolfID)
	wolfOrigin, _ := ecs.Get[stage.SpawnOriginComponent](forest.ECS, wolfID)
	bus.Publish(gameevents.MoveRequested{
		SessionID:     sid,
		CorrelationID: "mv-aggro",
		X:             wolfOrigin.Position.X,
		Z:             wolfOrigin.Position.Z,
	})
	for i := 0; i < 100 && !ecs.Has[stage.AttackComponent](forest.ECS, wolfID); i++ {
		g.step(0.05)
	}
	if !ecs.Has[stage.AttackComponent](forest.ECS, wolfID) {
		t.Fatal("expected wolf to aggro once player moved inside detection range")
	}
	wolfState, _ := ecs.Get[stage.AIStateComponent](forest.ECS, wolfID)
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
	ecs.Set(forest.ECS, wolfID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-1500 * time.Millisecond)})
	g.step(0.05)

	playerHealth, _ := ecs.Get[stage.HealthComponent](forest.ECS, playerID)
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
	for i := 0; i < 120 && ecs.Has[stage.AttackComponent](forest.ECS, wolfID); i++ {
		g.step(0.05)
	}
	if ecs.Has[stage.AttackComponent](forest.ECS, wolfID) {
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

	var wolfID ecs.EntityID
	for id := range forest.ECS.Entities() {
		if ident, ok := ecs.Get[stage.IdentityComponent](forest.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/wolf" {
			wolfID = id
			break
		}
	}
	if wolfID == uuid.Nil {
		t.Fatal("expected wolf in forest")
	}

	// Engage the wolf by moving to its spawn origin (guaranteed within detection range 8 of radius 5).
	wolfTr, _ := ecs.Get[spatial.Transform](forest.ECS, wolfID)
	wolfOrigin, _ := ecs.Get[stage.SpawnOriginComponent](forest.ECS, wolfID)
	bus.Publish(gameevents.MoveRequested{
		SessionID:     sid,
		CorrelationID: "mv-aggro",
		X:             wolfOrigin.Position.X,
		Z:             wolfOrigin.Position.Z,
	})
	for i := 0; i < 100 && !ecs.Has[stage.AttackComponent](forest.ECS, wolfID); i++ {
		g.step(0.05)
	}
	if !ecs.Has[stage.AttackComponent](forest.ECS, wolfID) {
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
	returnedTr, _ := ecs.Get[spatial.Transform](skirt.ECS, returnedPlayerID)
	if math.Abs(returnedTr.Position.X-20) > 1e-6 || math.Abs(returnedTr.Position.Z-2) > 1e-6 {
		t.Fatalf("expected player at forest_entrance spawn (20, 0, 2), got %+v", returnedTr.Position)
	}
	if ecs.Has[stage.AttackComponent](skirt.ECS, returnedPlayerID) || ecs.Has[stage.TargetComponent](skirt.ECS, returnedPlayerID) {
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
	if ecs.Has[stage.AttackComponent](forest.ECS, wolfID) || ecs.Has[stage.TargetComponent](forest.ECS, wolfID) {
		t.Fatal("expected wolf to have no stale combat components after player re-entered")
	}
	wolfState, _ := ecs.Get[stage.AIStateComponent](forest.ECS, wolfID)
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
	var wolfID ecs.EntityID
	for id := range forest.ECS.Entities() {
		if ident, ok := ecs.Get[stage.IdentityComponent](forest.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/wolf" {
			wolfID = id
			break
		}
	}
	if wolfID == uuid.Nil {
		t.Fatal("expected wolf in forest")
	}

	wolfTr, _ := ecs.Get[spatial.Transform](forest.ECS, wolfID)
	wolfOrigin, _ := ecs.Get[stage.SpawnOriginComponent](forest.ECS, wolfID)
	wolfState, _ := ecs.Get[stage.AIStateComponent](forest.ECS, wolfID)

	// Engage wolf and lure it south of SpawnOrigin so it is actively pursuing away from home.
	bus.Publish(gameevents.MoveRequested{SessionID: sidA, CorrelationID: "mv-aggro", X: wolfOrigin.Position.X, Z: wolfOrigin.Position.Z})
	for i := 0; i < 100 && !ecs.Has[stage.AttackComponent](forest.ECS, wolfID); i++ {
		g.step(0.05)
	}
	if !ecs.Has[stage.AttackComponent](forest.ECS, wolfID) {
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
	if ecs.Has[stage.AttackComponent](forest.ECS, wolfID) || ecs.Has[stage.TargetComponent](forest.ECS, wolfID) {
		t.Fatal("expected wolf AttackComponent and TargetComponent cleaned up immediately on empty stage departure")
	}
	if wolfState.State != stage.AIStateReturn {
		t.Fatalf("expected wolf to transition to AIStateReturn immediately, got %q", wolfState.State)
	}
	wolfMove, _ := ecs.Get[stage.MovementComponent](forest.ECS, wolfID)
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
	for i := 0; i < 100 && !ecs.Has[stage.AttackComponent](forest.ECS, wolfID); i++ {
		g.step(0.05)
	}
	targetCmp, ok := ecs.Get[stage.TargetComponent](forest.ECS, wolfID)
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

	var ratID ecs.EntityID
	for id := range cellar.ECS.Entities() {
		if ident, ok := ecs.Get[stage.IdentityComponent](cellar.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/rat" {
			ratID = id
			break
		}
	}
	if ratID == uuid.Nil {
		t.Fatal("expected rat in inn_cellar")
	}

	// Position rat near the cellar exit stairs (player is at (2.5, 10), exit door at (1, 10)).
	ratTr, _ := ecs.Get[spatial.Transform](cellar.ECS, ratID)
	ratTr.Position = spatial.Vec3{X: 5.5, Y: 0, Z: 10}
	if mc, ok := ecs.Get[stage.MovementComponent](cellar.ECS, ratID); ok {
		mc.Path = nil
		mc.NextWaypoint = 0
	}

	bus.Publish(gameevents.TargetAttackRequested{SessionID: sidA, CorrelationID: "atk-rat", TargetID: uuid.UUID(ratID)})
	ratHealth, _ := ecs.Get[stage.HealthComponent](cellar.ECS, ratID)
	for i := 0; i < 15 && ratHealth.Current == 15; i++ {
		g.step(0.05)
	}
	ratState, _ := ecs.Get[stage.AIStateComponent](cellar.ECS, ratID)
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
	if ecs.Has[stage.AttackComponent](cellar.ECS, ratID) || ecs.Has[stage.TargetComponent](cellar.ECS, ratID) {
		t.Fatal("expected rat AttackComponent and TargetComponent cleared when sole player left cellar")
	}
	if ratState.State != stage.AIStateIdle {
		t.Fatalf("expected rat AIStateIdle after player departure, got %q", ratState.State)
	}
	if mc, _ := ecs.Get[stage.MovementComponent](cellar.ECS, ratID); len(mc.Path) != 0 {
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
	ratHealth = ecs.Set(cellar.ECS, ratID, stage.HealthComponent{Current: ratHealth.Maximum, Maximum: ratHealth.Maximum})
	sessB, _ := g.sessions.getBySession(sidB)
	playerBID := sessB.player.EntityID
	ratTr.Position = spatial.Vec3{X: 4.5, Y: 0, Z: 10}
	bus.Publish(gameevents.TargetAttackRequested{SessionID: sidB, CorrelationID: "atk-rat-b", TargetID: uuid.UUID(ratID)})
	for i := 0; i < 15 && ratHealth.Current == ratHealth.Maximum; i++ {
		g.step(0.05)
	}
	if ratState.State != stage.AIStateCombat {
		t.Fatalf("expected rat to retaliate against player B, got %q", ratState.State)
	}
	ratTarget, ok := ecs.Get[stage.TargetComponent](cellar.ECS, ratID)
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

	var ratID ecs.EntityID
	for id := range cellar.ECS.Entities() {
		if ident, ok := ecs.Get[stage.IdentityComponent](cellar.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/rat" {
			ratID = id
			break
		}
	}
	ratTr, _ := ecs.Get[spatial.Transform](cellar.ECS, ratID)
	ratTr.Position = spatial.Vec3{X: 5.0, Y: 0, Z: 10}

	bus.Publish(gameevents.TargetAttackRequested{SessionID: sidA, CorrelationID: "atk-a", TargetID: uuid.UUID(ratID)})
	ratHealth, _ := ecs.Get[stage.HealthComponent](cellar.ECS, ratID)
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
	var wolfID ecs.EntityID
	for id := range forest.ECS.Entities() {
		if ident, ok := ecs.Get[stage.IdentityComponent](forest.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/wolf" {
			wolfID = id
			break
		}
	}
	if wolfID == uuid.Nil {
		t.Fatal("expected wolf in forest")
	}

	wolfTr, _ := ecs.Get[spatial.Transform](forest.ECS, wolfID)
	wolfOrigin, _ := ecs.Get[stage.SpawnOriginComponent](forest.ECS, wolfID)
	wolfHealth, _ := ecs.Get[stage.HealthComponent](forest.ECS, wolfID)
	wolfTr.Position = wolfOrigin.Position
	if mc, ok := ecs.Get[stage.MovementComponent](forest.ECS, wolfID); ok {
		mc.Path = nil
		mc.NextWaypoint = 0
	}

	sessLow, _ := g.sessions.getBySession(sidLow)
	lowID := sessLow.player.EntityID
	lowTr, _ := ecs.Get[spatial.Transform](forest.ECS, lowID)
	lowTr.Position = spatial.Vec3{X: wolfOrigin.Position.X - 1.5, Y: 0, Z: wolfOrigin.Position.Z}

	bus.Publish(gameevents.TargetAttackRequested{SessionID: sidLow, CorrelationID: "atk-low", TargetID: uuid.UUID(wolfID)})
	for i := 0; i < 10 && wolfHealth.Current == 50; i++ {
		g.step(0.05)
		wolfHealth, _ = ecs.Get[stage.HealthComponent](forest.ECS, wolfID)
	}
	if wolfHealth.Current != 42 {
		t.Fatalf("expected Might 10 hit to reduce wolf HP from 50 to 42, got %d", wolfHealth.Current)
	}
	atkLow, ok := ecs.Get[stage.AttackComponent](forest.ECS, lowID)
	if !ok || atkLow.Cooldown != 1500*time.Millisecond {
		t.Fatalf("expected Quickness 10 AttackComponent cooldown 1500ms, got %+v ok=%v", atkLow, ok)
	}

	// Cancel baseline player's attack and move them away before testing high-stat player.
	bus.Publish(gameevents.MoveRequested{SessionID: sidLow, CorrelationID: "mv-low-away", X: 20, Z: 38})
	lowTr.Position = spatial.Vec3{X: 20, Y: 0, Z: 38}
	g.step(0.05)

	sessHigh, _ := g.sessions.getBySession(sidHigh)
	highID := sessHigh.player.EntityID
	highTr, _ := ecs.Get[spatial.Transform](forest.ECS, highID)
	wolfTr.Position = wolfOrigin.Position
	highTr.Position = spatial.Vec3{X: wolfOrigin.Position.X + 1.5, Y: 0, Z: wolfOrigin.Position.Z}

	wolfHealth, _ = ecs.Get[stage.HealthComponent](forest.ECS, wolfID)
	beforeHP := wolfHealth.Current
	bus.Publish(gameevents.TargetAttackRequested{SessionID: sidHigh, CorrelationID: "atk-high", TargetID: uuid.UUID(wolfID)})
	for i := 0; i < 10 && wolfHealth.Current == beforeHP; i++ {
		g.step(0.05)
		wolfHealth, _ = ecs.Get[stage.HealthComponent](forest.ECS, wolfID)
	}
	if beforeHP-wolfHealth.Current != 9 {
		t.Fatalf("expected Might 25 hit to deal 9 damage (%d -> %d), got delta %d", beforeHP, beforeHP-9, beforeHP-wolfHealth.Current)
	}
	atkHigh, ok := ecs.Get[stage.AttackComponent](forest.ECS, highID)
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
	scA, _ := ecs.Get[stage.StaminaComponent](town.ECS, idA)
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
	innStam, _ := ecs.Get[stage.StaminaComponent](inn.ECS, innPlayerID)
	innStam.Current = 25
	beforeRespawnCount := len(rec.resources)
	g.events.Emit(stage.DamageEvent{StageID: inn.ID, Target: innPlayerID, RawAmount: 200})
	g.step(0.05)

	deathCmp, ok := ecs.Get[stage.DeathComponent](inn.ECS, innPlayerID)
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
