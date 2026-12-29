package combat

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/world"
	"github.com/google/uuid"
)

type attackEventRecorder struct {
	started  []stage.AttackStartedEvent
	executed []stage.AttackExecutedEvent
	stopped  []stage.AttackStoppedEvent
	damage   []stage.DamageEvent
}

func newAttackTestStage(t *testing.T) (*stage.Stage, *attackEventRecorder) {
	t.Helper()
	s := stage.New(stage.NewStageID(), "test", "Test Stage", 40, 40, nil, nil)
	s.Events = stage.NewEventBus()
	rec := &attackEventRecorder{}
	damageSys := NewDamage()
	stage.On(s.Events, func(e stage.AttackStartedEvent) {
		rec.started = append(rec.started, e)
	})
	stage.On(s.Events, func(e stage.AttackExecutedEvent) {
		rec.executed = append(rec.executed, e)
	})
	stage.On(s.Events, func(e stage.AttackStoppedEvent) {
		rec.stopped = append(rec.stopped, e)
	})
	stage.On(s.Events, func(e stage.DamageEvent) {
		rec.damage = append(rec.damage, e)
		damageSys.Apply(s, e)
	})
	s.Events.Seal()
	return s, rec
}

func spawnTestAttacker(s *stage.Stage, pos spatial.Vec3, speed float64) ecs.EntityID {
	id := s.SpawnEntity(uuid.New(), "Attacker", stage.EntityPlayer, "", spatial.NewTransform(pos))
	if speed >= 0 {
		ecs.Set(s.ECS, id, stage.MovementComponent{Speed: speed})
	}
	return id
}

func spawnTestTarget(s *stage.Stage, pos spatial.Vec3, interactRange float64) ecs.EntityID {
	id := s.SpawnEntity(uuid.New(), "Target", stage.EntityCreature, "", spatial.NewTransform(pos))
	ecs.Set(s.ECS, id, stage.AttackableComponent{})
	ecs.Set(s.ECS, id, stage.InteractableComponent{
		Action: stage.ActionTargetAttack,
		Label:  "Attack",
		Range:  interactRange,
	})
	ecs.Set(s.ECS, id, stage.HealthComponent{Current: 100, Maximum: 100})
	return id
}

func TestAttackAnchorRollingUpdate(t *testing.T) {
	s, rec := newAttackTestStage(t)
	attack := NewAttack()

	attackerPos := spatial.Vec3{X: 10, Y: 0, Z: 10}
	attackerID := spawnTestAttacker(s, attackerPos, 5)
	targetID := spawnTestTarget(s, spatial.Vec3{X: 12, Y: 0, Z: 10}, 3.5)

	if err := attack.Attack(s, attackerID, targetID); err != nil {
		t.Fatalf("Attack failed: %v", err)
	}
	s.Events.Flush()

	cmp, ok := ecs.Get[stage.AttackComponent](s.ECS, attackerID)
	if !ok {
		t.Fatal("expected AttackComponent on attacker")
	}
	if cmp.ChaseRadius != defaultChaseRadius {
		t.Fatalf("expected ChaseRadius=%d, got %d", defaultChaseRadius, cmp.ChaseRadius)
	}
	if cmp.LastAttackPosition != attackerPos {
		t.Fatalf("expected initial LastAttackExecutedAt=%v, got %v", attackerPos, cmp.LastAttackPosition)
	}
	if len(rec.started) != 1 || rec.started[0].TargetID != targetID {
		t.Fatalf("expected 1 AttackStartedEvent, got %+v", rec.started)
	}

	// Move attacker slightly before first hit tick and execute first hit.
	firstHitPos := spatial.Vec3{X: 11, Y: 0, Z: 10}
	attackerTr, _ := ecs.Get[spatial.Transform](s.ECS, attackerID)
	attackerTr.Position = firstHitPos

	attack.Tick(s, 0.05)
	s.Events.Flush()

	if len(rec.executed) != 1 || len(rec.damage) != 1 {
		t.Fatalf("expected 1 AttackExecutedEvent and 1 DamageEvent, got executed=%d damage=%d", len(rec.executed), len(rec.damage))
	}
	if cmp.LastAttackPosition != firstHitPos {
		t.Fatalf("expected LastAttackExecutedAt updated to %v, got %v", firstHitPos, cmp.LastAttackPosition)
	}
	if cmp.ChaseRadius != defaultChaseRadius || cmp.Cooldown != unarmedProfile.AttackInterval {
		t.Fatalf("expected ChaseRadius=%d and Cooldown=%v preserved after hit, got radius=%d cooldown=%v", defaultChaseRadius, unarmedProfile.AttackInterval, cmp.ChaseRadius, cmp.Cooldown)
	}

	// Move attacker + target further right (beyond ChaseRadius=10 from initial pos X=11, i.e., X=22),
	// land a second hit at X=20, then move target to X=25 (within 10 of X=20, >10 of X=11).
	secondHitPos := spatial.Vec3{X: 20, Y: 0, Z: 10}
	attackerTr.Position = secondHitPos
	targetTr, _ := ecs.Get[spatial.Transform](s.ECS, targetID)
	targetTr.Position = spatial.Vec3{X: 22, Y: 0, Z: 10}
	ecs.Set(s.ECS, attackerID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-2 * time.Second)})

	attack.Tick(s, 0.05)
	s.Events.Flush()

	if len(rec.executed) != 2 {
		t.Fatalf("expected second AttackExecutedEvent, got %d", len(rec.executed))
	}
	if cmp.LastAttackPosition != secondHitPos {
		t.Fatalf("expected rolling anchor updated to %v, got %v", secondHitPos, cmp.LastAttackPosition)
	}

	// Target moves to X=25: 14 units from firstHitPos (11), only 5 units from secondHitPos (20).
	// Should keep chasing, NOT break leash.
	targetTr.Position = spatial.Vec3{X: 25, Y: 0, Z: 10}
	attack.Tick(s, 0.05)
	s.Events.Flush()

	if len(rec.stopped) != 0 {
		t.Fatalf("expected attack to continue chasing from rolling anchor, got stopped=%+v", rec.stopped)
	}
	if !ecs.Has[stage.AttackComponent](s.ECS, attackerID) {
		t.Fatal("expected AttackComponent to remain active while chasing within rolling radius")
	}
}

func TestAttackActiveChaseAndStopInRange(t *testing.T) {
	s, rec := newAttackTestStage(t)
	attack := NewAttack()
	movement := world.NewMovement()

	attackerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
	targetID := spawnTestTarget(s, spatial.Vec3{X: 12, Y: 0, Z: 10}, 3.5)

	if err := attack.Attack(s, attackerID, targetID); err != nil {
		t.Fatalf("Attack failed: %v", err)
	}
	attack.Tick(s, 0.05)
	s.Events.Flush()
	if len(rec.executed) != 1 {
		t.Fatalf("expected initial hit, got %d", len(rec.executed))
	}

	// Target flees outside melee range (3.5) but within ChaseRadius (10) from anchor (10, 10).
	targetTr, _ := ecs.Get[spatial.Transform](s.ECS, targetID)
	targetTr.Position = spatial.Vec3{X: 18, Y: 0, Z: 10}

	attack.Tick(s, 0.05)
	s.Events.Flush()

	if len(rec.stopped) != 0 {
		t.Fatalf("expected no AttackStoppedEvent while within ChaseRadius, got %+v", rec.stopped)
	}
	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, attackerID)
	if len(mc.Path) == 0 {
		t.Fatal("expected chase path set on MovementComponent")
	}

	// Advance movement ticks until attacker gets back within melee range (3.5).
	for i := 0; i < 40; i++ {
		movement.Tick(s, 0.05)
		attack.Tick(s, 0.05)
	}
	s.Events.Flush()

	if len(rec.stopped) != 0 {
		t.Fatalf("expected no AttackStoppedEvent during successful chase, got %+v", rec.stopped)
	}
	if len(mc.Path) != 0 {
		t.Fatalf("expected chase path cleared once back in melee range, got %+v", mc.Path)
	}

	// Once cooldown elapses, attacker executes another hit from the new position.
	ecs.Set(s.ECS, attackerID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-2 * time.Second)})
	attack.Tick(s, 0.05)
	s.Events.Flush()

	if len(rec.executed) != 2 {
		t.Fatalf("expected 2nd hit after chasing back into range, got %d", len(rec.executed))
	}
}

func TestAttackLeashBreakOutsideChaseRadius(t *testing.T) {
	s, rec := newAttackTestStage(t)
	attack := NewAttack()

	attackerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
	targetID := spawnTestTarget(s, spatial.Vec3{X: 12, Y: 0, Z: 10}, 3.5)

	if err := attack.Attack(s, attackerID, targetID); err != nil {
		t.Fatalf("Attack failed: %v", err)
	}
	attack.Tick(s, 0.05)
	s.Events.Flush()

	// Start a chase first so mc.Path is populated.
	targetTr, _ := ecs.Get[spatial.Transform](s.ECS, targetID)
	targetTr.Position = spatial.Vec3{X: 17, Y: 0, Z: 10}
	attack.Tick(s, 0.05)
	s.Events.Flush()

	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, attackerID)
	if len(mc.Path) == 0 {
		t.Fatal("expected chase path while within ChaseRadius")
	}

	// Move target outside ChaseRadius (10) from LastAttackExecutedAt (10, 10).
	targetTr.Position = spatial.Vec3{X: 21, Y: 0, Z: 10}
	attack.Tick(s, 0.05)
	s.Events.Flush()

	if ecs.Has[stage.AttackComponent](s.ECS, attackerID) || ecs.Has[stage.TargetComponent](s.ECS, attackerID) {
		t.Fatal("expected AttackComponent and TargetComponent removed when target exits ChaseRadius")
	}
	if len(mc.Path) != 0 {
		t.Fatalf("expected MovementComponent.Path cleared on leash break, got %+v", mc.Path)
	}
	if len(rec.stopped) != 1 || rec.stopped[0].SourceID != attackerID || rec.stopped[0].TargetID != targetID {
		t.Fatalf("expected 1 AttackStoppedEvent, got %+v", rec.stopped)
	}
}

func TestAttackZeroChaseRadiusDisablesChasing(t *testing.T) {
	s, rec := newAttackTestStage(t)
	attack := NewAttack()

	attackerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
	targetID := spawnTestTarget(s, spatial.Vec3{X: 12, Y: 0, Z: 10}, 3.5)

	if err := attack.Attack(s, attackerID, targetID); err != nil {
		t.Fatalf("Attack failed: %v", err)
	}
	cmp, _ := ecs.Get[stage.AttackComponent](s.ECS, attackerID)
	cmp.ChaseRadius = 0

	// Target moves just outside melee range (3.5) but well within default 10.
	targetTr, _ := ecs.Get[spatial.Transform](s.ECS, targetID)
	targetTr.Position = spatial.Vec3{X: 15, Y: 0, Z: 10}

	attack.Tick(s, 0.05)
	s.Events.Flush()

	if ecs.Has[stage.AttackComponent](s.ECS, attackerID) || ecs.Has[stage.TargetComponent](s.ECS, attackerID) {
		t.Fatal("expected attack stopped immediately when ChaseRadius <= 0")
	}
	if len(rec.stopped) != 1 {
		t.Fatalf("expected 1 AttackStoppedEvent, got %+v", rec.stopped)
	}
}

func TestAttackImmovableAttackerStopsOutOfRange(t *testing.T) {
	s, rec := newAttackTestStage(t)
	attack := NewAttack()

	// No MovementComponent.
	attackerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, -1)
	targetID := spawnTestTarget(s, spatial.Vec3{X: 12, Y: 0, Z: 10}, 3.5)

	if err := attack.Attack(s, attackerID, targetID); err != nil {
		t.Fatalf("Attack failed: %v", err)
	}

	targetTr, _ := ecs.Get[spatial.Transform](s.ECS, targetID)
	targetTr.Position = spatial.Vec3{X: 15, Y: 0, Z: 10}

	attack.Tick(s, 0.05)
	s.Events.Flush()

	if ecs.Has[stage.AttackComponent](s.ECS, attackerID) || ecs.Has[stage.TargetComponent](s.ECS, attackerID) {
		t.Fatal("expected immovable attacker to stop when target leaves melee range")
	}
	if len(rec.stopped) != 1 {
		t.Fatalf("expected 1 AttackStoppedEvent, got %+v", rec.stopped)
	}
}

func TestAttackSwitchTargetResetsAnchorAndEmitsStopped(t *testing.T) {
	s, rec := newAttackTestStage(t)
	attack := NewAttack()

	attackerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
	target1 := spawnTestTarget(s, spatial.Vec3{X: 12, Y: 0, Z: 10}, 3.5)
	target2 := spawnTestTarget(s, spatial.Vec3{X: 19, Y: 0, Z: 10}, 3.5)

	if err := attack.Attack(s, attackerID, target1); err != nil {
		t.Fatalf("Attack target1 failed: %v", err)
	}
	attack.Tick(s, 0.05)
	s.Events.Flush()

	// Move attacker next to target2 and switch target.
	newPos := spatial.Vec3{X: 18, Y: 0, Z: 10}
	attackerTr, _ := ecs.Get[spatial.Transform](s.ECS, attackerID)
	attackerTr.Position = newPos

	if err := attack.Attack(s, attackerID, target2); err != nil {
		t.Fatalf("Attack target2 failed: %v", err)
	}
	s.Events.Flush()

	if len(rec.stopped) != 1 || rec.stopped[0].TargetID != target1 {
		t.Fatalf("expected AttackStoppedEvent for old target %s, got %+v", target1, rec.stopped)
	}
	if len(rec.started) != 2 || rec.started[1].TargetID != target2 {
		t.Fatalf("expected AttackStartedEvent for new target %s, got %+v", target2, rec.started)
	}
	targetCmp, _ := ecs.Get[stage.TargetComponent](s.ECS, attackerID)
	if targetCmp.TargetID != target2 {
		t.Fatalf("expected TargetID=%s, got %s", target2, targetCmp.TargetID)
	}
	attackCmp, _ := ecs.Get[stage.AttackComponent](s.ECS, attackerID)
	if attackCmp.LastAttackPosition != newPos {
		t.Fatalf("expected LastAttackExecutedAt reset to %v, got %v", newPos, attackCmp.LastAttackPosition)
	}
}

func TestAttackStopPreservesMovementPath(t *testing.T) {
	s, rec := newAttackTestStage(t)
	attack := NewAttack()
	movement := world.NewMovement()

	attackerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
	targetID := spawnTestTarget(s, spatial.Vec3{X: 12, Y: 0, Z: 10}, 3.5)

	if err := attack.Attack(s, attackerID, targetID); err != nil {
		t.Fatalf("Attack failed: %v", err)
	}
	s.Events.Flush()

	// Simulate manual move followed by Attack.Stop.
	if err := movement.Move(s, attackerID, 25, 25, nil); err != nil {
		t.Fatalf("Move failed: %v", err)
	}
	attack.Stop(s, attackerID)
	s.Events.Flush()

	if ecs.Has[stage.AttackComponent](s.ECS, attackerID) || ecs.Has[stage.TargetComponent](s.ECS, attackerID) {
		t.Fatal("expected AttackComponent and TargetComponent removed on Stop")
	}
	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, attackerID)
	if len(mc.Path) != 1 || mc.Path[0].X != 25 || mc.Path[0].Z != 25 {
		t.Fatalf("expected manual MovementComponent.Path preserved, got %+v", mc.Path)
	}
	if len(rec.stopped) != 1 || rec.stopped[0].TargetID != targetID {
		t.Fatalf("expected 1 AttackStoppedEvent, got %+v", rec.stopped)
	}

	// Idempotent when not attacking.
	attack.Stop(s, attackerID)
	s.Events.Flush()
	if len(rec.stopped) != 1 {
		t.Fatalf("expected no duplicate AttackStoppedEvent, got %d", len(rec.stopped))
	}
}

func TestPlayerAttackRejectsNonInteractableAttackableTarget(t *testing.T) {
	s, rec := newAttackTestStage(t)
	attack := NewAttack()

	attackerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
	// Simulate another player: has AttackableComponent & HealthComponent, but NO InteractableComponent.
	otherPlayerID := s.SpawnEntity(uuid.New(), "OtherPlayer", stage.EntityPlayer, "", spatial.NewTransform(spatial.Vec3{X: 11, Y: 0, Z: 10}))
	ecs.Set(s.ECS, otherPlayerID, stage.AttackableComponent{})
	ecs.Set(s.ECS, otherPlayerID, stage.HealthComponent{Current: 100, Maximum: 100})

	if err := attack.Attack(s, attackerID, otherPlayerID); err == nil {
		t.Fatal("expected player-initiated Attack.Attack() to reject target without InteractableComponent")
	}

	// AI Engage succeeds against the same non-interactable target and uses AttackComponent.Range.
	if err := attack.Engage(s, attackerID, otherPlayerID); err != nil {
		t.Fatalf("expected Engage to succeed, got %v", err)
	}
	ecs.Set(s.ECS, attackerID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-2 * time.Second)})
	attack.Tick(s, 0.05)
	s.Events.Flush()

	if len(rec.executed) != 1 || rec.executed[0].TargetID != otherPlayerID {
		t.Fatalf("expected Engage + Tick to hit non-interactable target using AttackComponent.Range, got %+v", rec.executed)
	}
}

func TestAttackTickUsesAttackRangeOverInteractableRange(t *testing.T) {
	s, rec := newAttackTestStage(t)
	attack := NewAttack()
	movement := world.NewMovement()

	attackerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
	// Distance 3.0: within InteractableComponent.Range (3.5) to initiate, outside defaultAttackRange (2.5) to hit.
	targetID := spawnTestTarget(s, spatial.Vec3{X: 13.0, Y: 0, Z: 10}, 3.5)

	if err := attack.Attack(s, attackerID, targetID); err != nil {
		t.Fatalf("expected Attack initiation within InteractableComponent.Range to succeed, got %v", err)
	}

	attack.Tick(s, 0.05)
	s.Events.Flush()
	if len(rec.executed) != 0 {
		t.Fatalf("expected no hit at distance 3.0 (> 2.5 attack range), got %+v", rec.executed)
	}
	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, attackerID)
	if len(mc.Path) == 0 {
		t.Fatal("expected attacker to chase from 3.0 into 2.5 attack range")
	}

	// Step movement + attack until attacker closes inside 2.5 and executes the hit.
	for range 10 {
		movement.Tick(s, 0.05)
		attack.Tick(s, 0.05)
	}
	s.Events.Flush()

	if len(rec.executed) != 1 || rec.executed[0].TargetID != targetID {
		t.Fatalf("expected 1 AttackExecutedEvent after closing into attack range, got %+v", rec.executed)
	}
	if len(mc.Path) != 0 {
		t.Fatalf("expected chase path cleared once inside attack range, got %+v", mc.Path)
	}
}

func TestAttackSwitchTargetPreservesCooldown(t *testing.T) {
	s, rec := newAttackTestStage(t)
	attack := NewAttack()

	attackerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
	target1 := spawnTestTarget(s, spatial.Vec3{X: 11, Y: 0, Z: 10}, 3.5)
	target2 := spawnTestTarget(s, spatial.Vec3{X: 12, Y: 0, Z: 10}, 3.5)

	if err := attack.Attack(s, attackerID, target1); err != nil {
		t.Fatalf("Attack target1 failed: %v", err)
	}
	attack.Tick(s, 0.05)
	s.Events.Flush()
	if len(rec.executed) != 1 || rec.executed[0].TargetID != target1 {
		t.Fatalf("expected initial hit on target1, got %+v", rec.executed)
	}

	// Switch target immediately; cooldown from target1 hit must still apply.
	if err := attack.Attack(s, attackerID, target2); err != nil {
		t.Fatalf("Attack target2 failed: %v", err)
	}
	attack.Tick(s, 0.05)
	s.Events.Flush()
	if len(rec.executed) != 1 {
		t.Fatalf("expected target switch not to reset cooldown, got %+v", rec.executed)
	}

	// Once cooldown elapses, the next hit lands on target2.
	ecs.Set(s.ECS, attackerID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-2 * time.Second)})
	attack.Tick(s, 0.05)
	s.Events.Flush()
	if len(rec.executed) != 2 || rec.executed[1].TargetID != target2 {
		t.Fatalf("expected 2nd hit on target2 after cooldown, got %+v", rec.executed)
	}
}

func TestAttackCancelAndImmediateReattackPreservesCooldown(t *testing.T) {
	s, rec := newAttackTestStage(t)
	attack := NewAttack()

	attackerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
	targetID := spawnTestTarget(s, spatial.Vec3{X: 11, Y: 0, Z: 10}, 3.5)

	if err := attack.Attack(s, attackerID, targetID); err != nil {
		t.Fatalf("initial Attack failed: %v", err)
	}
	attack.Tick(s, 0.05)
	s.Events.Flush()
	if len(rec.executed) != 1 {
		t.Fatalf("expected 1 hit before cancel, got %d", len(rec.executed))
	}

	// Stopping attack removes AttackComponent & TargetComponent, but keeps AttackCooldownComponent.
	attack.Stop(s, attackerID)
	s.Events.Flush()
	if ecs.Has[stage.AttackComponent](s.ECS, attackerID) || ecs.Has[stage.TargetComponent](s.ECS, attackerID) {
		t.Fatal("expected AttackComponent and TargetComponent removed on Stop")
	}
	if !ecs.Has[stage.AttackCooldownComponent](s.ECS, attackerID) {
		t.Fatal("expected AttackCooldownComponent preserved after Stop")
	}

	// Immediate re-attack must respect the remaining cooldown.
	if err := attack.Attack(s, attackerID, targetID); err != nil {
		t.Fatalf("immediate re-attack failed: %v", err)
	}
	attack.Tick(s, 0.05)
	s.Events.Flush()
	if len(rec.executed) != 1 {
		t.Fatalf("expected immediate re-attack not to bypass cooldown, got %d hits", len(rec.executed))
	}

	// Waiting for cooldown allows the next hit to land.
	ecs.Set(s.ECS, attackerID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-2 * time.Second)})
	attack.Tick(s, 0.05)
	s.Events.Flush()
	if len(rec.executed) != 2 {
		t.Fatalf("expected 2nd hit after waiting for cooldown, got %d", len(rec.executed))
	}
}

func TestAttackClearTargetStopsOnlyMatchingAttackers(t *testing.T) {
	s, rec := newAttackTestStage(t)
	attack := NewAttack()

	attackerA := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
	attackerB := spawnTestAttacker(s, spatial.Vec3{X: 15, Y: 0, Z: 10}, 5)
	target1 := spawnTestTarget(s, spatial.Vec3{X: 11, Y: 0, Z: 10}, 3.5)
	target2 := spawnTestTarget(s, spatial.Vec3{X: 16, Y: 0, Z: 10}, 3.5)

	if err := attack.Attack(s, attackerA, target1); err != nil {
		t.Fatalf("Attack A failed: %v", err)
	}
	if err := attack.Attack(s, attackerB, target2); err != nil {
		t.Fatalf("Attack B failed: %v", err)
	}
	attack.Tick(s, 0.05)
	s.Events.Flush()

	if mc, ok := ecs.Get[stage.MovementComponent](s.ECS, attackerA); ok {
		mc.Path = []spatial.Vec3{{X: 20, Y: 0, Z: 20}}
		mc.NextWaypoint = 0
	}

	stopped := attack.ClearTarget(s, target1)
	s.Events.Flush()

	if len(stopped) != 1 || stopped[0] != attackerA {
		t.Fatalf("expected ClearTarget to return [%s], got %+v", attackerA, stopped)
	}
	if ecs.Has[stage.AttackComponent](s.ECS, attackerA) || ecs.Has[stage.TargetComponent](s.ECS, attackerA) {
		t.Fatal("expected attackerA AttackComponent and TargetComponent removed")
	}
	if !ecs.Has[stage.AttackCooldownComponent](s.ECS, attackerA) {
		t.Fatal("expected attackerA AttackCooldownComponent preserved")
	}
	if mc, _ := ecs.Get[stage.MovementComponent](s.ECS, attackerA); len(mc.Path) != 0 {
		t.Fatalf("expected attackerA path cleared, got %+v", mc.Path)
	}
	if !ecs.Has[stage.AttackComponent](s.ECS, attackerB) || !ecs.Has[stage.TargetComponent](s.ECS, attackerB) {
		t.Fatal("expected unrelated attackerB to remain in combat")
	}
	if len(rec.stopped) != 0 {
		t.Fatalf("expected ClearTarget not to queue deferred AttackStoppedEvent, got %+v", rec.stopped)
	}
}

func TestAttackValidationRejectsInvalidRequests(t *testing.T) {
	s, rec := newAttackTestStage(t)
	attack := NewAttack()

	attackerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
	ecs.Set(s.ECS, attackerID, stage.AttackableComponent{})
	ecs.Set(s.ECS, attackerID, stage.InteractableComponent{Action: stage.ActionTargetAttack, Label: "Attack", Range: 3.5})

	validTarget := spawnTestTarget(s, spatial.Vec3{X: 11, Y: 0, Z: 10}, 3.5)

	deadAttacker := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
	ecs.Set(s.ECS, deadAttacker, stage.DeathComponent{})

	nonAttackable := s.SpawnEntity(uuid.New(), "Barrel", stage.EntityObject, "", spatial.NewTransform(spatial.Vec3{X: 11, Y: 0, Z: 10}))
	ecs.Set(s.ECS, nonAttackable, stage.InteractableComponent{Action: stage.ActionTargetAttack, Label: "Attack", Range: 3.5})

	deadTarget := spawnTestTarget(s, spatial.Vec3{X: 11, Y: 0, Z: 10}, 3.5)
	ecs.Set(s.ECS, deadTarget, stage.DeathComponent{})

	nonInteractable := s.SpawnEntity(uuid.New(), "Ghost", stage.EntityCreature, "", spatial.NewTransform(spatial.Vec3{X: 11, Y: 0, Z: 10}))
	ecs.Set(s.ECS, nonInteractable, stage.AttackableComponent{})

	npcTarget := s.SpawnEntity(uuid.New(), "Guard", stage.EntityNPC, "", spatial.NewTransform(spatial.Vec3{X: 11, Y: 0, Z: 10}))
	ecs.Set(s.ECS, npcTarget, stage.AttackableComponent{})
	ecs.Set(s.ECS, npcTarget, stage.InteractableComponent{Action: stage.ActionNPCTalk, Label: "Talk", Range: 3.5})

	noTransformAttacker := s.ECS.CreateEntity(uuid.Nil)
	noTransformTarget := s.ECS.CreateEntity(uuid.Nil)
	ecs.Set(s.ECS, noTransformTarget, stage.AttackableComponent{})
	ecs.Set(s.ECS, noTransformTarget, stage.InteractableComponent{Action: stage.ActionTargetAttack, Label: "Attack", Range: 3.5})

	farTarget := spawnTestTarget(s, spatial.Vec3{X: 25, Y: 0, Z: 10}, 3.5)

	emptyStage := &stage.Stage{}

	cases := []struct {
		name     string
		stage    *stage.Stage
		attacker ecs.EntityID
		target   ecs.EntityID
	}{
		{name: "nil_stage", stage: nil, attacker: attackerID, target: validTarget},
		{name: "nil_ecs", stage: emptyStage, attacker: attackerID, target: validTarget},
		{name: "nil_attacker", stage: s, attacker: uuid.Nil, target: validTarget},
		{name: "nil_target", stage: s, attacker: attackerID, target: uuid.Nil},
		{name: "self_target", stage: s, attacker: attackerID, target: attackerID},
		{name: "missing_attacker", stage: s, attacker: uuid.New(), target: validTarget},
		{name: "missing_target", stage: s, attacker: attackerID, target: uuid.New()},
		{name: "dead_attacker", stage: s, attacker: deadAttacker, target: validTarget},
		{name: "non_attackable", stage: s, attacker: attackerID, target: nonAttackable},
		{name: "dead_target", stage: s, attacker: attackerID, target: deadTarget},
		{name: "non_interactable", stage: s, attacker: attackerID, target: nonInteractable},
		{name: "wrong_interactable_action", stage: s, attacker: attackerID, target: npcTarget},
		{name: "attacker_no_transform", stage: s, attacker: noTransformAttacker, target: validTarget},
		{name: "target_no_transform", stage: s, attacker: attackerID, target: noTransformTarget},
		{name: "out_of_range", stage: s, attacker: attackerID, target: farTarget},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := attack.Attack(tc.stage, tc.attacker, tc.target); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if tc.stage != nil && tc.stage.ECS != nil && tc.attacker != uuid.Nil {
				if ecs.Has[stage.AttackComponent](tc.stage.ECS, tc.attacker) || ecs.Has[stage.TargetComponent](tc.stage.ECS, tc.attacker) {
					t.Fatalf("%s: expected no Attack/Target components mutated on rejection", tc.name)
				}
			}
		})
	}
	s.Events.Flush()
	if len(rec.started) != 0 {
		t.Fatalf("expected no AttackStartedEvent emitted for rejected attacks, got %+v", rec.started)
	}

	if err := attack.Attack(s, attackerID, validTarget); err != nil {
		t.Fatalf("expected valid Attack request to succeed, got %v", err)
	}
	s.Events.Flush()
	if len(rec.started) != 1 || rec.started[0].TargetID != validTarget {
		t.Fatalf("expected 1 AttackStartedEvent for valid target, got %+v", rec.started)
	}
}

func TestResolveAttackStatsPlayerVsCreatureIsolation(t *testing.T) {
	s, _ := newAttackTestStage(t)

	playerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
	cd, rng, dmg := resolveAttackStats(s, playerID)
	if cd != unarmedProfile.AttackInterval || rng != unarmedProfile.AttackRange || dmg != unarmedProfile.BaseDamage {
		t.Fatalf("player without attributes resolved (%v, %v, %v), want unarmed (%v, %v, %v)",
			cd, rng, dmg, unarmedProfile.AttackInterval, unarmedProfile.AttackRange, unarmedProfile.BaseDamage)
	}

	creatureWithStats := s.SpawnEntity(uuid.New(), "Wolf", stage.EntityCreature, "", spatial.NewTransform(spatial.Vec3{X: 12, Y: 0, Z: 10}))
	ecs.Set(s.ECS, creatureWithStats, stage.AttackStatsComponent{
		Damage:   8,
		Range:    2.2,
		Cooldown: stage.Duration(1200 * time.Millisecond),
	})
	cd, rng, dmg = resolveAttackStats(s, creatureWithStats)
	if cd != 1200*time.Millisecond || rng != 2.2 || dmg != 8 {
		t.Fatalf("creature with AttackStatsComponent resolved (%v, %v, %v), want (1.2s, 2.2, 8)", cd, rng, dmg)
	}

	creatureWithoutStats := s.SpawnEntity(uuid.New(), "WildCreature", stage.EntityCreature, "", spatial.NewTransform(spatial.Vec3{X: 14, Y: 0, Z: 10}))
	cd, rng, dmg = resolveAttackStats(s, creatureWithoutStats)
	if cd != defaultAttackCooldown || rng != defaultAttackRange || dmg != defaultAttackDamage {
		t.Fatalf("creature without AttackStatsComponent resolved (%v, %v, %v), want defaults (%v, %v, %v)",
			cd, rng, dmg, defaultAttackCooldown, defaultAttackRange, defaultAttackDamage)
	}

	nonPlayer := s.SpawnEntity(uuid.New(), "Sentry", stage.EntityObject, "", spatial.NewTransform(spatial.Vec3{X: 16, Y: 0, Z: 10}))
	cd, rng, dmg = resolveAttackStats(s, nonPlayer)
	if cd != defaultAttackCooldown || rng != defaultAttackRange || dmg != defaultAttackDamage {
		t.Fatalf("non-player entity without AttackStatsComponent resolved (%v, %v, %v), want defaults (%v, %v, %v)",
			cd, rng, dmg, defaultAttackCooldown, defaultAttackRange, defaultAttackDamage)
	}
}

func TestUnarmedMightScalingAndAuthoritativeDamageEvent(t *testing.T) {
	cases := []struct {
		might       int32
		wantRaw     float64
		wantApplied int32
	}{
		{might: 10, wantRaw: 7.5, wantApplied: 8},
		{might: 15, wantRaw: 7.875, wantApplied: 8},
		{might: 25, wantRaw: 8.625, wantApplied: 9},
	}

	for _, tc := range cases {
		t.Run(fmt.Sprintf("might_%d", tc.might), func(t *testing.T) {
			s, rec := newAttackTestStage(t)
			attack := NewAttack()

			attackerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
			ecs.Set(s.ECS, attackerID, stage.AttributesComponent{Vigor: 15, Might: tc.might, Quickness: 15, Acuity: 15, Resolve: 15})
			targetID := spawnTestTarget(s, spatial.Vec3{X: 11.5, Y: 0, Z: 10}, 3.5)

			if err := attack.Attack(s, attackerID, targetID); err != nil {
				t.Fatalf("Attack failed: %v", err)
			}
			attack.Tick(s, 0.05)
			s.Events.Flush()

			if len(rec.damage) != 1 {
				t.Fatalf("expected 1 DamageEvent, got %d", len(rec.damage))
			}
			if math.Abs(rec.damage[0].RawAmount-tc.wantRaw) > 1e-9 || !rec.damage[0].FromAttack {
				t.Fatalf("DamageEvent = %+v, want RawAmount=%v FromAttack=true", rec.damage[0], tc.wantRaw)
			}
			if len(rec.executed) != 1 || rec.executed[0].Damage != tc.wantApplied {
				t.Fatalf("AttackExecutedEvent = %+v, want Damage=%d", rec.executed, tc.wantApplied)
			}
			hp, _ := ecs.Get[stage.HealthComponent](s.ECS, targetID)
			wantHP := 100 - tc.wantApplied
			if hp.Current != wantHP {
				t.Fatalf("target HP after hit = %d, want %d", hp.Current, wantHP)
			}
		})
	}

	t.Run("lethal_overkill_and_non_attack_damage", func(t *testing.T) {
		s, rec := newAttackTestStage(t)
		attack := NewAttack()

		attackerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
		ecs.Set(s.ECS, attackerID, stage.AttributesComponent{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15})

		lowHPTarget := spawnTestTarget(s, spatial.Vec3{X: 11, Y: 0, Z: 10}, 3.5)
		ecs.Set(s.ECS, lowHPTarget, stage.HealthComponent{Current: 4, Maximum: 20})

		if err := attack.Attack(s, attackerID, lowHPTarget); err != nil {
			t.Fatalf("Attack failed: %v", err)
		}
		attack.Tick(s, 0.05)
		s.Events.Flush()

		hp, _ := ecs.Get[stage.HealthComponent](s.ECS, lowHPTarget)
		if hp.Current != 0 || !ecs.Has[stage.DeathComponent](s.ECS, lowHPTarget) {
			t.Fatalf("expected lethal overkill target dead at 0 HP, got %+v dead=%v", hp, ecs.Has[stage.DeathComponent](s.ECS, lowHPTarget))
		}
		if len(rec.executed) != 1 || rec.executed[0].Damage != 4 {
			t.Fatalf("expected AttackExecutedEvent clamped to actual applied damage 4, got %+v", rec.executed)
		}

		// Non-attack damage updates health without emitting AttackExecutedEvent.
		otherTarget := spawnTestTarget(s, spatial.Vec3{X: 13, Y: 0, Z: 10}, 3.5)
		s.Events.Emit(stage.DamageEvent{
			StageID:   s.ID,
			Target:    otherTarget,
			Source:    attackerID,
			RawAmount: 7,
		})
		s.Events.Flush()

		otherHP, _ := ecs.Get[stage.HealthComponent](s.ECS, otherTarget)
		if otherHP.Current != 93 {
			t.Fatalf("expected non-attack DamageEvent to reduce HP to 93, got %d", otherHP.Current)
		}
		if len(rec.executed) != 1 {
			t.Fatalf("expected no AttackExecutedEvent for non-attack DamageEvent, got %+v", rec.executed)
		}
	})
}

func TestUnarmedQuicknessScalingAndTargetSwitchRefresh(t *testing.T) {
	quicknessCases := []struct {
		quickness    int32
		wantCooldown time.Duration
	}{
		{quickness: 10, wantCooldown: 1500 * time.Millisecond},
		{quickness: 15, wantCooldown: 1428571429 * time.Nanosecond},
		{quickness: 25, wantCooldown: 1304347826 * time.Nanosecond},
	}

	for _, tc := range quicknessCases {
		t.Run(fmt.Sprintf("quickness_%d", tc.quickness), func(t *testing.T) {
			s, _ := newAttackTestStage(t)
			attack := NewAttack()

			attackerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
			ecs.Set(s.ECS, attackerID, stage.AttributesComponent{Vigor: 15, Might: 15, Quickness: tc.quickness, Acuity: 15, Resolve: 15})
			targetID := spawnTestTarget(s, spatial.Vec3{X: 11.5, Y: 0, Z: 10}, 3.5)

			if err := attack.Attack(s, attackerID, targetID); err != nil {
				t.Fatalf("Attack failed: %v", err)
			}
			cmp, _ := ecs.Get[stage.AttackComponent](s.ECS, attackerID)
			if cmp.Cooldown != tc.wantCooldown {
				t.Fatalf("AttackComponent.Cooldown = %v, want %v", cmp.Cooldown, tc.wantCooldown)
			}
		})
	}

	t.Run("target_switch_refreshes_stats_and_preserves_cooldown", func(t *testing.T) {
		s, rec := newAttackTestStage(t)
		attack := NewAttack()

		attackerID := spawnTestAttacker(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 5)
		ecs.Set(s.ECS, attackerID, stage.AttributesComponent{Vigor: 15, Might: 10, Quickness: 10, Acuity: 20, Resolve: 20})
		target1 := spawnTestTarget(s, spatial.Vec3{X: 11, Y: 0, Z: 10}, 3.5)
		target2 := spawnTestTarget(s, spatial.Vec3{X: 11.5, Y: 0, Z: 10}, 3.5)

		if err := attack.Attack(s, attackerID, target1); err != nil {
			t.Fatalf("Attack target1 failed: %v", err)
		}
		attack.Tick(s, 0.05)
		s.Events.Flush()
		if len(rec.executed) != 1 || rec.executed[0].Damage != 8 {
			t.Fatalf("expected 1st hit for 8 damage, got %+v", rec.executed)
		}
		cdBefore, ok := ecs.Get[stage.AttackCooldownComponent](s.ECS, attackerID)
		if !ok {
			t.Fatal("expected AttackCooldownComponent after first hit")
		}
		lastAtBefore := cdBefore.LastAttackedAt

		// Boost Might/Quickness before switching to target2.
		ecs.Set(s.ECS, attackerID, stage.AttributesComponent{Vigor: 15, Might: 25, Quickness: 25, Acuity: 10, Resolve: 10})
		if err := attack.Attack(s, attackerID, target2); err != nil {
			t.Fatalf("Attack target2 failed: %v", err)
		}

		cmp, _ := ecs.Get[stage.AttackComponent](s.ECS, attackerID)
		wantCooldown := 1304347826 * time.Nanosecond
		if math.Abs(cmp.Damage-8.625) > 1e-9 || cmp.Cooldown != wantCooldown || cmp.Range != unarmedProfile.AttackRange {
			t.Fatalf("expected refreshed stats (8.625, %v, 2.0), got (%v, %v, %v)", wantCooldown, cmp.Damage, cmp.Cooldown, cmp.Range)
		}
		cdAfter, _ := ecs.Get[stage.AttackCooldownComponent](s.ECS, attackerID)
		if !cdAfter.LastAttackedAt.Equal(lastAtBefore) {
			t.Fatalf("expected LastAttackedAt preserved on switch (%v -> %v)", lastAtBefore, cdAfter.LastAttackedAt)
		}

		// Immediate tick must still respect remaining cooldown.
		attack.Tick(s, 0.05)
		s.Events.Flush()
		if len(rec.executed) != 1 {
			t.Fatalf("expected cooldown preserved on target switch, got %+v", rec.executed)
		}

		// Advancing past the refreshed 1304ms cooldown lands the 25-Might hit (9 damage).
		ecs.Set(s.ECS, attackerID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-1400 * time.Millisecond)})
		attack.Tick(s, 0.05)
		s.Events.Flush()
		if len(rec.executed) != 2 || rec.executed[1].TargetID != target2 || rec.executed[1].Damage != 9 {
			t.Fatalf("expected 2nd hit on target2 for 9 damage, got %+v", rec.executed)
		}
	})
}
