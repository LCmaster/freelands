package combat

import (
	"math"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/world"
	"github.com/google/uuid"
)

func spawnAICreature(s *stage.Stage, pos spatial.Vec3, origin *stage.SpawnOriginComponent) ecs.EntityID {
	id := s.SpawnEntity(uuid.New(), "Creature", stage.EntityCreature, "", spatial.NewTransform(pos))
	ecs.Set(s.ECS, id, stage.MovementComponent{Speed: 2.5})
	ecs.Set(s.ECS, id, stage.AIBehaviorComponent{Behavior: stage.AIBehaviorPassive})
	ecs.Set(s.ECS, id, stage.AIStateComponent{State: stage.AIStateIdle})
	if origin != nil {
		ecs.Set(s.ECS, id, *origin)
	}
	return id
}

func distXZ(a, b spatial.Vec3) float64 {
	return math.Hypot(a.X-b.X, a.Z-b.Z)
}

func TestAIWanderRespectsSpawnOriginRadius(t *testing.T) {
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	ai := NewAI(NewAttack())
	origin := stage.SpawnOriginComponent{
		Position: spatial.Vec3{X: 15, Y: 0, Z: 15},
		Radius:   3,
	}
	id := spawnAICreature(s, origin.Position, &origin)

	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, id)
	state, _ := ecs.Get[stage.AIStateComponent](s.ECS, id)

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
		Position: spatial.Vec3{X: 5, Y: 0, Z: 10},
		Radius:   10,
	}
	id := spawnAICreature(s, origin.Position, &origin)

	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, id)
	state, _ := ecs.Get[stage.AIStateComponent](s.ECS, id)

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

	center := spatial.Vec3{X: 20, Y: 0, Z: 20}
	noOriginID := spawnAICreature(s, center, nil)
	zeroRadiusID := spawnAICreature(s, center, &stage.SpawnOriginComponent{
		Position: center,
		Radius:   0,
	})

	for _, tc := range []struct {
		name string
		id   ecs.EntityID
	}{
		{name: "no_origin", id: noOriginID},
		{name: "zero_radius", id: zeroRadiusID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mc, _ := ecs.Get[stage.MovementComponent](s.ECS, tc.id)
			state, _ := ecs.Get[stage.AIStateComponent](s.ECS, tc.id)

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

func newCombatTestStage(t *testing.T) (*stage.Stage, *Attack, *AI, *world.Movement, *[]stage.EntityDamagedEvent, *[]stage.AttackStartedEvent) {
	t.Helper()
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	s.Events = stage.NewEventBus()
	attack := NewAttack()
	ai := NewAI(attack)
	movement := world.NewMovement()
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

func spawnCombatPlayer(s *stage.Stage, pos spatial.Vec3, hp int32) ecs.EntityID {
	id := s.SpawnEntity(uuid.New(), "Player", stage.EntityPlayer, "", spatial.NewTransform(pos))
	ecs.Set(s.ECS, id, stage.MovementComponent{Speed: 5})
	ecs.Set(s.ECS, id, stage.HealthComponent{Current: hp, Maximum: hp})
	ecs.Set(s.ECS, id, stage.AttackableComponent{})
	return id
}

func spawnDefensiveCreature(s *stage.Stage, pos spatial.Vec3, behavior string, hp int32) ecs.EntityID {
	id := s.SpawnEntity(uuid.New(), "Rat", stage.EntityCreature, "/creatures/wildlife/rat", spatial.NewTransform(pos))
	ecs.Set(s.ECS, id, stage.MovementComponent{Speed: 2.5})
	ecs.Set(s.ECS, id, stage.HealthComponent{Current: hp, Maximum: hp})
	ecs.Set(s.ECS, id, stage.AttackableComponent{})
	ecs.Set(s.ECS, id, stage.InteractableComponent{Action: stage.ActionTargetAttack, Label: "Attack", Range: 3.5})
	ecs.Set(s.ECS, id, stage.AIBehaviorComponent{Behavior: behavior})
	ecs.Set(s.ECS, id, stage.AIStateComponent{State: stage.AIStateIdle})
	return id
}

func TestDefensiveAIRetaliatesChasesAndDealsDamage(t *testing.T) {
	s, attack, _, movement, _, started := newCombatTestStage(t)

	playerID := spawnCombatPlayer(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 100)
	ratID := spawnDefensiveCreature(s, spatial.Vec3{X: 13.2, Y: 0, Z: 10}, stage.AIBehaviorDefensive, 15)

	// Player hits rat from 3.2 units away (> rat melee range 2.5, <= player range 3.5).
	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: ratID, Source: playerID, RawAmount: 5})
	s.Events.Flush()

	stateCmp, _ := ecs.Get[stage.AIStateComponent](s.ECS, ratID)
	if stateCmp.State != stage.AIStateCombat {
		t.Fatalf("expected rat AIState=combat, got %q", stateCmp.State)
	}
	targetCmp, ok := ecs.Get[stage.TargetComponent](s.ECS, ratID)
	if !ok || targetCmp.TargetID != playerID {
		t.Fatalf("expected rat to target player %s, got %+v", playerID, targetCmp)
	}
	if len(*started) != 1 || (*started)[0].SourceID != ratID || (*started)[0].TargetID != playerID {
		t.Fatalf("expected AttackStartedEvent from rat to player, got %+v", *started)
	}

	// Windup: immediate tick should NOT deal damage even if we force range, and at 3.2 it chases first.
	attack.Tick(s, 0.05)
	s.Events.Flush()
	playerHealth, _ := ecs.Get[stage.HealthComponent](s.ECS, playerID)
	if playerHealth.Current != 100 {
		t.Fatalf("expected initial windup before counter-hit, got player HP %d", playerHealth.Current)
	}

	// Step movement + attack until rat closes from 3.2 to <= 2.5.
	for range 15 {
		movement.Tick(s, 0.05)
		attack.Tick(s, 0.05)
	}
	// Still on 1s initial windup until cooldown elapses.
	ecs.Set(s.ECS, ratID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-2 * time.Second)})
	attack.Tick(s, 0.05)
	s.Events.Flush()

	if playerHealth.Current != 95 {
		t.Fatalf("expected rat counter-hit to reduce player HP to 95, got %d", playerHealth.Current)
	}
}

func TestDefensiveAISticksToFirstAttacker(t *testing.T) {
	s, _, _, _, _, _ := newCombatTestStage(t)

	playerA := spawnCombatPlayer(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 100)
	playerB := spawnCombatPlayer(s, spatial.Vec3{X: 12, Y: 0, Z: 10}, 100)
	ratID := spawnDefensiveCreature(s, spatial.Vec3{X: 11, Y: 0, Z: 10}, stage.AIBehaviorDefensive, 30)

	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: ratID, Source: playerA, RawAmount: 5})
	s.Events.Flush()
	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: ratID, Source: playerB, RawAmount: 5})
	s.Events.Flush()

	targetCmp, _ := ecs.Get[stage.TargetComponent](s.ECS, ratID)
	if targetCmp.TargetID != playerA {
		t.Fatalf("expected rat to stick to first attacker %s, got %s", playerA, targetCmp.TargetID)
	}
}

func TestNonDefensiveAndLethalHitsDoNotRetaliate(t *testing.T) {
	s, _, _, _, damaged, _ := newCombatTestStage(t)
	playerID := spawnCombatPlayer(s, spatial.Vec3{X: 10, Y: 0, Z: 10}, 100)

	passiveID := spawnDefensiveCreature(s, spatial.Vec3{X: 11, Y: 0, Z: 10}, stage.AIBehaviorPassive, 20)
	fleeID := spawnDefensiveCreature(s, spatial.Vec3{X: 11, Y: 0, Z: 11}, stage.AIBehaviorFlee, 20)
	lethalDefensiveID := spawnDefensiveCreature(s, spatial.Vec3{X: 12, Y: 0, Z: 10}, stage.AIBehaviorDefensive, 5)

	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: passiveID, Source: playerID, RawAmount: 5})
	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: fleeID, Source: playerID, RawAmount: 5})
	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: lethalDefensiveID, Source: playerID, RawAmount: 5})
	s.Events.Flush()

	for _, id := range []ecs.EntityID{passiveID, fleeID, lethalDefensiveID} {
		if ecs.Has[stage.AttackComponent](s.ECS, id) || ecs.Has[stage.TargetComponent](s.ECS, id) {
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

	origin := stage.SpawnOriginComponent{Position: spatial.Vec3{X: 10, Y: 0, Z: 10}, Radius: 3}
	playerID := spawnCombatPlayer(s, spatial.Vec3{X: 11, Y: 0, Z: 10}, 100)
	ratID := spawnDefensiveCreature(s, origin.Position, stage.AIBehaviorDefensive, 20)
	ecs.Set(s.ECS, ratID, origin)

	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: ratID, Source: playerID, RawAmount: 5})
	s.Events.Flush()

	// Player escapes past ChaseRadius (10).
	playerTr, _ := ecs.Get[spatial.Transform](s.ECS, playerID)
	playerTr.Position = spatial.Vec3{X: 30, Y: 0, Z: 10}

	attack.Tick(s, 0.05)
	s.Events.Flush()
	if ecs.Has[stage.AttackComponent](s.ECS, ratID) {
		t.Fatal("expected rat AttackComponent removed when target escaped ChaseRadius")
	}

	ai.Tick(s, 0.05)
	stateCmp, _ := ecs.Get[stage.AIStateComponent](s.ECS, ratID)
	if stateCmp.State != stage.AIStateIdle {
		t.Fatalf("expected rat to return to AIStateIdle after combat ended, got %q", stateCmp.State)
	}

	// Next wander cycle stays inside SpawnOriginComponent.
	stateCmp.StateSince = time.Now().Add(-time.Hour)
	stateCmp.StateDuration = 0
	ai.Tick(s, 0.05)
	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, ratID)
	if len(mc.Path) != 1 || distXZ(mc.Path[0], origin.Position) > float64(origin.Radius)+1e-9 {
		t.Fatalf("expected rat to resume wandering within spawn origin radius, got path=%+v", mc.Path)
	}
}

func TestFleeAIBoltsAwayFromAttackerAndCalmsDown(t *testing.T) {
	s, _, ai, movement, _, _ := newCombatTestStage(t)

	origin := stage.SpawnOriginComponent{Position: spatial.Vec3{X: 20, Y: 0, Z: 20}, Radius: 4}
	playerID := spawnCombatPlayer(s, spatial.Vec3{X: 18, Y: 0, Z: 20}, 100)
	rabbitID := spawnDefensiveCreature(s, origin.Position, stage.AIBehaviorFlee, 20)
	ecs.Set(s.ECS, rabbitID, origin)
	ecs.Set(s.ECS, rabbitID, stage.MovementComponent{Speed: 2.0})

	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: rabbitID, Source: playerID, RawAmount: 5})
	s.Events.Flush()

	stateCmp, _ := ecs.Get[stage.AIStateComponent](s.ECS, rabbitID)
	if stateCmp.State != stage.AIStateFlee {
		t.Fatalf("expected rabbit AIState=flee, got %q", stateCmp.State)
	}
	if ecs.Has[stage.AttackComponent](s.ECS, rabbitID) || ecs.Has[stage.TargetComponent](s.ECS, rabbitID) {
		t.Fatal("expected fleeing rabbit not to enter Attack/Target combat")
	}
	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, rabbitID)
	if mc.Speed != 2.0 {
		t.Fatalf("expected rabbit speed unchanged at 2.0, got %v", mc.Speed)
	}
	if len(mc.Path) != 1 || math.Abs(mc.Path[0].X-30) > 1e-6 || math.Abs(mc.Path[0].Z-20) > 1e-6 {
		t.Fatalf("expected rabbit to flee 10 units east to (30, 20), got %+v", mc.Path)
	}

	// Step movement until rabbit arrives at escape destination, then AI.Tick calms it to idle.
	for range 120 {
		movement.Tick(s, 0.05)
		ai.Tick(s, 0.05)
		if stateCmp.State == stage.AIStateIdle {
			break
		}
	}
	if stateCmp.State != stage.AIStateIdle {
		t.Fatalf("expected rabbit to return to AIStateIdle after finishing flee burst, got %q", stateCmp.State)
	}

	// Subsequent wander picks a point back inside SpawnOriginComponent radius.
	stateCmp.StateSince = time.Now().Add(-time.Hour)
	stateCmp.StateDuration = 0
	ai.Tick(s, 0.05)
	if len(mc.Path) != 1 || distXZ(mc.Path[0], origin.Position) > float64(origin.Radius)+1e-9 {
		t.Fatalf("expected calmed rabbit to wander within SpawnOrigin radius %d of %v, got %+v", origin.Radius, origin.Position, mc.Path)
	}
}

func TestFleeAIRefreshesBurstWhenHitAgain(t *testing.T) {
	s, _, _, _, _, _ := newCombatTestStage(t)

	attackerWest := spawnCombatPlayer(s, spatial.Vec3{X: 18, Y: 0, Z: 20}, 100)
	attackerNorth := spawnCombatPlayer(s, spatial.Vec3{X: 20, Y: 0, Z: 18}, 100)
	rabbitID := spawnDefensiveCreature(s, spatial.Vec3{X: 20, Y: 0, Z: 20}, stage.AIBehaviorFlee, 30)
	ecs.Set(s.ECS, rabbitID, stage.MovementComponent{Speed: 2.0})

	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: rabbitID, Source: attackerWest, RawAmount: 5})
	s.Events.Flush()
	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, rabbitID)
	if len(mc.Path) != 1 || math.Abs(mc.Path[0].X-30) > 1e-6 || math.Abs(mc.Path[0].Z-20) > 1e-6 {
		t.Fatalf("expected initial east flee path (30, 20), got %+v", mc.Path)
	}

	// Hit again from the north while still fleeing -> refreshes burst south to (20, 30).
	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: rabbitID, Source: attackerNorth, RawAmount: 5})
	s.Events.Flush()
	if len(mc.Path) != 1 || math.Abs(mc.Path[0].X-20) > 1e-6 || math.Abs(mc.Path[0].Z-30) > 1e-6 {
		t.Fatalf("expected refreshed south flee path (20, 30), got %+v", mc.Path)
	}
}

func TestFleeAIDeflectsAlongWallsWhenCornered(t *testing.T) {
	s, _, _, _, _, _ := newCombatTestStage(t)

	// Rabbit cornered near (0.5, 0.5); attacker at (2.5, 2.5) pushes straight into the corner (0, 0).
	playerID := spawnCombatPlayer(s, spatial.Vec3{X: 2.5, Y: 0, Z: 2.5}, 100)
	rabbitPos := spatial.Vec3{X: 0.5, Y: 0, Z: 0.5}
	rabbitID := spawnDefensiveCreature(s, rabbitPos, stage.AIBehaviorFlee, 20)
	ecs.Set(s.ECS, rabbitID, stage.MovementComponent{Speed: 2.0})

	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: rabbitID, Source: playerID, RawAmount: 5})
	s.Events.Flush()

	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, rabbitID)
	if len(mc.Path) != 1 {
		t.Fatalf("expected flee path when cornered, got %+v", mc.Path)
	}
	dest := mc.Path[0]
	if !s.IsInBounds(dest) {
		t.Fatalf("expected deflected flee destination %v inside stage bounds", dest)
	}
	if travel := distXZ(dest, rabbitPos); travel < defaultFleeDistance*0.5-1e-6 {
		t.Fatalf("expected corner deflection to travel >= %.1f units away from corner %v, got %.2f (%v)", defaultFleeDistance*0.5, rabbitPos, travel, dest)
	}
}

func TestFleeAILethalHitDoesNotFlee(t *testing.T) {
	s, _, _, _, _, _ := newCombatTestStage(t)

	playerID := spawnCombatPlayer(s, spatial.Vec3{X: 18, Y: 0, Z: 20}, 100)
	rabbitID := spawnDefensiveCreature(s, spatial.Vec3{X: 20, Y: 0, Z: 20}, stage.AIBehaviorFlee, 5)
	ecs.Set(s.ECS, rabbitID, stage.MovementComponent{Speed: 2.0})

	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: rabbitID, Source: playerID, RawAmount: 5})
	s.Events.Flush()

	if !ecs.Has[stage.DeathComponent](s.ECS, rabbitID) {
		t.Fatal("expected rabbit dead after lethal hit")
	}
	stateCmp, _ := ecs.Get[stage.AIStateComponent](s.ECS, rabbitID)
	if stateCmp.State == stage.AIStateFlee {
		t.Fatal("expected dead rabbit not to enter AIStateFlee")
	}
	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, rabbitID)
	if len(mc.Path) != 0 {
		t.Fatalf("expected dead rabbit path cleared, got %+v", mc.Path)
	}
}

func spawnAggressiveCreature(
	s *stage.Stage,
	pos spatial.Vec3,
	archID string,
	origin *stage.SpawnOriginComponent,
	detectionRange, leashRange float64,
) ecs.EntityID {
	id := s.SpawnEntity(uuid.New(), "AggressiveCreature", stage.EntityCreature, archID, spatial.NewTransform(pos))
	ecs.Set(s.ECS, id, stage.MovementComponent{Speed: 3.5})
	ecs.Set(s.ECS, id, stage.HealthComponent{Current: 40, Maximum: 40})
	ecs.Set(s.ECS, id, stage.AttackableComponent{})
	ecs.Set(s.ECS, id, stage.InteractableComponent{Action: stage.ActionTargetAttack, Label: "Attack", Range: 3.5})
	ecs.Set(s.ECS, id, stage.AttackStatsComponent{
		Damage:   8,
		Range:    2.2,
		Cooldown: stage.Duration(1200 * time.Millisecond),
	})
	ecs.Set(s.ECS, id, stage.AIBehaviorComponent{
		Behavior:       stage.AIBehaviorAggressive,
		DetectionRange: detectionRange,
		LeashRange:     leashRange,
	})
	ecs.Set(s.ECS, id, stage.AIStateComponent{State: stage.AIStateIdle})
	if origin != nil {
		ecs.Set(s.ECS, id, *origin)
	}
	return id
}

func TestAggressiveAIDoesNotAcquireOutsideDetectionRange(t *testing.T) {
	s, _, ai, _, _, started := newCombatTestStage(t)

	origin := stage.SpawnOriginComponent{Position: spatial.Vec3{X: 20, Y: 0, Z: 20}, Radius: 5}
	wolfID := spawnAggressiveCreature(s, origin.Position, "/creatures/wildlife/wolf", &origin, 8, 16)
	spawnCombatPlayer(s, spatial.Vec3{X: 28.5, Y: 0, Z: 20}, 100) // 8.5 > detection range 8

	ai.Tick(s, 0.05)
	s.Events.Flush()

	if ecs.Has[stage.AttackComponent](s.ECS, wolfID) || ecs.Has[stage.TargetComponent](s.ECS, wolfID) {
		t.Fatal("expected creature not to acquire target outside detection range")
	}
	if len(*started) != 0 {
		t.Fatalf("expected no AttackStartedEvent, got %+v", *started)
	}
	stateCmp, _ := ecs.Get[stage.AIStateComponent](s.ECS, wolfID)
	if stateCmp.State == stage.AIStateCombat {
		t.Fatal("expected creature not to enter combat state")
	}
}

func TestAggressiveAIAcquiresPursuesAndAttacksWithConfiguredStats(t *testing.T) {
	s, attack, ai, movement, _, started := newCombatTestStage(t)

	origin := stage.SpawnOriginComponent{Position: spatial.Vec3{X: 20, Y: 0, Z: 20}, Radius: 5}
	wolfID := spawnAggressiveCreature(s, origin.Position, "/creatures/wildlife/wolf", &origin, 8, 16)
	playerID := spawnCombatPlayer(s, spatial.Vec3{X: 25, Y: 0, Z: 20}, 100) // dist 5 <= detection 8, > attack range 2.2

	// Start in AIStateWander with an active wander path to verify wandering stops on aggro.
	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, wolfID)
	mc.Path = []spatial.Vec3{{X: 16, Y: 0, Z: 20}}
	mc.NextWaypoint = 0
	stateCmp, _ := ecs.Get[stage.AIStateComponent](s.ECS, wolfID)
	stateCmp.State = stage.AIStateWander

	ai.Tick(s, 0.05)
	s.Events.Flush()

	if stateCmp.State != stage.AIStateCombat {
		t.Fatalf("expected wandering aggressive creature to enter combat, got %q", stateCmp.State)
	}
	targetCmp, ok := ecs.Get[stage.TargetComponent](s.ECS, wolfID)
	if !ok || targetCmp.TargetID != playerID {
		t.Fatalf("expected target %s, got %+v", playerID, targetCmp)
	}
	if len(*started) != 1 || (*started)[0].SourceID != wolfID || (*started)[0].TargetID != playerID {
		t.Fatalf("expected 1 AttackStartedEvent, got %+v", *started)
	}

	// Step movement and attack until creature closes from 5.0 into 2.2 range.
	for range 25 {
		ai.Tick(s, 0.05)
		movement.Tick(s, 0.05)
		attack.Tick(s, 0.05)
	}
	s.Events.Flush()

	// Configured cooldown is 1.2s: at 1.05s (< 1.2s), it must NOT hit yet.
	ecs.Set(s.ECS, wolfID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-1050 * time.Millisecond)})
	attack.Tick(s, 0.05)
	s.Events.Flush()

	playerHealth, _ := ecs.Get[stage.HealthComponent](s.ECS, playerID)
	if playerHealth.Current != 100 {
		t.Fatalf("expected no hit before 1.2s configured cooldown, got player HP %d", playerHealth.Current)
	}

	// After 1.2s cooldown elapses, creature hits for configured damage 8.
	ecs.Set(s.ECS, wolfID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-1250 * time.Millisecond)})
	attack.Tick(s, 0.05)
	s.Events.Flush()

	if playerHealth.Current != 92 {
		t.Fatalf("expected wolf hit to deal 8 damage (HP 100 -> 92), got %d", playerHealth.Current)
	}
}

func TestAggressiveAIIgnoresInvalidAndDeadTargets(t *testing.T) {
	s, _, ai, _, _, started := newCombatTestStage(t)

	origin := stage.SpawnOriginComponent{Position: spatial.Vec3{X: 20, Y: 0, Z: 20}, Radius: 5}
	wolfID := spawnAggressiveCreature(s, origin.Position, "/creatures/wildlife/wolf", &origin, 8, 16)

	// Dead player inside detection range.
	deadPlayer := spawnCombatPlayer(s, spatial.Vec3{X: 21, Y: 0, Z: 20}, 0)
	ecs.Set(s.ECS, deadPlayer, stage.DeathComponent{})

	// Non-attackable player inside detection range.
	unattackablePlayer := s.SpawnEntity(uuid.New(), "InvulnPlayer", stage.EntityPlayer, "", spatial.NewTransform(spatial.Vec3{X: 22, Y: 0, Z: 20}))
	ecs.Set(s.ECS, unattackablePlayer, stage.HealthComponent{Current: 100, Maximum: 100})

	// NPC inside detection range.
	npcID := s.SpawnEntity(uuid.New(), "Guard", stage.EntityNPC, "/characters/humanoids/guards/town_guard", spatial.NewTransform(spatial.Vec3{X: 19, Y: 0, Z: 20}))
	ecs.Set(s.ECS, npcID, stage.AttackableComponent{})

	// Another attackable creature inside detection range.
	spawnDefensiveCreature(s, spatial.Vec3{X: 20, Y: 0, Z: 22}, stage.AIBehaviorPassive, 20)

	ai.Tick(s, 0.05)
	s.Events.Flush()

	if ecs.Has[stage.AttackComponent](s.ECS, wolfID) || ecs.Has[stage.TargetComponent](s.ECS, wolfID) {
		t.Fatal("expected aggressive creature to ignore dead/non-attackable/non-player targets")
	}
	if len(*started) != 0 {
		t.Fatalf("expected 0 AttackStartedEvents, got %+v", *started)
	}
}

func TestAggressiveAIDoesNotJuggleTargets(t *testing.T) {
	s, _, ai, _, _, _ := newCombatTestStage(t)

	origin := stage.SpawnOriginComponent{Position: spatial.Vec3{X: 20, Y: 0, Z: 20}, Radius: 5}
	wolfID := spawnAggressiveCreature(s, origin.Position, "/creatures/wildlife/wolf", &origin, 8, 16)
	playerA := spawnCombatPlayer(s, spatial.Vec3{X: 25, Y: 0, Z: 20}, 100)

	ai.Tick(s, 0.05)
	s.Events.Flush()

	targetCmp, _ := ecs.Get[stage.TargetComponent](s.ECS, wolfID)
	if targetCmp.TargetID != playerA {
		t.Fatalf("expected initial target playerA %s, got %s", playerA, targetCmp.TargetID)
	}

	// Closer player B enters detection range and even damages the wolf; wolf keeps player A.
	playerB := spawnCombatPlayer(s, spatial.Vec3{X: 21, Y: 0, Z: 20}, 100)
	ai.Tick(s, 0.05)
	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: wolfID, Source: playerB, RawAmount: 5})
	s.Events.Flush()

	targetCmp, _ = ecs.Get[stage.TargetComponent](s.ECS, wolfID)
	if targetCmp.TargetID != playerA {
		t.Fatalf("expected creature to keep target playerA %s without juggling to %s, got %s", playerA, playerB, targetCmp.TargetID)
	}
}

func TestAggressiveAIDisengagesOnLeashReturnsHomeAndResumesWandering(t *testing.T) {
	s, attack, ai, movement, _, _ := newCombatTestStage(t)

	var stopped []stage.AttackStoppedEvent
	s2 := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	s2.Events = stage.NewEventBus()
	damage := NewDamage()
	stage.On(s2.Events, func(evt stage.DamageEvent) {
		damage.Apply(s2, evt)
	})
	stage.On(s2.Events, func(evt stage.EntityDamagedEvent) {
		ai.OnDamaged(s2, evt)
	})
	stage.On(s2.Events, func(evt stage.AttackStoppedEvent) {
		stopped = append(stopped, evt)
	})
	s2.Events.Seal()
	_ = s

	origin := stage.SpawnOriginComponent{Position: spatial.Vec3{X: 20, Y: 0, Z: 20}, Radius: 4}
	wolfID := spawnAggressiveCreature(s2, origin.Position, "/creatures/wildlife/wolf", &origin, 8, 12)
	playerID := spawnCombatPlayer(s2, spatial.Vec3{X: 26, Y: 0, Z: 20}, 100)

	ai.Tick(s2, 0.05)
	s2.Events.Flush()

	// Chase player partway toward X=26.
	for range 20 {
		ai.Tick(s2, 0.05)
		movement.Tick(s2, 0.05)
		attack.Tick(s2, 0.05)
	}
	s2.Events.Flush()

	wolfTr, _ := ecs.Get[spatial.Transform](s2.ECS, wolfID)
	if wolfTr.Position.X <= origin.Position.X+1 {
		t.Fatalf("expected wolf to have chased east away from origin, got pos=%v", wolfTr.Position)
	}

	// Player moves beyond leash distance (12) from origin (20, 20) -> X=33.
	playerTr, _ := ecs.Get[spatial.Transform](s2.ECS, playerID)
	playerTr.Position = spatial.Vec3{X: 33, Y: 0, Z: 20}

	ai.Tick(s2, 0.05)
	s2.Events.Flush()

	if ecs.Has[stage.AttackComponent](s2.ECS, wolfID) || ecs.Has[stage.TargetComponent](s2.ECS, wolfID) {
		t.Fatal("expected AttackComponent and TargetComponent removed on leash break")
	}
	if len(stopped) != 1 || stopped[0].SourceID != wolfID || stopped[0].TargetID != playerID {
		t.Fatalf("expected 1 AttackStoppedEvent on leash break, got %+v", stopped)
	}
	stateCmp, _ := ecs.Get[stage.AIStateComponent](s2.ECS, wolfID)
	if stateCmp.State != stage.AIStateReturn {
		t.Fatalf("expected AIStateReturn after leash break, got %q", stateCmp.State)
	}
	mc, _ := ecs.Get[stage.MovementComponent](s2.ECS, wolfID)
	if len(mc.Path) != 1 || distXZ(mc.Path[0], origin.Position) > 1e-6 {
		t.Fatalf("expected return path to spawn origin %v, got %+v", origin.Position, mc.Path)
	}

	// Moving player back near returning wolf must not re-engage mid-return.
	playerTr.Position = spatial.Vec3{X: wolfTr.Position.X + 1, Y: 0, Z: 20}
	ai.Tick(s2, 0.05)
	s2.Events.Flush()
	if stateCmp.State != stage.AIStateReturn || ecs.Has[stage.AttackComponent](s2.ECS, wolfID) {
		t.Fatalf("expected returning creature not to re-engage mid-return, state=%q", stateCmp.State)
	}

	// Move player out of detection range and step wolf back home.
	playerTr.Position = spatial.Vec3{X: 39, Y: 0, Z: 39}
	for range 80 {
		movement.Tick(s2, 0.05)
		ai.Tick(s2, 0.05)
		if stateCmp.State == stage.AIStateIdle {
			break
		}
	}
	if stateCmp.State != stage.AIStateIdle {
		t.Fatalf("expected creature to reach AIStateIdle after returning home, got %q", stateCmp.State)
	}
	if d := distXZ(wolfTr.Position, origin.Position); d > 0.1 {
		t.Fatalf("expected creature returned to spawn origin %v, got %v (dist=%.4f)", origin.Position, wolfTr.Position, d)
	}

	// Once idle timer expires, creature resumes wandering within SpawnOrigin radius.
	stateCmp.StateSince = time.Now().Add(-time.Hour)
	stateCmp.StateDuration = 0
	ai.Tick(s2, 0.05)
	if stateCmp.State != stage.AIStateWander {
		t.Fatalf("expected creature to resume AIStateWander, got %q", stateCmp.State)
	}
	if len(mc.Path) != 1 || distXZ(mc.Path[0], origin.Position) > float64(origin.Radius)+1e-9 {
		t.Fatalf("expected resumed wander inside radius %d of %v, got %+v", origin.Radius, origin.Position, mc.Path)
	}
}

func TestAggressiveAIIsArchetypeAgnostic(t *testing.T) {
	s, _, ai, _, _, _ := newCombatTestStage(t)

	origin := stage.SpawnOriginComponent{Position: spatial.Vec3{X: 20, Y: 0, Z: 20}, Radius: 4}
	boarID := spawnAggressiveCreature(s, origin.Position, "/creatures/wildlife/boar", &origin, 7, 14)
	playerID := spawnCombatPlayer(s, spatial.Vec3{X: 24, Y: 0, Z: 20}, 100)

	ai.Tick(s, 0.05)
	s.Events.Flush()

	targetCmp, ok := ecs.Get[stage.TargetComponent](s.ECS, boarID)
	if !ok || targetCmp.TargetID != playerID {
		t.Fatalf("expected non-wolf aggressive archetype to acquire player %s, got %+v", playerID, targetCmp)
	}
}

func TestPassiveCreatureDoesNotAggroWithinDetectionRange(t *testing.T) {
	s, _, ai, _, _, started := newCombatTestStage(t)

	passiveID := spawnDefensiveCreature(s, spatial.Vec3{X: 20, Y: 0, Z: 20}, stage.AIBehaviorPassive, 20)
	ecs.Set(s.ECS, passiveID, stage.AIBehaviorComponent{
		Behavior:       stage.AIBehaviorPassive,
		DetectionRange: 8,
		LeashRange:     16,
	})
	spawnCombatPlayer(s, spatial.Vec3{X: 22, Y: 0, Z: 20}, 100)

	ai.Tick(s, 0.05)
	s.Events.Flush()

	if ecs.Has[stage.AttackComponent](s.ECS, passiveID) || len(*started) != 0 {
		t.Fatal("expected passive creature not to aggro on nearby player")
	}
}

func TestAggressiveAIAttackedWhileReturningStaysInReturnUntilHome(t *testing.T) {
	s, attack, ai, movement, _, _ := newCombatTestStage(t)

	origin := stage.SpawnOriginComponent{Position: spatial.Vec3{X: 20, Y: 0, Z: 20}, Radius: 4}
	wolfID := spawnAggressiveCreature(s, origin.Position, "/creatures/wildlife/wolf", &origin, 8, 12)
	playerID := spawnCombatPlayer(s, spatial.Vec3{X: 26, Y: 0, Z: 20}, 100)

	ai.Tick(s, 0.05)
	s.Events.Flush()
	for range 20 {
		ai.Tick(s, 0.05)
		movement.Tick(s, 0.05)
		attack.Tick(s, 0.05)
	}
	s.Events.Flush()

	// Break leash to enter AIStateReturn.
	playerTr, _ := ecs.Get[spatial.Transform](s.ECS, playerID)
	playerTr.Position = spatial.Vec3{X: 33, Y: 0, Z: 20}
	ai.Tick(s, 0.05)
	s.Events.Flush()

	stateCmp, _ := ecs.Get[stage.AIStateComponent](s.ECS, wolfID)
	if stateCmp.State != stage.AIStateReturn {
		t.Fatalf("expected AIStateReturn after leash break, got %q", stateCmp.State)
	}

	// Non-lethal hit while returning reduces HP, does not re-engage, and preserves return path.
	playerTr.Position = spatial.Vec3{X: 21, Y: 0, Z: 20}
	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: wolfID, Source: playerID, RawAmount: 10})
	s.Events.Flush()

	hc, _ := ecs.Get[stage.HealthComponent](s.ECS, wolfID)
	if hc.Current != 30 {
		t.Fatalf("expected wolf HP reduced to 30, got %d", hc.Current)
	}
	if stateCmp.State != stage.AIStateReturn {
		t.Fatalf("expected wolf to stay in AIStateReturn when hit while returning, got %q", stateCmp.State)
	}
	if ecs.Has[stage.AttackComponent](s.ECS, wolfID) || ecs.Has[stage.TargetComponent](s.ECS, wolfID) {
		t.Fatal("expected returning wolf not to re-engage when hit")
	}
	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, wolfID)
	if len(mc.Path) != 1 || distXZ(mc.Path[0], origin.Position) > 1e-6 {
		t.Fatalf("expected return path preserved toward %v, got %+v", origin.Position, mc.Path)
	}

	// Lethal hit while returning applies DeathComponent and clears movement path.
	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: wolfID, Source: playerID, RawAmount: 30})
	s.Events.Flush()
	if !ecs.Has[stage.DeathComponent](s.ECS, wolfID) {
		t.Fatal("expected wolf to die from lethal hit during return")
	}
	if len(mc.Path) != 0 {
		t.Fatalf("expected dead wolf path cleared, got %+v", mc.Path)
	}
}

func TestAggressiveAITargetDiesWhilePursuingReturnsHome(t *testing.T) {
	s, attack, ai, movement, _, _ := newCombatTestStage(t)

	origin := stage.SpawnOriginComponent{Position: spatial.Vec3{X: 20, Y: 0, Z: 20}, Radius: 4}
	wolfID := spawnAggressiveCreature(s, origin.Position, "/creatures/wildlife/wolf", &origin, 8, 16)
	playerID := spawnCombatPlayer(s, spatial.Vec3{X: 26, Y: 0, Z: 20}, 100)

	ai.Tick(s, 0.05)
	s.Events.Flush()
	for range 15 {
		ai.Tick(s, 0.05)
		movement.Tick(s, 0.05)
		attack.Tick(s, 0.05)
	}
	s.Events.Flush()

	// Kill player while wolf is chasing away from SpawnOrigin.
	s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: playerID, Source: wolfID, RawAmount: 100})
	s.Events.Flush()
	if !ecs.Has[stage.DeathComponent](s.ECS, playerID) {
		t.Fatal("expected player dead")
	}

	attack.Tick(s, 0.05)
	s.Events.Flush()
	ai.Tick(s, 0.05)

	if ecs.Has[stage.AttackComponent](s.ECS, wolfID) || ecs.Has[stage.TargetComponent](s.ECS, wolfID) {
		t.Fatal("expected wolf Attack/Target components cleaned up after target death")
	}
	stateCmp, _ := ecs.Get[stage.AIStateComponent](s.ECS, wolfID)
	if stateCmp.State != stage.AIStateReturn {
		t.Fatalf("expected wolf to enter AIStateReturn after target dies, got %q", stateCmp.State)
	}

	for range 80 {
		movement.Tick(s, 0.05)
		ai.Tick(s, 0.05)
		if stateCmp.State == stage.AIStateIdle {
			break
		}
	}
	if stateCmp.State != stage.AIStateIdle {
		t.Fatalf("expected wolf to reach AIStateIdle at home, got %q", stateCmp.State)
	}
	wolfTr, _ := ecs.Get[spatial.Transform](s.ECS, wolfID)
	if d := distXZ(wolfTr.Position, origin.Position); d > 0.1 {
		t.Fatalf("expected wolf returned to SpawnOrigin %v, got %v (dist=%.4f)", origin.Position, wolfTr.Position, d)
	}

	stateCmp.StateSince = time.Now().Add(-time.Hour)
	stateCmp.StateDuration = 0
	ai.Tick(s, 0.05)
	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, wolfID)
	if stateCmp.State != stage.AIStateWander || len(mc.Path) != 1 || distXZ(mc.Path[0], origin.Position) > float64(origin.Radius)+1e-9 {
		t.Fatalf("expected wolf to resume wandering within origin radius %d, state=%q path=%+v", origin.Radius, stateCmp.State, mc.Path)
	}
}

func TestAggressiveAITargetRemovedReturnsHome(t *testing.T) {
	s, attack, ai, movement, _, _ := newCombatTestStage(t)

	origin := stage.SpawnOriginComponent{Position: spatial.Vec3{X: 20, Y: 0, Z: 20}, Radius: 4}
	wolfID := spawnAggressiveCreature(s, origin.Position, "/creatures/wildlife/wolf", &origin, 8, 16)
	playerID := spawnCombatPlayer(s, spatial.Vec3{X: 26, Y: 0, Z: 20}, 100)

	ai.Tick(s, 0.05)
	s.Events.Flush()
	for range 15 {
		ai.Tick(s, 0.05)
		movement.Tick(s, 0.05)
		attack.Tick(s, 0.05)
	}

	// Simulate stage exit / disconnect expiration removing the player entity.
	s.RemoveEntity(playerID)

	attack.Tick(s, 0.05)
	s.Events.Flush()
	ai.Tick(s, 0.05)

	if ecs.Has[stage.AttackComponent](s.ECS, wolfID) || ecs.Has[stage.TargetComponent](s.ECS, wolfID) {
		t.Fatal("expected Attack/Target components cleared after target removal")
	}
	stateCmp, _ := ecs.Get[stage.AIStateComponent](s.ECS, wolfID)
	if stateCmp.State != stage.AIStateReturn {
		t.Fatalf("expected AIStateReturn after target removal, got %q", stateCmp.State)
	}

	for range 80 {
		movement.Tick(s, 0.05)
		ai.Tick(s, 0.05)
		if stateCmp.State == stage.AIStateIdle {
			break
		}
	}
	if stateCmp.State != stage.AIStateIdle {
		t.Fatalf("expected wolf to reach AIStateIdle after returning home, got %q", stateCmp.State)
	}
}

func TestAIOnCombatEndedTransitionsAggressiveAndDefensive(t *testing.T) {
	s, _, ai, _, _, _ := newCombatTestStage(t)

	origin := stage.SpawnOriginComponent{Position: spatial.Vec3{X: 20, Y: 0, Z: 20}, Radius: 5}
	wolfID := spawnAggressiveCreature(s, spatial.Vec3{X: 24, Y: 0, Z: 20}, "/creatures/wildlife/wolf", &origin, 8, 16)
	ecs.Set(s.ECS, wolfID, stage.AIStateComponent{State: stage.AIStateCombat})

	ratID := spawnDefensiveCreature(s, spatial.Vec3{X: 12, Y: 0, Z: 10}, stage.AIBehaviorDefensive, 15)
	ecs.Set(s.ECS, ratID, stage.AIStateComponent{State: stage.AIStateCombat})
	ecs.Set(s.ECS, ratID, stage.MovementComponent{Speed: 2.5, Path: []spatial.Vec3{{X: 15, Y: 0, Z: 10}}})

	ai.OnCombatEnded(s, wolfID)
	ai.OnCombatEnded(s, ratID)

	wolfState, _ := ecs.Get[stage.AIStateComponent](s.ECS, wolfID)
	wolfMove, _ := ecs.Get[stage.MovementComponent](s.ECS, wolfID)
	if wolfState.State != stage.AIStateReturn {
		t.Fatalf("expected aggressive creature to enter AIStateReturn, got %q", wolfState.State)
	}
	if len(wolfMove.Path) != 1 || distXZ(wolfMove.Path[0], origin.Position) > 1e-6 {
		t.Fatalf("expected aggressive creature return path to %v, got %+v", origin.Position, wolfMove.Path)
	}

	ratState, _ := ecs.Get[stage.AIStateComponent](s.ECS, ratID)
	ratMove, _ := ecs.Get[stage.MovementComponent](s.ECS, ratID)
	if ratState.State != stage.AIStateIdle {
		t.Fatalf("expected defensive creature to enter AIStateIdle, got %q", ratState.State)
	}
	if len(ratMove.Path) != 0 {
		t.Fatalf("expected defensive creature path cleared, got %+v", ratMove.Path)
	}
}
