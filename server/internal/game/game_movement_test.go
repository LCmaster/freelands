package game

import (
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/google/uuid"
	"testing"
	"time"
)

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
	playerTr, _ := ecs.Get[spatial.Transform](town.ECS, sess.player.EntityID)

	targetPos := spatial.Vec3{X: playerTr.Position.X + 1.5, Y: playerTr.Position.Y, Z: playerTr.Position.Z}
	targetID := town.SpawnEntity(uuid.New(), "Dummy", stage.EntityCreature, "", spatial.NewTransform(targetPos))
	ecs.Set(town.ECS, targetID, stage.AttackableComponent{})
	ecs.Set(town.ECS, targetID, stage.InteractableComponent{
		Action: stage.ActionTargetAttack,
		Label:  "Attack",
		Range:  3.5,
	})
	ecs.Set(town.ECS, targetID, stage.HealthComponent{Current: 50, Maximum: 50})

	bus.Publish(gameevents.TargetAttackRequested{
		SessionID:     sid,
		CorrelationID: "atk-1",
		TargetID:      uuid.UUID(targetID),
	})
	g.step(0.05)

	if !ecs.Has[stage.AttackComponent](town.ECS, sess.player.EntityID) {
		t.Fatal("expected AttackComponent on player after TargetAttackRequested")
	}

	bus.Publish(gameevents.MoveRequested{
		SessionID:     sid,
		CorrelationID: "mv-cancel",
		X:             30,
		Z:             30,
	})
	g.step(0.05)

	if ecs.Has[stage.AttackComponent](town.ECS, sess.player.EntityID) || ecs.Has[stage.TargetComponent](town.ECS, sess.player.EntityID) {
		t.Fatal("expected AttackComponent and TargetComponent removed after MoveRequested")
	}
	mc, ok := ecs.Get[stage.MovementComponent](town.ECS, sess.player.EntityID)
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
	playerTr, _ := ecs.Get[spatial.Transform](town.ECS, sess.player.EntityID)

	doorPos := spatial.Vec3{X: playerTr.Position.X + 1.5, Y: playerTr.Position.Y, Z: playerTr.Position.Z}
	doorID := town.SpawnEntity(uuid.New(), "Locked Gate", stage.EntityObject, "/structures/doors/wooden/inn_door", spatial.NewTransform(doorPos))
	ecs.Set(town.ECS, doorID, stage.DoorComponent{})
	ecs.Set(town.ECS, doorID, stage.InteractableComponent{
		Action: stage.ActionDoorOpen,
		Label:  "Open Locked Gate",
		Range:  3.5,
	})
	ecs.Set(town.ECS, doorID, stage.LockComponent{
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
	playerTr, _ := ecs.Get[spatial.Transform](town.ECS, playerID)

	targetPos := spatial.Vec3{X: playerTr.Position.X + 1.5, Y: playerTr.Position.Y, Z: playerTr.Position.Z}
	targetID := town.SpawnEntity(uuid.New(), "Dummy", stage.EntityCreature, "", spatial.NewTransform(targetPos))
	ecs.Set(town.ECS, targetID, stage.AttackableComponent{})
	ecs.Set(town.ECS, targetID, stage.InteractableComponent{Action: stage.ActionTargetAttack, Label: "Attack", Range: 3.5})
	ecs.Set(town.ECS, targetID, stage.HealthComponent{Current: 50, Maximum: 50})

	// Initial attack executes hit #1 immediately.
	bus.Publish(gameevents.TargetAttackRequested{SessionID: sid, CorrelationID: "atk-1", TargetID: uuid.UUID(targetID)})
	g.step(0.05)
	if len(executed) != 1 {
		t.Fatalf("expected 1 initial hit, got %+v", executed)
	}

	// Cancel via move (just 0.2 units so player remains within attack range) and immediately re-attack.
	bus.Publish(gameevents.MoveRequested{SessionID: sid, CorrelationID: "mv-cancel", X: playerTr.Position.X + 0.2, Z: playerTr.Position.Z})
	g.step(0.05)
	if ecs.Has[stage.AttackComponent](town.ECS, playerID) || ecs.Has[stage.TargetComponent](town.ECS, playerID) {
		t.Fatal("expected AttackComponent and TargetComponent removed on MoveRequested")
	}
	if !ecs.Has[stage.AttackCooldownComponent](town.ECS, playerID) {
		t.Fatal("expected AttackCooldownComponent preserved after MoveRequested")
	}

	bus.Publish(gameevents.TargetAttackRequested{SessionID: sid, CorrelationID: "atk-2", TargetID: uuid.UUID(targetID)})
	g.step(0.05)
	if len(executed) != 1 {
		t.Fatalf("expected cooldown preserved across move-cancel + re-attack, got %d hits", len(executed))
	}

	// Once cooldown elapses, the next hit lands.
	ecs.Set(town.ECS, playerID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-2 * time.Second)})
	g.step(0.05)
	if len(executed) != 2 {
		t.Fatalf("expected 2nd hit after cooldown elapsed, got %+v", executed)
	}
}
