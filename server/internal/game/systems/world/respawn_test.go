package world

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/combat"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/google/uuid"
)

func newRespawnTestStage(t *testing.T, sources ...stage.SpawnSourceDefinition) *stage.Stage {
	t.Helper()
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	catalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}
	base, err := catalog.ResolveStage("inn_cellar")
	if err != nil {
		t.Fatalf("ResolveStage failed: %v", err)
	}
	s := stage.New(stage.NewStageID(), "respawn_test", "Respawn Test", 20, 20, catalog.Archetypes, base.Appliers)
	for _, src := range sources {
		s.SetSpawnSource(src)
	}
	if err := s.Populate(); err != nil {
		t.Fatalf("Populate failed: %v", err)
	}
	return s
}

func livingCreatureIDsByArch(s *stage.Stage, arch string) []ecs.EntityID {
	var ids []ecs.EntityID
	for id := range s.ECS.Entities() {
		ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, id)
		if !ok || ident.Kind != stage.EntityCreature || ident.ArchetypeID != arch {
			continue
		}
		if ecs.Has[stage.DeathComponent](s.ECS, id) {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

func killCreatureWithLethalHit(damage *combat.Damage, s *stage.Stage, targetID ecs.EntityID) {
	hc, _ := ecs.Get[stage.HealthComponent](s.ECS, targetID)
	damage.Apply(s, stage.DamageEvent{
		StageID:   s.ID,
		Target:    targetID,
		Source:    uuid.New(),
		RawAmount: float64(hc.Maximum + 10),
	})
}

func TestCreatureCorpseDespawnsAfterDurationAndRespawnsAfterInterval(t *testing.T) {
	s := newRespawnTestStage(t, stage.SpawnSourceDefinition{
		ArchetypeID:     "/creatures/wildlife/rat",
		Name:            "Cellar Rat",
		Capacity:        1,
		MinCapacity:     0,
		Radius:          2,
		RespawnInterval: stage.Duration(30 * time.Second),
		Locations:       []spatial.Vec3{{X: 10, Z: 10}},
		Components: map[string]json.RawMessage{
			"attackable": json.RawMessage(`{}`),
		},
	})

	damage := combat.NewDamage()
	respawn := NewRespawn(logger.Nop())

	rats := livingCreatureIDsByArch(s, "/creatures/wildlife/rat")
	if len(rats) != 1 {
		t.Fatalf("expected 1 rat, got %d", len(rats))
	}
	ratID := rats[0]

	killCreatureWithLethalHit(damage, s, ratID)

	death, _ := ecs.Get[stage.DeathComponent](s.ECS, ratID)
	if time.Until(death.RespawnAt) <= 6*time.Second {
		t.Fatalf("expected non-player corpse RespawnAt around 7s (5s rest + 2s sink), got %v", time.Until(death.RespawnAt))
	}

	// Before 7s corpse duration expires: corpse still exists, nothing new spawned.
	respawn.Tick(s, 0.05)
	if !s.ECS.HasEntity(ratID) {
		t.Fatal("expected corpse to remain while RespawnAt is in the future")
	}
	if got := len(livingCreatureIDsByArch(s, "/creatures/wildlife/rat")); got != 0 {
		t.Fatalf("expected 0 living rats before interval, got %d", got)
	}

	// Expire corpse duration (7s): corpse despawns, RespawnComponent entity is created with 30s interval.
	death.RespawnAt = time.Now().Add(-time.Second)
	respawn.Tick(s, 0.05)

	if s.ECS.HasEntity(ratID) {
		t.Fatal("expected corpse despawned after RespawnAt elapsed")
	}
	var timerIDs []ecs.EntityID
	for id := range respawnQuery.Iter(s.ECS) {
		timerIDs = append(timerIDs, id)
	}
	if len(timerIDs) != 1 {
		t.Fatalf("expected 1 RespawnComponent timer entity queued, got %d", len(timerIDs))
	}
	rc, _ := ecs.Get[stage.RespawnComponent](s.ECS, timerIDs[0])
	if rc.ArchetypeID != "/creatures/wildlife/rat" || rc.SourceIndex != 0 {
		t.Fatalf("unexpected RespawnComponent metadata: %+v", rc)
	}
	if time.Until(rc.RespawnAt) <= 25*time.Second {
		t.Fatalf("expected RespawnComponent.RespawnAt around 30s interval, got %v", time.Until(rc.RespawnAt))
	}
	if got := len(livingCreatureIDsByArch(s, "/creatures/wildlife/rat")); got != 0 {
		t.Fatalf("expected 0 living rats while RespawnInterval is pending, got %d", got)
	}

	// Advance RespawnComponent past RespawnInterval and tick: timer removed, fresh rat spawns with new EntityID.
	rc.RespawnAt = time.Now().Add(-time.Second)
	respawn.Tick(s, 0.05)

	if s.ECS.HasEntity(timerIDs[0]) {
		t.Fatal("expected RespawnComponent timer entity removed after spawning")
	}

	newRats := livingCreatureIDsByArch(s, "/creatures/wildlife/rat")
	if len(newRats) != 1 {
		t.Fatalf("expected 1 respawned rat, got %d", len(newRats))
	}
	if newRats[0] == ratID {
		t.Fatal("expected respawned rat to have a new EntityID")
	}
	hc, _ := ecs.Get[stage.HealthComponent](s.ECS, newRats[0])
	if hc.Current != 15 || hc.Maximum != 15 {
		t.Fatalf("expected respawned rat at full 15/15 HP, got %+v", hc)
	}
	origin, ok := ecs.Get[stage.SpawnOriginComponent](s.ECS, newRats[0])
	if !ok || !origin.FromSpawnSource || origin.SourceIndex != 0 {
		t.Fatalf("expected valid SpawnOriginComponent on respawned rat, got %+v", origin)
	}
}

func TestCreatureRespawnPicksCompatibleSpawnSourceAtRandom(t *testing.T) {
	s := newRespawnTestStage(t,
		stage.SpawnSourceDefinition{
			ArchetypeID:     "/creatures/wildlife/rat",
			Name:            "Rat A",
			Capacity:        2,
			Radius:          2,
			RespawnInterval: 0,
			Locations:       []spatial.Vec3{{X: 6, Z: 6}},
		},
		stage.SpawnSourceDefinition{
			ArchetypeID:     "/creatures/wildlife/rat",
			Name:            "Rat B",
			Capacity:        2,
			Radius:          2,
			RespawnInterval: 0,
			Locations:       []spatial.Vec3{{X: 14, Z: 14}},
		},
		stage.SpawnSourceDefinition{
			ArchetypeID:     "/creatures/wildlife/rabbit",
			Name:            "Rabbit",
			Capacity:        1,
			Radius:          2,
			RespawnInterval: 0,
			Locations:       []spatial.Vec3{{X: 10, Z: 10}},
		},
	)

	damage := combat.NewDamage()
	respawn := NewRespawn(logger.Nop())

	// Kill all 4 rats and expire corpses; respawn should pick compatible rat sources (never rabbit).
	for _, id := range livingCreatureIDsByArch(s, "/creatures/wildlife/rat") {
		killCreatureWithLethalHit(damage, s, id)
		death, _ := ecs.Get[stage.DeathComponent](s.ECS, id)
		death.RespawnAt = time.Now().Add(-time.Second)
	}
	respawn.Tick(s, 0.05)

	rats := livingCreatureIDsByArch(s, "/creatures/wildlife/rat")
	if len(rats) != 4 {
		t.Fatalf("expected all 4 rats respawned across compatible sources, got %d", len(rats))
	}
	if got := len(livingCreatureIDsByArch(s, "/creatures/wildlife/rabbit")); got != 1 {
		t.Fatalf("expected rabbit count untouched at 1, got %d", got)
	}
	for _, id := range rats {
		origin, _ := ecs.Get[stage.SpawnOriginComponent](s.ECS, id)
		if origin.SourceIndex != 0 && origin.SourceIndex != 1 {
			t.Fatalf("expected rat respawned from rat source 0 or 1, got source %d", origin.SourceIndex)
		}
	}
}

func TestSpawnSourceMinCapacitySpawnsRegardlessOfTimer(t *testing.T) {
	s := newRespawnTestStage(t, stage.SpawnSourceDefinition{
		ArchetypeID:     "/creatures/wildlife/rat",
		Name:            "Cellar Rat",
		Capacity:        4,
		MinCapacity:     2,
		Radius:          2,
		RespawnInterval: stage.Duration(30 * time.Second),
		Locations:       []spatial.Vec3{{X: 10, Z: 10}},
	})

	damage := combat.NewDamage()
	respawn := NewRespawn(logger.Nop())

	rats := livingCreatureIDsByArch(s, "/creatures/wildlife/rat")
	if len(rats) != 4 {
		t.Fatalf("expected 4 initial rats, got %d", len(rats))
	}

	// Kill 2 rats (leaving 2 living == MinCapacity). No immediate respawn while corpses and 30s timer remain.
	killCreatureWithLethalHit(damage, s, rats[0])
	killCreatureWithLethalHit(damage, s, rats[1])
	respawn.Tick(s, 0.05)
	if got := len(livingCreatureIDsByArch(s, "/creatures/wildlife/rat")); got != 2 {
		t.Fatalf("expected 2 living rats at MinCapacity without early respawn, got %d", got)
	}

	// Kill 3rd rat (leaving 1 living < MinCapacity). MinCapacity triggers immediate spawn regardless of timer.
	killCreatureWithLethalHit(damage, s, rats[2])
	respawn.Tick(s, 0.05)
	if got := len(livingCreatureIDsByArch(s, "/creatures/wildlife/rat")); got != 2 {
		t.Fatalf("expected immediate MinCapacity replacement restoring living rats to 2, got %d", got)
	}

	// Expire the 3 corpses -> creates RespawnComponent timers; advance all timers past 30s -> refills to Capacity=4, never >4.
	for _, id := range rats[:3] {
		death, _ := ecs.Get[stage.DeathComponent](s.ECS, id)
		death.RespawnAt = time.Now().Add(-time.Second)
	}
	respawn.Tick(s, 0.05)
	for id := range respawnQuery.Iter(s.ECS) {
		rc, _ := ecs.Get[stage.RespawnComponent](s.ECS, id)
		rc.RespawnAt = time.Now().Add(-time.Second)
	}
	respawn.Tick(s, 0.05)

	if got := len(livingCreatureIDsByArch(s, "/creatures/wildlife/rat")); got != 4 {
		t.Fatalf("expected living rats capped at Capacity=4 after timers expire, got %d", got)
	}
	if got := s.CountPendingRespawnsForSource(0); got != 0 {
		t.Fatalf("expected 0 remaining RespawnComponent entities, got %d", got)
	}
}

func TestForestWolfSpawnSourceReplenishesAfterDeath(t *testing.T) {
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	catalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}
	forest, err := catalog.ResolveStage("forest")
	if err != nil {
		t.Fatalf("ResolveStage(forest) failed: %v", err)
	}

	damage := combat.NewDamage()
	respawn := NewRespawn(logger.Nop())

	expectedCap := int(forest.SpawnSources[0].Capacity)
	wolves := livingCreatureIDsByArch(forest, "/creatures/wildlife/wolf")
	if len(wolves) != expectedCap {
		t.Fatalf("expected %d living wolves initially, got %d", expectedCap, len(wolves))
	}

	for _, id := range wolves {
		killCreatureWithLethalHit(damage, forest, id)
	}
	if got := len(livingCreatureIDsByArch(forest, "/creatures/wildlife/wolf")); got != 0 {
		t.Fatalf("expected 0 living wolves right after lethal hits, got %d", got)
	}

	// MinCapacity=0: killing the wolves does NOT immediately spawn replacements; corpses rest for ~7s.
	respawn.Tick(forest, 0.05)

	for _, id := range wolves {
		if !forest.ECS.HasEntity(id) {
			t.Fatalf("expected wolf corpse %s to remain before corpse despawn duration", id)
		}
		death, _ := ecs.Get[stage.DeathComponent](forest.ECS, id)
		if time.Until(death.RespawnAt) <= 6*time.Second {
			t.Fatalf("expected wolf corpse RespawnAt around 7s, got %v", time.Until(death.RespawnAt))
		}
	}
	if got := len(livingCreatureIDsByArch(forest, "/creatures/wildlife/wolf")); got != 0 {
		t.Fatalf("expected 0 living wolves while MinCapacity=0 and corpses remain, got %d", got)
	}

	// Expire corpse duration -> corpses despawn and 30s RespawnComponent timers are queued for source 0.
	for _, id := range wolves {
		death, _ := ecs.Get[stage.DeathComponent](forest.ECS, id)
		death.RespawnAt = time.Now().Add(-time.Second)
	}
	respawn.Tick(forest, 0.05)

	for _, id := range wolves {
		if forest.ECS.HasEntity(id) {
			t.Fatalf("expected expired wolf corpse %s to despawn", id)
		}
	}
	if got := len(livingCreatureIDsByArch(forest, "/creatures/wildlife/wolf")); got != 0 {
		t.Fatalf("expected 0 living wolves while 30s respawn timers are pending, got %d", got)
	}
	var timerIDs []ecs.EntityID
	for id := range respawnQuery.Iter(forest.ECS) {
		timerIDs = append(timerIDs, id)
	}
	if len(timerIDs) != expectedCap {
		t.Fatalf("expected %d RespawnComponent timer entities queued, got %d", expectedCap, len(timerIDs))
	}
	for _, tid := range timerIDs {
		rc, _ := ecs.Get[stage.RespawnComponent](forest.ECS, tid)
		if rc.ArchetypeID != "/creatures/wildlife/wolf" || rc.SourceIndex != 0 {
			t.Fatalf("unexpected RespawnComponent metadata: %+v", rc)
		}
		if time.Until(rc.RespawnAt) <= 25*time.Second {
			t.Fatalf("expected RespawnComponent.RespawnAt around 30s interval, got %v", time.Until(rc.RespawnAt))
		}
		// Expire respawn interval -> fresh wolves spawn with full stats and normal aggressive AI behavior.
		rc.RespawnAt = time.Now().Add(-time.Second)
	}
	respawn.Tick(forest, 0.05)

	for _, tid := range timerIDs {
		if forest.ECS.HasEntity(tid) {
			t.Fatalf("expected RespawnComponent timer entity %s removed after wolf respawn", tid)
		}
	}
	newWolves := livingCreatureIDsByArch(forest, "/creatures/wildlife/wolf")
	if len(newWolves) != expectedCap {
		t.Fatalf("expected %d respawned wolves, got %d", expectedCap, len(newWolves))
	}
	newWolfID := newWolves[0]
	for _, oldID := range wolves {
		if newWolfID == oldID {
			t.Fatalf("expected respawned wolf to have a new EntityID, matched %s", oldID)
		}
	}
	hc, _ := ecs.Get[stage.HealthComponent](forest.ECS, newWolfID)
	if hc.Current != 50 || hc.Maximum != 50 {
		t.Fatalf("expected respawned wolf at 50/50 HP, got %+v", hc)
	}
	stats, ok := ecs.Get[stage.AttackStatsComponent](forest.ECS, newWolfID)
	if !ok || stats.Damage != 8 || stats.Range != 2.2 || time.Duration(stats.Cooldown) != 1200*time.Millisecond {
		t.Fatalf("expected respawned wolf AttackStatsComponent (8, 2.2, 1.2s), got %+v", stats)
	}
	beh, ok := ecs.Get[stage.AIBehaviorComponent](forest.ECS, newWolfID)
	if !ok || beh.Behavior != stage.AIBehaviorAggressive || beh.DetectionRange != 8 || beh.LeashRange != 16 {
		t.Fatalf("expected respawned wolf aggressive AIBehaviorComponent, got %+v", beh)
	}
	origin, ok := ecs.Get[stage.SpawnOriginComponent](forest.ECS, newWolfID)
	if !ok || !origin.FromSpawnSource || origin.SourceIndex != 0 || origin.Radius != 5 || origin.Position != forest.SpawnSources[0].Locations[0] {
		t.Fatalf("expected valid SpawnOriginComponent on respawned wolf, got %+v", origin)
	}
	if got := forest.CountPendingRespawnsForSource(0); got != 0 {
		t.Fatalf("expected 0 pending respawn timers, got %d", got)
	}

	// Verify respawned wolf behaves normally: acquires a player within detection range.
	wolfTr, _ := ecs.Get[spatial.Transform](forest.ECS, newWolfID)
	playerID := forest.SpawnEntity(uuid.New(), "Scout", stage.EntityPlayer, "", spatial.NewTransform(spatial.Vec3{
		X: wolfTr.Position.X + 4,
		Y: 0,
		Z: wolfTr.Position.Z,
	}))
	ecs.Set(forest.ECS, playerID, stage.AttackableComponent{})
	ecs.Set(forest.ECS, playerID, stage.HealthComponent{Current: 100, Maximum: 100})

	ai := combat.NewAI(combat.NewAttack())
	ai.Tick(forest, 0.05)

	st, _ := ecs.Get[stage.AIStateComponent](forest.ECS, newWolfID)
	target, hasTarget := ecs.Get[stage.TargetComponent](forest.ECS, newWolfID)
	if st.State != stage.AIStateCombat || !hasTarget || target.TargetID != playerID {
		t.Fatalf("expected respawned wolf to acquire nearby player %s (state=%q, target=%+v)", playerID, st.State, target)
	}
}
