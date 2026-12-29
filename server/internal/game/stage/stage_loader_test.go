package stage_test

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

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
