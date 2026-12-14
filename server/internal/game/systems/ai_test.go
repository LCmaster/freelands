package systems

import (
	"math"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/google/uuid"
)

func spawnAICreature(s *stage.Stage, pos stage.Vec3, origin *stage.SpawnOriginComponent) stage.EntityID {
	id := s.SpawnEntity(uuid.New(), "Creature", stage.EntityCreature, "", stage.NewTransform(pos))
	stage.Set(s.ECS, id, stage.MovementComponent{Speed: 2.5})
	stage.Set(s.ECS, id, stage.AIBehaviorComponent{Behavior: stage.AIBehaviorPassive})
	stage.Set(s.ECS, id, stage.AIStateComponent{State: stage.AIStateIdle})
	if origin != nil {
		stage.Set(s.ECS, id, *origin)
	}
	return id
}

func distXZ(a, b stage.Vec3) float64 {
	return math.Hypot(a.X-b.X, a.Z-b.Z)
}

func TestAIWanderRespectsSpawnOriginRadius(t *testing.T) {
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	ai := NewAI(NewAttack())
	origin := stage.SpawnOriginComponent{
		Position: stage.Vec3{X: 15, Y: 0, Z: 15},
		Radius:   3,
	}
	id := spawnAICreature(s, origin.Position, &origin)

	mc, _ := stage.Get[stage.MovementComponent](s.ECS, id)
	state, _ := stage.Get[stage.AIStateComponent](s.ECS, id)

	for range 50 {
		state.State = stage.AIStateIdle
		state.StateSince = time.Now().Add(-time.Hour)
		state.StateDuration = 0
		mc.Path = nil

		ai.Tick(s, 0.05)

		if len(mc.Path) != 1 {
			t.Fatalf("expected 1 wander waypoint, got %d", len(mc.Path))
		}
		dest := mc.Path[0]
		if !s.IsInBounds(dest) {
			t.Fatalf("expected wander destination %v inside stage bounds", dest)
		}
		if d := distXZ(dest, origin.Position); d > float64(origin.Radius)+1e-9 {
			t.Fatalf("expected wander destination %v within radius %d of %v (dist=%.4f)", dest, origin.Radius, origin.Position, d)
		}
	}
}

func TestAIWanderEdgeOverlappingRadiusStaysInBounds(t *testing.T) {
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	ai := NewAI(NewAttack())
	origin := stage.SpawnOriginComponent{
		Position: stage.Vec3{X: 5, Y: 0, Z: 10},
		Radius:   10,
	}
	id := spawnAICreature(s, origin.Position, &origin)

	mc, _ := stage.Get[stage.MovementComponent](s.ECS, id)
	state, _ := stage.Get[stage.AIStateComponent](s.ECS, id)

	interiorCount := 0
	for range 100 {
		state.State = stage.AIStateIdle
		state.StateSince = time.Now().Add(-time.Hour)
		state.StateDuration = 0
		mc.Path = nil

		ai.Tick(s, 0.05)

		if len(mc.Path) != 1 {
			t.Fatalf("expected 1 wander waypoint, got %d", len(mc.Path))
		}
		dest := mc.Path[0]
		if !s.IsInBounds(dest) {
			t.Fatalf("expected wander destination %v inside stage bounds", dest)
		}
		if d := distXZ(dest, origin.Position); d > float64(origin.Radius)+1e-9 {
			t.Fatalf("expected wander destination %v within radius %d of %v (dist=%.4f)", dest, origin.Radius, origin.Position, d)
		}
		if dest.X > 0 {
			interiorCount++
		}
	}
	if interiorCount == 0 {
		t.Fatal("expected bounded sampling to produce interior points rather than collapsing onto X=0")
	}
}

func TestAIWanderFallbackWithoutOriginOrZeroRadius(t *testing.T) {
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	ai := NewAI(NewAttack())

	center := stage.Vec3{X: 20, Y: 0, Z: 20}
	noOriginID := spawnAICreature(s, center, nil)
	zeroRadiusID := spawnAICreature(s, center, &stage.SpawnOriginComponent{
		Position: center,
		Radius:   0,
	})

	for _, tc := range []struct {
		name string
		id   stage.EntityID
	}{
		{name: "no_origin", id: noOriginID},
		{name: "zero_radius", id: zeroRadiusID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mc, _ := stage.Get[stage.MovementComponent](s.ECS, tc.id)
			state, _ := stage.Get[stage.AIStateComponent](s.ECS, tc.id)

			outsideSmallRadius := false
			for range 50 {
				state.State = stage.AIStateIdle
				state.StateSince = time.Now().Add(-time.Hour)
				state.StateDuration = 0
				mc.Path = nil

				ai.Tick(s, 0.05)

				if len(mc.Path) != 1 {
					t.Fatalf("expected 1 wander waypoint, got %d", len(mc.Path))
				}
				dest := mc.Path[0]
				if !s.IsInBounds(dest) {
					t.Fatalf("expected fallback destination %v inside stage bounds", dest)
				}
				if distXZ(dest, center) > 3 {
					outsideSmallRadius = true
				}
			}
			if !outsideSmallRadius {
				t.Fatalf("expected stage-wide fallback to wander beyond radius 3 of %v", center)
			}
		})
	}
}

func newCombatTestStage(t *testing.T) (*stage.Stage, *Attack, *AI, *Movement, *[]stage.EntityDamagedEvent, *[]stage.AttackStartedEvent) {
	t.Helper()
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	s.Events = stage.NewEventBus()
	attack := NewAttack()
	ai := NewAI(attack)
	movement := NewMovement()
	damage := NewDamage()

	var damaged []stage.EntityDamagedEvent
	var started []stage.AttackStartedEvent
	stage.On(s.Events, func(evt stage.DamageEvent) {
		damage.Apply(s, evt)
	})
	stage.On(s.Events, func(evt stage.EntityDamagedEvent) {
		damaged = append(damaged, evt)
		ai.OnDamaged(s, evt)
	})
	stage.On(s.Events, func(evt stage.AttackStartedEvent) {
		started = append(started, evt)
	})
	s.Events.Seal()
	return s, attack, ai, movement, &damaged, &started
}

func spawnCombatPlayer(s *stage.Stage, pos stage.Vec3, hp int32) stage.EntityID {
	id := s.SpawnEntity(uuid.New(), "Player", stage.EntityPlayer, "", stage.NewTransform(pos))
	stage.Set(s.ECS, id, stage.MovementComponent{Speed: 5})
	stage.Set(s.ECS, id, stage.HealthComponent{Current: hp, Maximum: hp})
	stage.Set(s.ECS, id, stage.AttackableComponent{})
	return id
}

func spawnDefensiveCreature(s *stage.Stage, pos stage.Vec3, behavior string, hp int32) stage.EntityID {
	id := s.SpawnEntity(uuid.New(), "Rat", stage.EntityCreature, "/creatures/wildlife/rat", stage.NewTransform(pos))
	stage.Set(s.ECS, id, stage.MovementComponent{Speed: 2.5})
	stage.Set(s.ECS, id, stage.HealthComponent{Current: hp, Maximum: hp})
	stage.Set(s.ECS, id, stage.AttackableComponent{})
	stage.Set(s.ECS, id, stage.InteractableComponent{Action: stage.ActionTargetAttack, Label: "Attack", Range: 3.5})
	stage.Set(s.ECS, id, stage.AIBehaviorComponent{Behavior: behavior})
	stage.Set(s.ECS, id, stage.AIStateComponent{State: stage.AIStateIdle})
	return id
}

func TestDefensiveAIRetaliatesChasesAndDealsDamage(t *testing.T) {
	s, attack, _, movement, _, started := newCombatTestStage(t)

	playerID := spawnCombatPlayer(s, stage.Vec3{X: 10, Y: 0, Z: 10}, 100)
	ratID := spawnDefensiveCreature(s, stage.Vec3{X: 13.2, Y: 0, Z: 10}, stage.AIBehaviorDefensive, 15)

	// Player hits rat from 3.2 units away (> rat melee range 2.5, <= player range 3.5).
	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: ratID, Source: playerID, RawAmount: 5})
	s.Events.Flush()

	stateCmp, _ := stage.Get[stage.AIStateComponent](s.ECS, ratID)
	if stateCmp.State != stage.AIStateCombat {
		t.Fatalf("expected rat AIState=combat, got %q", stateCmp.State)
	}
	targetCmp, ok := stage.Get[stage.TargetComponent](s.ECS, ratID)
	if !ok || targetCmp.TargetID != playerID {
		t.Fatalf("expected rat to target player %s, got %+v", playerID, targetCmp)
	}
	if len(*started) != 1 || (*started)[0].SourceID != ratID || (*started)[0].TargetID != playerID {
		t.Fatalf("expected AttackStartedEvent from rat to player, got %+v", *started)
	}

	// Windup: immediate tick should NOT deal damage even if we force range, and at 3.2 it chases first.
	attack.Tick(s, 0.05)
	s.Events.Flush()
	playerHealth, _ := stage.Get[stage.HealthComponent](s.ECS, playerID)
	if playerHealth.Current != 100 {
		t.Fatalf("expected initial windup before counter-hit, got player HP %d", playerHealth.Current)
	}

	// Step movement + attack until rat closes from 3.2 to <= 2.5.
	for range 15 {
		movement.Tick(s, 0.05)
		attack.Tick(s, 0.05)
	}
	// Still on 1s initial windup until cooldown elapses.
	attackCmp, _ := stage.Get[stage.AttackComponent](s.ECS, ratID)
	attackCmp.LastAttackedAt = time.Now().Add(-2 * time.Second)
	attack.Tick(s, 0.05)
	s.Events.Flush()

	if playerHealth.Current != 95 {
		t.Fatalf("expected rat counter-hit to reduce player HP to 95, got %d", playerHealth.Current)
	}
}

func TestDefensiveAISticksToFirstAttacker(t *testing.T) {
	s, _, _, _, _, _ := newCombatTestStage(t)

	playerA := spawnCombatPlayer(s, stage.Vec3{X: 10, Y: 0, Z: 10}, 100)
	playerB := spawnCombatPlayer(s, stage.Vec3{X: 12, Y: 0, Z: 10}, 100)
	ratID := spawnDefensiveCreature(s, stage.Vec3{X: 11, Y: 0, Z: 10}, stage.AIBehaviorDefensive, 30)

	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: ratID, Source: playerA, RawAmount: 5})
	s.Events.Flush()
	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: ratID, Source: playerB, RawAmount: 5})
	s.Events.Flush()

	targetCmp, _ := stage.Get[stage.TargetComponent](s.ECS, ratID)
	if targetCmp.TargetID != playerA {
		t.Fatalf("expected rat to stick to first attacker %s, got %s", playerA, targetCmp.TargetID)
	}
}

func TestNonDefensiveAndLethalHitsDoNotRetaliate(t *testing.T) {
	s, _, _, _, damaged, _ := newCombatTestStage(t)
	playerID := spawnCombatPlayer(s, stage.Vec3{X: 10, Y: 0, Z: 10}, 100)

	passiveID := spawnDefensiveCreature(s, stage.Vec3{X: 11, Y: 0, Z: 10}, stage.AIBehaviorPassive, 20)
	fleeID := spawnDefensiveCreature(s, stage.Vec3{X: 11, Y: 0, Z: 11}, stage.AIBehaviorFlee, 20)
	lethalDefensiveID := spawnDefensiveCreature(s, stage.Vec3{X: 12, Y: 0, Z: 10}, stage.AIBehaviorDefensive, 5)

	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: passiveID, Source: playerID, RawAmount: 5})
	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: fleeID, Source: playerID, RawAmount: 5})
	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: lethalDefensiveID, Source: playerID, RawAmount: 5})
	s.Events.Flush()

	for _, id := range []stage.EntityID{passiveID, fleeID, lethalDefensiveID} {
		if stage.Has[stage.AttackComponent](s.ECS, id) || stage.Has[stage.TargetComponent](s.ECS, id) {
			t.Fatalf("expected entity %s not to enter combat", id)
		}
	}
	// Only passive and flee survived to emit EntityDamagedEvent; lethal hit must not emit it.
	for _, ev := range *damaged {
		if ev.EntityID == lethalDefensiveID {
			t.Fatal("expected lethal hit not to emit EntityDamagedEvent")
		}
	}
}

func TestDefensiveAIReturnsToIdleWhenTargetEscapesOrDies(t *testing.T) {
	s, attack, ai, _, _, _ := newCombatTestStage(t)

	origin := stage.SpawnOriginComponent{Position: stage.Vec3{X: 10, Y: 0, Z: 10}, Radius: 3}
	playerID := spawnCombatPlayer(s, stage.Vec3{X: 11, Y: 0, Z: 10}, 100)
	ratID := spawnDefensiveCreature(s, origin.Position, stage.AIBehaviorDefensive, 20)
	stage.Set(s.ECS, ratID, origin)

	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: ratID, Source: playerID, RawAmount: 5})
	s.Events.Flush()

	// Player escapes past ChaseRadius (10).
	playerTr, _ := stage.Get[stage.Transform](s.ECS, playerID)
	playerTr.Position = stage.Vec3{X: 30, Y: 0, Z: 10}

	attack.Tick(s, 0.05)
	s.Events.Flush()
	if stage.Has[stage.AttackComponent](s.ECS, ratID) {
		t.Fatal("expected rat AttackComponent removed when target escaped ChaseRadius")
	}

	ai.Tick(s, 0.05)
	stateCmp, _ := stage.Get[stage.AIStateComponent](s.ECS, ratID)
	if stateCmp.State != stage.AIStateIdle {
		t.Fatalf("expected rat to return to AIStateIdle after combat ended, got %q", stateCmp.State)
	}

	// Next wander cycle stays inside SpawnOriginComponent.
	stateCmp.StateSince = time.Now().Add(-time.Hour)
	stateCmp.StateDuration = 0
	ai.Tick(s, 0.05)
	mc, _ := stage.Get[stage.MovementComponent](s.ECS, ratID)
	if len(mc.Path) != 1 || distXZ(mc.Path[0], origin.Position) > float64(origin.Radius)+1e-9 {
		t.Fatalf("expected rat to resume wandering within spawn origin radius, got path=%+v", mc.Path)
	}
}
