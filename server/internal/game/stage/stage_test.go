package stage_test

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

func TestStoreAndQuery(t *testing.T) {
	store := ecs.NewStore()

	e1 := store.CreateEntity(uuid.Nil)
	e2 := store.CreateEntity(uuid.Nil)
	e3 := store.CreateEntity(uuid.Nil)

	ecs.Set(store, e1, spatial.Transform{Position: spatial.Vec3{X: 1}})
	ecs.Set(store, e1, stage.MovementComponent{Speed: 5})

	ecs.Set(store, e2, spatial.Transform{Position: spatial.Vec3{X: 2}})
	ecs.Set(store, e2, stage.MovementComponent{Speed: 3})
	ecs.Set(store, e2, stage.DoorComponent{IsOpen: false})

	ecs.Set(store, e3, spatial.Transform{Position: spatial.Vec3{X: 3}})

	qMove := ecs.NewQuery(ecs.Comp[stage.MovementComponent](), ecs.Comp[spatial.Transform]())
	gotMove := qMove.Collect(store)
	if len(gotMove) != 2 || !slices.Contains(gotMove, e1) || !slices.Contains(gotMove, e2) {
		t.Fatalf("expected [e1, e2], got %v", gotMove)
	}

	qMoveNoDoor := qMove.Without(ecs.Comp[stage.DoorComponent]())
	gotNoDoor := qMoveNoDoor.Collect(store)
	if len(gotNoDoor) != 1 || gotNoDoor[0] != e1 {
		t.Fatalf("expected [e1], got %v", gotNoDoor)
	}

	// Query with an unregistered required component returns empty without panicking.
	qMissing := ecs.NewQuery(ecs.Comp[stage.DialogueComponent]())
	if got := qMissing.Collect(store); len(got) != 0 {
		t.Fatalf("expected empty slice for missing component, got %v", got)
	}

	// Negative-only query falls back to all store entities.
	qNoDialogue := ecs.NewQuery().Without(ecs.Comp[stage.DoorComponent]())
	gotFallback := qNoDialogue.Collect(store)
	if len(gotFallback) != 2 || !slices.Contains(gotFallback, e1) || !slices.Contains(gotFallback, e3) {
		t.Fatalf("expected [e1, e3], got %v", gotFallback)
	}

	ecs.Remove[stage.MovementComponent](store, e1)
	if ecs.Has[stage.MovementComponent](store, e1) {
		t.Fatal("expected MovementComponent to be removed from e1")
	}

	store.DestroyEntity(e2)
	if store.HasEntity(e2) || store.EntityCount() != 2 {
		t.Fatalf("expected e2 destroyed and count 2, got count=%d", store.EntityCount())
	}
}

func TestEventBusLifecycleAndCycleGuard(t *testing.T) {
	bus := stage.NewEventBus()

	var log []int
	stage.On(bus, func(n int) {
		log = append(log, n)
		if n < 3 {
			bus.Emit(n + 1)
		}
	})
	bus.Seal()

	bus.Emit(1)
	bus.Flush()
	if !slices.Equal(log, []int{1, 2, 3}) {
		t.Fatalf("expected multi-wave delivery [1 2 3], got %v", log)
	}

	// Sealed panic check.
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("expected panic registering listener after Seal")
			}
		}()
		stage.On(bus, func(string) {})
	}()

	// Close discards pending and future events.
	bus.Emit(10)
	bus.Close()
	bus.Emit(11)
	bus.Flush()
	if !slices.Equal(log, []int{1, 2, 3}) {
		t.Fatalf("expected no events after Close, got %v", log)
	}

	// Cycle guard check.
	cycleBus := stage.NewEventBus()
	stage.On(cycleBus, func(n int) {
		cycleBus.Emit(n + 1)
	})
	cycleBus.Emit(1)
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("expected cycle panic after exceeding max flush waves")
			}
		}()
		cycleBus.Flush()
	}()
}

func TestHierarchyWorldTransformAndLoadCatalog(t *testing.T) {
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	catalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}
	if len(catalog.Stages) < 2 {
		t.Fatalf("expected at least 2 stages, got %d", len(catalog.Stages))
	}

	town, err := catalog.ResolveStage("town_square")
	if err != nil {
		t.Fatalf("ResolveStage(town_square) failed: %v", err)
	}
	inn, err := catalog.ResolveStage("inn")
	if err != nil {
		t.Fatalf("ResolveStage(inn) failed: %v", err)
	}

	// Inn door in town_square is parented to The Inn (x=32, z=16, rotY=-90deg) at local (0, 0, 4).
	doorID := uuid.MustParse("11111111-0000-4000-8000-000000000003")
	tr, ok := town.WorldTransform(doorID)
	if !ok {
		t.Fatal("expected WorldTransform for Inn Door")
	}
	// Rotating (0,0,4) by -90 deg around Y maps +Z to -X: (32 - 4, 0, 16) = (28, 0, 16).
	if math.Abs(tr.Position.X-28) > 1e-6 || math.Abs(tr.Position.Z-16) > 1e-6 {
		t.Fatalf("unexpected Inn Door world position: %+v", tr.Position)
	}

	portal, ok := ecs.Get[stage.PortalComponent](town.ECS, doorID)
	if !ok || portal.TargetStageID != inn.ID {
		t.Fatalf("expected Inn Door portal to target inn (%s), got %+v", inn.ID, portal)
	}
}

func TestInnCellarCatalogAndRatSpawns(t *testing.T) {
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	catalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}

	inn, err := catalog.ResolveStage("inn")
	if err != nil {
		t.Fatalf("ResolveStage(inn) failed: %v", err)
	}
	cellar, err := catalog.ResolveStage("inn_cellar")
	if err != nil {
		t.Fatalf("ResolveStage(inn_cellar) failed: %v", err)
	}

	cellarDoorID := uuid.MustParse("22222222-0000-4000-8000-000000000006")
	if ecs.Has[stage.LockComponent](inn.ECS, cellarDoorID) {
		t.Fatal("expected inn cellar door to be unlocked")
	}
	cellarPortal, ok := ecs.Get[stage.PortalComponent](inn.ECS, cellarDoorID)
	if !ok || cellarPortal.TargetStageID != cellar.ID || cellarPortal.TargetSpawn != "stairs" {
		t.Fatalf("expected inn cellar door portal to target inn_cellar stairs (%s), got %+v", cellar.ID, cellarPortal)
	}

	exitDoorID := uuid.MustParse("33333333-0000-4000-8000-000000000001")
	exitPortal, ok := ecs.Get[stage.PortalComponent](cellar.ECS, exitDoorID)
	if !ok || exitPortal.TargetStageID != inn.ID || exitPortal.TargetSpawn != "cellar_entrance" {
		t.Fatalf("expected cellar exit door portal to target inn cellar_entrance (%s), got %+v", inn.ID, exitPortal)
	}

	ratCount := 0
	for id := range cellar.ECS.Entities() {
		ident, ok := ecs.Get[stage.IdentityComponent](cellar.ECS, id)
		if !ok || ident.Kind != stage.EntityCreature || ident.ArchetypeID != "/creatures/wildlife/rat" {
			continue
		}
		ratCount++
		if !ecs.Has[stage.AttackableComponent](cellar.ECS, id) {
			t.Fatalf("expected rat %s to have AttackableComponent", id)
		}
		ic, ok := ecs.Get[stage.InteractableComponent](cellar.ECS, id)
		if !ok || ic.Action != stage.ActionTargetAttack {
			t.Fatalf("expected rat %s to have target.attack InteractableComponent, got %+v", id, ic)
		}
		hc, ok := ecs.Get[stage.HealthComponent](cellar.ECS, id)
		if !ok || hc.Current != 15 || hc.Maximum != 15 {
			t.Fatalf("expected rat %s to have 15/15 health, got %+v", id, hc)
		}
		mc, ok := ecs.Get[stage.MovementComponent](cellar.ECS, id)
		if !ok || mc.Speed != 2.5 {
			t.Fatalf("expected rat %s to have movement speed 2.5, got %+v", id, mc)
		}
		tr, ok := ecs.Get[spatial.Transform](cellar.ECS, id)
		if !ok || tr.Position.X < 0 || tr.Position.X > float64(cellar.Width) || tr.Position.Z < 0 || tr.Position.Z > float64(cellar.Height) {
			t.Fatalf("expected rat %s inside stage bounds, got %+v", id, tr)
		}
	}
	if ratCount != 5 {
		t.Fatalf("expected 5 cellar rats spawned, got %d", ratCount)
	}
}

func TestForestStageAndWolfSpawn(t *testing.T) {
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
	skirt, err := catalog.ResolveStage("town_skirt_forest")
	if err != nil {
		t.Fatalf("ResolveStage(town_skirt_forest) failed: %v", err)
	}

	// Verify bidirectional portal linkage between town_skirt_forest and forest.
	entranceID := uuid.MustParse("a83e9f21-0000-4000-8000-000000000001")
	entrancePortal, ok := ecs.Get[stage.PortalComponent](skirt.ECS, entranceID)
	if !ok || entrancePortal.TargetStageID != forest.ID {
		t.Fatalf("expected town_skirt_forest portal to target forest (%s), got %+v", forest.ID, entrancePortal)
	}
	if _, ok := forest.SpawnPoints[entrancePortal.TargetSpawn]; !ok {
		t.Fatalf("expected forest to have target spawn %q", entrancePortal.TargetSpawn)
	}

	exitID := uuid.MustParse("44444444-0000-4000-8000-000000000001")
	exitPortal, ok := ecs.Get[stage.PortalComponent](forest.ECS, exitID)
	if !ok || exitPortal.TargetStageID != skirt.ID {
		t.Fatalf("expected forest exit portal to target town_skirt_forest (%s), got %+v", skirt.ID, exitPortal)
	}
	if _, ok := skirt.SpawnPoints[exitPortal.TargetSpawn]; !ok {
		t.Fatalf("expected town_skirt_forest to have target spawn %q", exitPortal.TargetSpawn)
	}

	if len(forest.NPCs) != 0 {
		t.Fatalf("expected 0 NPCs in forest, got %d", len(forest.NPCs))
	}
	if len(forest.SpawnSources) != 1 {
		t.Fatalf("expected exactly 1 spawn source in forest, got %d", len(forest.SpawnSources))
	}
	src := forest.SpawnSources[0]
	if src.Archetype != "/creatures/wildlife/wolf" || src.Capacity < 1 || src.MinCapacity != 0 || src.Radius != 5 || src.RespawnInterval != 30*time.Second {
		t.Fatalf("unexpected forest spawn source config: %+v", src)
	}

	var wolfIDs []ecs.EntityID
	for id := range forest.ECS.Entities() {
		ident, ok := ecs.Get[stage.IdentityComponent](forest.ECS, id)
		if !ok {
			continue
		}
		if ident.Kind == stage.EntityNPC {
			t.Fatalf("unexpected NPC entity in forest: %s (%s)", id, ident.Name)
		}
		if ident.Kind == stage.EntityCreature {
			wolfIDs = append(wolfIDs, id)
		}
	}
	if len(wolfIDs) != int(src.Capacity) {
		t.Fatalf("expected %d wolves in forest (matching Capacity), got %d", src.Capacity, len(wolfIDs))
	}

	wolfID := wolfIDs[0]
	ident, _ := ecs.Get[stage.IdentityComponent](forest.ECS, wolfID)
	if ident.ArchetypeID != "/creatures/wildlife/wolf" {
		t.Fatalf("expected wolf archetype /creatures/wildlife/wolf, got %q", ident.ArchetypeID)
	}
	if !ecs.Has[stage.AttackableComponent](forest.ECS, wolfID) {
		t.Fatal("expected wolf to have AttackableComponent")
	}
	ic, ok := ecs.Get[stage.InteractableComponent](forest.ECS, wolfID)
	if !ok || ic.Action != stage.ActionTargetAttack {
		t.Fatalf("expected wolf to have target.attack InteractableComponent, got %+v", ic)
	}
	hc, ok := ecs.Get[stage.HealthComponent](forest.ECS, wolfID)
	if !ok || hc.Current != 50 || hc.Maximum != 50 {
		t.Fatalf("expected wolf 50/50 health, got %+v", hc)
	}
	mc, ok := ecs.Get[stage.MovementComponent](forest.ECS, wolfID)
	if !ok || mc.Speed != 4.5 {
		t.Fatalf("expected wolf movement speed 4.5, got %+v", mc)
	}
	stats, ok := ecs.Get[stage.AttackStatsComponent](forest.ECS, wolfID)
	if !ok || stats.Damage != 8 || stats.Range != 2.2 || time.Duration(stats.Cooldown) != 1200*time.Millisecond {
		t.Fatalf("expected wolf AttackStatsComponent (damage=8, range=2.2, cooldown=1.2s), got %+v", stats)
	}
	beh, ok := ecs.Get[stage.AIBehaviorComponent](forest.ECS, wolfID)
	if !ok || beh.Behavior != stage.AIBehaviorAggressive || beh.DetectionRange != 8 || beh.LeashRange != 16 {
		t.Fatalf("expected wolf AIBehaviorComponent (aggressive, detection=8, leash=16), got %+v", beh)
	}
	st, ok := ecs.Get[stage.AIStateComponent](forest.ECS, wolfID)
	if !ok || st.State != stage.AIStateIdle {
		t.Fatalf("expected wolf AIStateIdle, got %+v", st)
	}
	if origin, ok := ecs.Get[stage.SpawnOriginComponent](forest.ECS, wolfID); !ok || !origin.FromSpawnSource || origin.SourceIndex != 0 {
		t.Fatalf("expected wolf valid SpawnOriginComponent, got %+v", origin)
	}
}

func TestPopulateAttachesSpawnOriginAndRespectsBounds(t *testing.T) {
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	catalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}

	for _, slug := range []string{"inn_cellar", "town_skirt_forest", "forest"} {
		s, err := catalog.ResolveStage(slug)
		if err != nil {
			t.Fatalf("ResolveStage(%q) failed: %v", slug, err)
		}

		if len(s.SpawnSources) == 0 || s.SpawnSources[0].MinCapacity < 0 || s.SpawnSources[0].MinCapacity > s.SpawnSources[0].Capacity {
			t.Fatalf("%s: expected valid SpawnSources[0].MinCapacity in [0, %d], got %+v", slug, s.SpawnSources[0].Capacity, s.SpawnSources)
		}

		checked := 0
		for id := range s.ECS.Entities() {
			ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, id)
			if !ok || ident.Kind != stage.EntityCreature {
				continue
			}
			checked++

			origin, ok := ecs.Get[stage.SpawnOriginComponent](s.ECS, id)
			if !ok {
				t.Fatalf("%s: expected SpawnOriginComponent on creature %s", slug, id)
			}
			if !origin.FromSpawnSource {
				t.Fatalf("%s: expected FromSpawnSource=true on creature %s", slug, id)
			}
			if origin.SourceIndex < 0 || origin.SourceIndex >= len(s.SpawnSources) {
				t.Fatalf("%s: invalid SourceIndex %d on creature %s", slug, origin.SourceIndex, id)
			}
			source := s.SpawnSources[origin.SourceIndex]
			if source == nil || source.Archetype != ident.ArchetypeID {
				t.Fatalf("%s: SpawnSource mismatch for creature %s (%s): %+v", slug, id, ident.ArchetypeID, source)
			}
			if origin.Radius != source.Radius {
				t.Fatalf("%s: expected SpawnOrigin.Radius=%d, got %d", slug, source.Radius, origin.Radius)
			}
			if !slices.Contains(source.Locations, origin.Position) {
				t.Fatalf("%s: SpawnOrigin.Position %v not in source.Locations %v", slug, origin.Position, source.Locations)
			}

			tr, ok := ecs.Get[spatial.Transform](s.ECS, id)
			if !ok {
				t.Fatalf("%s: missing Transform on creature %s", slug, id)
			}
			if !s.IsInBounds(tr.Position) {
				t.Fatalf("%s: expected creature %s position %v within stage bounds", slug, id, tr.Position)
			}
			dx := tr.Position.X - origin.Position.X
			dz := tr.Position.Z - origin.Position.Z
			if dist := math.Hypot(dx, dz); dist > float64(origin.Radius)+1e-9 {
				t.Fatalf("%s: expected creature %s within radius %d of %v (got %.4f)", slug, id, origin.Radius, origin.Position, dist)
			}
		}
		if checked == 0 {
			t.Fatalf("%s: expected at least 1 spawned creature", slug)
		}
	}
}

func TestAddAndRemovePlayerEntityLifecycle(t *testing.T) {
	s := &stage.Stage{
		ID:      stage.StageID(uuid.New()),
		Slug:    "test_stage",
		Name:    "Test Stage",
		Width:   40,
		Height:  40,
		Players: make(map[character.CharacterID]*stage.Player),
		SpawnPoints: map[stage.SpawnPointID]spatial.Transform{
			stage.DefaultSpawnPoint: {Position: spatial.Vec3{X: 10, Z: 10}},
		},
		ECS:    ecs.NewStore(),
		Events: stage.NewEventBus(),
	}

	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Aldric",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}

	p := &stage.Player{Character: ch}
	eid1 := s.AddPlayer(p, stage.DefaultSpawnPoint)
	if eid1 == uuid.Nil {
		t.Fatal("expected non-nil entity ID from AddPlayer")
	}
	if eid1 == uuid.UUID(ch.ID) {
		t.Fatalf("expected ephemeral entity ID (%s) to differ from persistent character ID (%s)", eid1, ch.ID)
	}
	if p.EntityID != eid1 {
		t.Fatalf("expected Player.EntityID %s, got %s", eid1, p.EntityID)
	}
	if !s.ECS.HasEntity(eid1) {
		t.Fatalf("expected ECS to contain player entity %s", eid1)
	}

	s.RemovePlayer(ch.ID)
	if p.EntityID != uuid.Nil {
		t.Fatalf("expected Player.EntityID cleared on RemovePlayer, got %s", p.EntityID)
	}
	if s.ECS.HasEntity(eid1) {
		t.Fatalf("expected ECS entity %s destroyed on RemovePlayer", eid1)
	}
	if s.PlayerCount() != 0 {
		t.Fatalf("expected PlayerCount 0 after RemovePlayer, got %d", s.PlayerCount())
	}

	eid2 := s.AddPlayer(p, stage.DefaultSpawnPoint)
	if eid2 == uuid.Nil || eid2 == eid1 || eid2 == uuid.UUID(ch.ID) {
		t.Fatalf("expected fresh distinct entity ID on re-add, got eid2=%s (eid1=%s, charID=%s)", eid2, eid1, ch.ID)
	}
}

func TestDerivedResourcesAndAddPlayerHealthLifecycle(t *testing.T) {
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	s.SetSpawnPoint(stage.DefaultSpawnPoint, spatial.NewTransform(spatial.Vec3{X: 10, Z: 10}))

	for _, tc := range []struct {
		attr        character.CharacterAttributes
		wantHealth  int32
		wantStamina int32
		wantStamReg float64
		wantFocus   int32
		wantFocReg  float64
	}{
		{attr: character.CharacterAttributes{Vigor: 10, Might: 20, Quickness: 15, Acuity: 15, Resolve: 15}, wantHealth: 100, wantStamina: 100, wantStamReg: 10.0, wantFocus: 120, wantFocReg: 3.0},
		{attr: character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15}, wantHealth: 125, wantStamina: 110, wantStamReg: 11.0, wantFocus: 120, wantFocReg: 3.0},
		{attr: character.CharacterAttributes{Vigor: 25, Might: 15, Quickness: 15, Acuity: 10, Resolve: 10}, wantHealth: 175, wantStamina: 130, wantStamReg: 13.0, wantFocus: 100, wantFocReg: 2.5},
	} {
		ch, err := character.NewCharacter(
			character.AccountID(uuid.New()),
			"Char",
			tc.attr,
		)
		if err != nil {
			t.Fatalf("NewCharacter failed: %v", err)
		}
		a := ch.Attributes
		if got := character.MaxHealth(a.Vigor); got != tc.wantHealth {
			t.Fatalf("GetMaxHealth(vigor=%d) = %d, want %d", a.Vigor, got, tc.wantHealth)
		}
		if got := character.MaxStamina(a.Vigor); got != tc.wantStamina {
			t.Fatalf("GetMaxStamina(vigor=%d) = %d, want %d", a.Vigor, got, tc.wantStamina)
		}
		if got := character.StaminaRegenPerSec(a.Vigor); math.Abs(got-tc.wantStamReg) > 1e-9 {
			t.Fatalf("GetStaminaRegenPerSec(vigor=%d) = %v, want %v", a.Vigor, got, tc.wantStamReg)
		}
		if got := character.MaxFocus(a.Resolve); got != tc.wantFocus {
			t.Fatalf("GetMaxFocus(resolve=%d) = %d, want %d", a.Resolve, got, tc.wantFocus)
		}
		if got := character.FocusRegenPerSec(a.Resolve); math.Abs(got-tc.wantFocReg) > 1e-9 {
			t.Fatalf("GetFocusRegenPerSec(resolve=%d) = %v, want %v", a.Resolve, got, tc.wantFocReg)
		}
	}

	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Aldric",
		character.CharacterAttributes{Vigor: 15, Might: 16, Quickness: 14, Acuity: 17, Resolve: 13},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}

	// Dead player re-entering via AddPlayer (cross-stage respawn) must restore full health.
	deadPlayer := &stage.Player{
		Character: ch,
		Health:    stage.HealthComponent{Current: 0, Maximum: 125},
	}
	eid := s.AddPlayer(deadPlayer, stage.DefaultSpawnPoint)
	attr, ok := ecs.Get[stage.AttributesComponent](s.ECS, eid)
	if !ok ||
		attr.Vigor != ch.Attributes.Vigor ||
		attr.Might != ch.Attributes.Might ||
		attr.Quickness != ch.Attributes.Quickness ||
		attr.Acuity != ch.Attributes.Acuity ||
		attr.Resolve != ch.Attributes.Resolve {
		t.Fatalf("expected AttributesComponent %+v on AddPlayer, got %+v ok=%v", ch.Attributes, attr, ok)
	}
	hc, ok := ecs.Get[stage.HealthComponent](s.ECS, eid)
	if !ok || hc.Current != 125 || hc.Maximum != 125 {
		t.Fatalf("expected restored ECS health 125/125 on dead AddPlayer, got %+v ok=%v", hc, ok)
	}
	if deadPlayer.Health.Current != 125 || deadPlayer.Health.Maximum != 125 {
		t.Fatalf("expected restored Player.Health 125/125, got %+v", deadPlayer.Health)
	}
	// Vigor 15 -> stamina 110 (+11/s); Resolve 13 -> focus 112 (+2.8/s).
	sc, ok := ecs.Get[stage.StaminaComponent](s.ECS, eid)
	if !ok || sc.Current != 110 || sc.Maximum != 110 || math.Abs(sc.Regen-11.0) > 1e-9 {
		t.Fatalf("expected ECS stamina 110/110 regen 11 on AddPlayer, got %+v ok=%v", sc, ok)
	}
	fc, ok := ecs.Get[stage.FocusComponent](s.ECS, eid)
	if !ok || fc.Current != 112 || fc.Maximum != 112 || math.Abs(fc.Regen-2.8) > 1e-9 {
		t.Fatalf("expected ECS focus 112/112 regen 2.8 on AddPlayer, got %+v ok=%v", fc, ok)
	}
	if deadPlayer.Stamina != *sc || deadPlayer.Focus != *fc {
		t.Fatalf("expected Player stamina/focus mirrored from ECS, got %+v / %+v", deadPlayer.Stamina, deadPlayer.Focus)
	}

	// Living player with partial health keeps damaged health across AddPlayer.
	s.RemovePlayer(ch.ID)
	deadPlayer.Health = stage.HealthComponent{Current: 60, Maximum: 125}
	eid2 := s.AddPlayer(deadPlayer, stage.DefaultSpawnPoint)
	hc2, ok := ecs.Get[stage.HealthComponent](s.ECS, eid2)
	if !ok || hc2.Current != 60 || hc2.Maximum != 125 {
		t.Fatalf("expected living partial health 60/125 preserved on AddPlayer, got %+v ok=%v", hc2, ok)
	}

	// Stamina and Focus persist across re-entry for living players, clamped to maximums.
	s.RemovePlayer(ch.ID)
	deadPlayer.Stamina = stage.StaminaComponent{Current: 40, Maximum: 110, Regen: 11}
	deadPlayer.Focus = stage.FocusComponent{Current: 0, Maximum: 112, Regen: 2.8}
	eid3 := s.AddPlayer(deadPlayer, stage.DefaultSpawnPoint)
	sc3, _ := ecs.Get[stage.StaminaComponent](s.ECS, eid3)
	fc3, _ := ecs.Get[stage.FocusComponent](s.ECS, eid3)
	if sc3.Current != 40 || sc3.Maximum != 110 || fc3.Current != 0 || fc3.Maximum != 112 {
		t.Fatalf("expected stamina 40/110 and focus 0/112 preserved, got %+v / %+v", sc3, fc3)
	}
}

func TestRespawnPlayerDeadLivingAndErrors(t *testing.T) {
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	s.SetSpawnPoint(stage.DefaultSpawnPoint, spatial.NewTransform(spatial.Vec3{X: 5, Z: 5}))
	s.SetSpawnPoint("alt", spatial.NewTransform(spatial.Vec3{X: 25, Z: 30}))

	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Aldric",
		character.CharacterAttributes{Vigor: 15, Might: 16, Quickness: 14, Acuity: 17, Resolve: 13},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}

	// Error cases before adding.
	if err := s.RespawnPlayer(nil, stage.DefaultSpawnPoint); err == nil {
		t.Fatal("expected error for nil player")
	}
	p := &stage.Player{Character: ch}
	if err := s.RespawnPlayer(p, stage.DefaultSpawnPoint); err == nil {
		t.Fatal("expected error for player not registered in stage")
	}

	eid := s.AddPlayer(p, stage.DefaultSpawnPoint)

	// Invalid spawn point fails without mutating entity.
	if err := s.RespawnPlayer(p, "nonexistent"); err == nil {
		t.Fatal("expected error for unknown spawn point")
	}

	// Living player relocation preserves damaged health and movement path.
	damaged := stage.HealthComponent{Current: 70, Maximum: 125}
	p.Health = damaged
	ecs.Set(s.ECS, eid, damaged)
	ecs.Set(s.ECS, eid, stage.MovementComponent{Speed: 6.5, Path: []spatial.Vec3{{X: 1, Z: 1}}})

	if err := s.RespawnPlayer(p, "alt"); err != nil {
		t.Fatalf("living RespawnPlayer failed: %v", err)
	}
	tr, _ := ecs.Get[spatial.Transform](s.ECS, eid)
	if tr.Position.X != 25 || tr.Position.Z != 30 {
		t.Fatalf("expected living relocation to (25, 30), got %+v", tr.Position)
	}
	hc, _ := ecs.Get[stage.HealthComponent](s.ECS, eid)
	if hc.Current != 70 || hc.Maximum != 125 || p.Health.Current != 70 {
		t.Fatalf("expected living relocation not to restore health, got ecs=%+v player=%+v", hc, p.Health)
	}
	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, eid)
	if mc.Speed != 6.5 || len(mc.Path) != 1 {
		t.Fatalf("expected living relocation to preserve movement component, got %+v", mc)
	}

	// Dead player respawn preserves EntityID, relocates, resets movement, restores health, recalculates attributes, removes DeathComponent.
	zeroHP := stage.HealthComponent{Current: 0, Maximum: 125}
	p.Health = zeroHP
	ecs.Set(s.ECS, eid, zeroHP)
	ecs.Set(s.ECS, eid, stage.AttributesComponent{})
	ecs.Set(s.ECS, eid, stage.StaminaComponent{Current: 0, Maximum: 110})
	ecs.Set(s.ECS, eid, stage.FocusComponent{Current: 0, Maximum: 112})
	ecs.Set(s.ECS, eid, stage.DeathComponent{SpawnPoint: stage.DefaultSpawnPoint})

	if err := s.RespawnPlayer(p, stage.DefaultSpawnPoint); err != nil {
		t.Fatalf("dead RespawnPlayer failed: %v", err)
	}
	if p.EntityID != eid {
		t.Fatalf("expected EntityID %s preserved, got %s", eid, p.EntityID)
	}
	if ecs.Has[stage.DeathComponent](s.ECS, eid) {
		t.Fatal("expected DeathComponent removed after RespawnPlayer")
	}
	tr, _ = ecs.Get[spatial.Transform](s.ECS, eid)
	if tr.Position.X != 5 || tr.Position.Z != 5 {
		t.Fatalf("expected dead respawn at (5, 5), got %+v", tr.Position)
	}
	attr, ok := ecs.Get[stage.AttributesComponent](s.ECS, eid)
	if !ok ||
		attr.Vigor != ch.Attributes.Vigor ||
		attr.Might != ch.Attributes.Might ||
		attr.Quickness != ch.Attributes.Quickness ||
		attr.Acuity != ch.Attributes.Acuity ||
		attr.Resolve != ch.Attributes.Resolve {
		t.Fatalf("expected AttributesComponent restored to %+v on dead RespawnPlayer, got %+v ok=%v", ch.Attributes, attr, ok)
	}
	hc, _ = ecs.Get[stage.HealthComponent](s.ECS, eid)
	if hc.Current != 125 || hc.Maximum != 125 || p.Health.Current != 125 || p.Health.Maximum != 125 {
		t.Fatalf("expected health restored to 125/125, got ecs=%+v player=%+v", hc, p.Health)
	}
	sc, _ := ecs.Get[stage.StaminaComponent](s.ECS, eid)
	if sc.Current != 110 || sc.Maximum != 110 || p.Stamina.Current != 110 {
		t.Fatalf("expected stamina restored to 110/110 on dead RespawnPlayer, got ecs=%+v player=%+v", sc, p.Stamina)
	}
	fc, _ := ecs.Get[stage.FocusComponent](s.ECS, eid)
	if fc.Current != 112 || fc.Maximum != 112 || p.Focus.Current != 112 {
		t.Fatalf("expected focus restored to 112/112 on dead RespawnPlayer, got ecs=%+v player=%+v", fc, p.Focus)
	}
	mc, _ = ecs.Get[stage.MovementComponent](s.ECS, eid)
	if mc.Speed != 6.5 || len(mc.Path) != 0 || mc.NextWaypoint != 0 {
		t.Fatalf("expected movement path cleared while keeping speed, got %+v", mc)
	}

	// Missing transform error case.
	ecs.Remove[spatial.Transform](s.ECS, eid)
	if err := s.RespawnPlayer(p, stage.DefaultSpawnPoint); err == nil {
		t.Fatal("expected error when player entity transform is missing")
	}
}

func TestOutfitterStageLoadsWorldItems(t *testing.T) {
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	catalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}

	outfitter, err := catalog.ResolveStage("outfitter")
	if err != nil {
		t.Fatalf("ResolveStage(outfitter) failed: %v", err)
	}

	daggerEntityID := uuid.MustParse("55555555-0000-4000-8000-000000000007")
	daggerIdent, ok := ecs.Get[stage.IdentityComponent](outfitter.ECS, daggerEntityID)
	if !ok {
		t.Fatalf("expected dagger entity %s to have IdentityComponent", daggerEntityID)
	}
	if daggerIdent.Kind != stage.EntityItem || daggerIdent.Name != "Rusty Dagger" || daggerIdent.ArchetypeID != "" {
		t.Fatalf("unexpected dagger IdentityComponent: %+v", daggerIdent)
	}
	daggerItem, ok := ecs.Get[stage.ItemComponent](outfitter.ECS, daggerEntityID)
	if !ok {
		t.Fatalf("expected dagger entity %s to have ItemComponent", daggerEntityID)
	}
	if !daggerItem.Entry.InstanceID.IsNil() || daggerItem.Entry.DefinitionID != "/weapons/rusty_dagger" || daggerItem.Entry.Quantity != 1 {
		t.Fatalf("unexpected dagger ItemComponent: %+v", daggerItem)
	}
	daggerInteract, ok := ecs.Get[stage.InteractableComponent](outfitter.ECS, daggerEntityID)
	if !ok || daggerInteract.Action != stage.ActionItemPickup || daggerInteract.Label != "Pick up Rusty Dagger" {
		t.Fatalf("unexpected dagger InteractableComponent: %+v ok=%v", daggerInteract, ok)
	}

	capEntityID := uuid.MustParse("55555555-0000-4000-8000-000000000008")
	capIdent, ok := ecs.Get[stage.IdentityComponent](outfitter.ECS, capEntityID)
	if !ok {
		t.Fatalf("expected cap entity %s to have IdentityComponent", capEntityID)
	}
	if capIdent.Kind != stage.EntityItem || capIdent.Name != "Leather Cap" {
		t.Fatalf("unexpected cap IdentityComponent: %+v", capIdent)
	}
	capItem, ok := ecs.Get[stage.ItemComponent](outfitter.ECS, capEntityID)
	if !ok || !capItem.Entry.InstanceID.IsNil() || capItem.Entry.DefinitionID != "/armor/leather_cap" || capItem.Entry.Quantity != 1 {
		t.Fatalf("unexpected cap ItemComponent: %+v ok=%v", capItem, ok)
	}
	if ecs.Has[stage.InteractableComponent](outfitter.ECS, capEntityID) {
		t.Fatal("expected display cap item not to have InteractableComponent")
	}
}

func writeStageFixture(t *testing.T, entitiesJSON string) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"archetypes", "stages"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatalf("MkdirAll %s failed: %v", dir, err)
		}
	}
	archJSON := `{"version":1,"archetypes":[{"id":"box","name":"Box","kind":"object"}]}`
	if err := os.WriteFile(filepath.Join(root, "archetypes", "props.json"), []byte(archJSON), 0o600); err != nil {
		t.Fatalf("WriteFile archetypes failed: %v", err)
	}
	stageJSON := `{
		"version": 1,
		"id": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
		"slug": "test_stage",
		"name": "Test Stage",
		"width": 20,
		"height": 20,
		"entities": ` + entitiesJSON + `
	}`
	if err := os.WriteFile(filepath.Join(root, "stages", "test.json"), []byte(stageJSON), 0o600); err != nil {
		t.Fatalf("WriteFile stage failed: %v", err)
	}
	return root
}

func TestStageLoadItemOverridesAndParenting(t *testing.T) {
	items := &item.Catalog{
		ItemDefinitions: map[item.ItemDefinitionID]item.ItemDefinition{
			"/materials/bundle": {
				ID:       "/materials/bundle",
				Name:     "Catalog Bundle",
				Type:     item.ItemTypeMaterial,
				Weight:   100,
				MaxStack: 10,
				Slot:     item.EquipmentNoSlot,
			},
		},
	}

	root := writeStageFixture(t, `[
		{
			"id": "11111111-1111-4111-8111-111111111111",
			"name": "Table",
			"archetype_id": "/props/box",
			"transform": {"position": {"x": 5, "y": 0, "z": 5}}
		},
		{
			"id": "22222222-2222-4222-8222-222222222222",
			"item_id": "/materials/bundle",
			"name": "Herb Bundle",
			"quantity": 3,
			"parent_id": "11111111-1111-4111-8111-111111111111",
			"transform": {"position": {"x": 1, "y": 1, "z": 0}}
		}
	]`)

	cat, err := stage.LoadCatalog(root, items)
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}
	s, err := cat.ResolveStage("test_stage")
	if err != nil {
		t.Fatalf("ResolveStage failed: %v", err)
	}

	itemID := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, itemID)
	if !ok || ident.Kind != stage.EntityItem || ident.Name != "Herb Bundle" {
		t.Fatalf("unexpected item IdentityComponent: %+v ok=%v", ident, ok)
	}
	comp, ok := ecs.Get[stage.ItemComponent](s.ECS, itemID)
	if !ok || comp.Entry.DefinitionID != "/materials/bundle" || comp.Entry.Quantity != 3 || !comp.Entry.InstanceID.IsNil() {
		t.Fatalf("unexpected ItemComponent: %+v ok=%v", comp, ok)
	}
	tr, ok := s.WorldTransform(itemID)
	if !ok || math.Abs(tr.Position.X-6) > 1e-6 || math.Abs(tr.Position.Y-1) > 1e-6 || math.Abs(tr.Position.Z-5) > 1e-6 {
		t.Fatalf("expected parented item world transform (6,1,5), got %+v ok=%v", tr.Position, ok)
	}
}

func TestStageLoadItemValidationErrors(t *testing.T) {
	items := &item.Catalog{
		ItemDefinitions: map[item.ItemDefinitionID]item.ItemDefinition{
			"/weapons/dagger": {
				ID:       "/weapons/dagger",
				Name:     "Catalog Dagger",
				Weight:   1000,
				MaxStack: 1,
				Unique:   true,
				Slot:     item.EquipmentMainHandSlot,
			},
		},
	}

	tests := []struct {
		name     string
		catalog  *item.Catalog
		entities string
		wantErr  string
	}{
		{
			name:     "unknown item_id",
			catalog:  items,
			entities: `[{"id":"22222222-2222-4222-8222-222222222222","item_id":"/weapons/missing","transform":{"position":{"x":1,"y":0,"z":1}}}]`,
			wantErr:  "references unknown item",
		},
		{
			name:     "nil catalog with item_id",
			catalog:  nil,
			entities: `[{"id":"22222222-2222-4222-8222-222222222222","item_id":"/weapons/dagger","transform":{"position":{"x":1,"y":0,"z":1}}}]`,
			wantErr:  "references unknown item",
		},
		{
			name:     "both archetype_id and item_id",
			catalog:  items,
			entities: `[{"id":"22222222-2222-4222-8222-222222222222","archetype_id":"/props/box","item_id":"/weapons/dagger","transform":{"position":{"x":1,"y":0,"z":1}}}]`,
			wantErr:  "cannot specify both archetype_id and item_id",
		},
		{
			name:     "kind item without item_id",
			catalog:  items,
			entities: `[{"id":"22222222-2222-4222-8222-222222222222","kind":"item","transform":{"position":{"x":1,"y":0,"z":1}}}]`,
			wantErr:  `with kind "item" requires item_id`,
		},
		{
			name:     "item_id with non-item kind",
			catalog:  items,
			entities: `[{"id":"22222222-2222-4222-8222-222222222222","kind":"object","item_id":"/weapons/dagger","transform":{"position":{"x":1,"y":0,"z":1}}}]`,
			wantErr:  `with item_id must have kind "item"`,
		},
		{
			name:     "negative quantity",
			catalog:  items,
			entities: `[{"id":"22222222-2222-4222-8222-222222222222","item_id":"/weapons/dagger","quantity":-2,"transform":{"position":{"x":1,"y":0,"z":1}}}]`,
			wantErr:  "quantity cannot be negative",
		},
		{
			name:     "non-stackable quantity greater than 1",
			catalog:  items,
			entities: `[{"id":"22222222-2222-4222-8222-222222222222","item_id":"/weapons/dagger","quantity":2,"transform":{"position":{"x":1,"y":0,"z":1}}}]`,
			wantErr:  "cannot have quantity 2",
		},
		{
			name:     "quantity without item_id",
			catalog:  items,
			entities: `[{"id":"22222222-2222-4222-8222-222222222222","archetype_id":"/props/box","quantity":2,"transform":{"position":{"x":1,"y":0,"z":1}}}]`,
			wantErr:  "quantity requires item_id",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := writeStageFixture(t, tc.entities)
			_, err := stage.LoadCatalog(root, tc.catalog)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestAddPlayerAttachesDisciplinesComponent(t *testing.T) {
	s := stage.New(stage.NewStageID(), "test", "Test", 20, 20, nil, nil)
	s.SpawnPoints[stage.DefaultSpawnPoint] = spatial.Transform{Position: spatial.Vec3{X: 5, Y: 0, Z: 5}}

	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Ranger",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}
	ch.Disciplines = progression.Disciplines{
		HeavyArms:    50,
		Blades:       150,
		Stealth:      200,
		Marksmanship: 350,
		Wildcraft:    450,
		Artifice:     500,
		Arcana:       650,
		Restoration:  800,
		Unarmed:      100,
	}

	p := &stage.Player{Character: ch}
	entityID := s.AddPlayer(p, stage.DefaultSpawnPoint)
	if entityID == uuid.Nil {
		t.Fatal("AddPlayer returned nil entity ID")
	}

	got, ok := ecs.Get[stage.DisciplinesComponent](s.ECS, entityID)
	if !ok {
		t.Fatal("expected DisciplinesComponent to be attached to player entity")
	}
	if got.Disciplines != ch.Disciplines {
		t.Fatalf("DisciplinesComponent = %+v, want %+v", got.Disciplines, ch.Disciplines)
	}
}
