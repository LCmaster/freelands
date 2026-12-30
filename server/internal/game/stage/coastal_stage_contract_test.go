package stage_test

import (
	"math"
	"testing"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

func TestCoastalTownSquareMarkersAgainstArchetypeCatalog(t *testing.T) {
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	stageCatalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}
	coastal, err := stageCatalog.ResolveStage("coastal_town_square")
	if err != nil {
		t.Fatalf("ResolveStage(coastal_town_square) failed: %v", err)
	}

	expectedSpawns := []stage.SpawnPointID{
		"default",
		"north_gate",
		"inn_entrance",
		"outfitter_entrance",
		"contemplation_hall_entrance",
	}
	if len(coastal.SpawnPoints) != len(expectedSpawns) {
		t.Fatalf("expected %d spawn points, got %d", len(expectedSpawns), len(coastal.SpawnPoints))
	}
	for _, sp := range expectedSpawns {
		if _, ok := coastal.SpawnPoints[sp]; !ok {
			t.Errorf("missing expected spawn point %q", sp)
		}
	}

	wantEntities := map[uuid.UUID]struct {
		name        string
		archetypeID string
	}{
		uuid.MustParse("11111111-0000-4000-8000-000000000002"): {name: "The Inn", archetypeID: "/structures/buildings/inn/inn_building"},
		uuid.MustParse("11111111-0000-4000-8000-000000000003"): {name: "Inn Door", archetypeID: "/structures/doors/wooden/inn_door"},
		uuid.MustParse("11111111-0000-4000-8000-000000000006"): {name: "The Outfitter", archetypeID: "/structures/buildings/outfitter/outfitter_building"},
		uuid.MustParse("11111111-0000-4000-8000-000000000007"): {name: "Outfitter Door", archetypeID: "/structures/doors/wooden/inn_door"},
		uuid.MustParse("11111111-0000-4000-8000-000000000008"): {name: "Hall of Contemplation", archetypeID: "/structures/buildings/contemplation_hall/contemplation_hall_building"},
		uuid.MustParse("11111111-0000-4000-8000-000000000009"): {name: "Hall of Contemplation Door", archetypeID: "/structures/doors/wooden/inn_door"},
		uuid.MustParse("11111111-0000-4000-8000-000000000005"): {name: "Town Skirt's Forest Entrance", archetypeID: "/structures/doors/wooden/inn_door"},
		uuid.MustParse("11111111-0000-4000-8000-000000000004"): {name: "Town Guard", archetypeID: "/characters/humanoids/guards/town_guard"},
		uuid.MustParse("11111111-0000-4000-8000-000000000010"): {name: "Town Informant", archetypeID: "/characters/humanoids/informant/town_informant"},
		uuid.MustParse("11111111-0000-4000-8000-000000000011"): {name: "East Gate Guard", archetypeID: "/characters/humanoids/guards/town_guard"},
		uuid.MustParse("11111111-0000-4000-8000-000000000012"): {name: "Harbor Watchman", archetypeID: "/characters/humanoids/guards/town_guard"},
		uuid.MustParse("11111111-0000-4000-8000-000000000013"): {name: "Townsfolk Stroller", archetypeID: "/characters/humanoids/townsfolk/town_civilian"},
		uuid.MustParse("11111111-0000-4000-8000-000000000014"): {name: "Plaza Resident", archetypeID: "/characters/humanoids/townsfolk/town_civilian"},
		uuid.MustParse("11111111-0000-4000-8000-000000000015"): {name: "Orchard Resident", archetypeID: "/characters/humanoids/townsfolk/town_civilian"},
		uuid.MustParse("11111111-0000-4000-8000-000000000016"): {name: "Wandering Traveler", archetypeID: "/characters/humanoids/townsfolk/town_traveler"},
		uuid.MustParse("11111111-0000-4000-8000-000000000017"): {name: "Coastal Merchant", archetypeID: "/characters/humanoids/townsfolk/market_merchant"},
		uuid.MustParse("11111111-0000-4000-8000-000000000018"): {name: "Dockside Peddler", archetypeID: "/characters/humanoids/townsfolk/market_merchant"},
		uuid.MustParse("11111111-0000-4000-8000-000000000019"): {name: "Town Blacksmith", archetypeID: "/characters/humanoids/townsfolk/town_craftsman"},
		uuid.MustParse("11111111-0000-4000-8000-000000000020"): {name: "Terrace Scholar", archetypeID: "/characters/humanoids/townsfolk/town_scholar"},
	}

	entityCount := 0
	for id := range ecs.NewQuery(ecs.Comp[stage.IdentityComponent]()).Iter(coastal.ECS) {
		entityCount++
		ident, ok := ecs.Get[stage.IdentityComponent](coastal.ECS, id)
		if !ok {
			t.Fatalf("missing IdentityComponent for entity %s", id)
		}
		if _, exists := stageCatalog.Archetypes[ident.ArchetypeID]; !exists {
			t.Errorf("entity %s (%s) references unknown archetype %q", id, ident.Name, ident.ArchetypeID)
		}
		want, expected := wantEntities[id]
		if !expected {
			t.Errorf("unexpected entity %s (%s, %s)", id, ident.Name, ident.ArchetypeID)
			continue
		}
		if ident.Name != want.name || ident.ArchetypeID != want.archetypeID {
			t.Errorf("entity %s mismatch: got (%q, %q), want (%q, %q)", id, ident.Name, ident.ArchetypeID, want.name, want.archetypeID)
		}
		delete(wantEntities, id)
	}
	if entityCount != 19 {
		t.Fatalf("expected 19 authored stage entities (9 original + 10 townsfolk), got %d", entityCount)
	}
	for missingID, want := range wantEntities {
		t.Errorf("missing expected entity %s (%s)", missingID, want.name)
	}
}

// TestCurrentStageBoundsClampExposesNegativeCoordinateGap documents and pins the current
// Stage.ClampPosition / Stage.IsInBounds behavior for legacy [0, W] x [0, H] stages.
func TestCurrentStageBoundsClampExposesNegativeCoordinateGap(t *testing.T) {
	s := stage.New(
		stage.NewStageID(),
		"coastal_town_square_probe",
		"Coastal Town Square Probe",
		65.0,
		63.0,
		nil,
		nil,
	)

	// Inn entrance: (-16.5, 3.0, -4.8) in Freelands Y-up space.
	innSpawn := spatial.Vec3{X: -16.5, Y: 3.0, Z: -4.8}
	if s.IsInBounds(innSpawn) {
		t.Fatalf("expected current [0, Width] x [0, Height] bounds to reject negative Inn spawn %+v", innSpawn)
	}
	clampedInn := s.ClampPosition(innSpawn)
	if clampedInn.X != 0 || clampedInn.Z != 0 || clampedInn.Y != 3.0 {
		t.Fatalf("expected current ClampPosition to clamp Inn spawn to (0, 3, 0), got %+v", clampedInn)
	}

	// Hall entrance: (0.0, 6.0, -28.0) in Freelands Y-up space.
	hallSpawn := spatial.Vec3{X: 0.0, Y: 6.0, Z: -28.0}
	if s.IsInBounds(hallSpawn) {
		t.Fatalf("expected current [0, Width] x [0, Height] bounds to reject negative Hall spawn %+v", hallSpawn)
	}
	clampedHall := s.ClampPosition(hallSpawn)
	if clampedHall.X != 0.0 || clampedHall.Z != 0 || clampedHall.Y != 6.0 {
		t.Fatalf("expected current ClampPosition to clamp Hall spawn Z to 0, got %+v", clampedHall)
	}
}

func TestCoastalStage_S1_ExplicitMinMaxBounds(t *testing.T) {
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	stageCatalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}

	coastal, err := stageCatalog.ResolveStage("coastal_town_square")
	if err != nil {
		t.Fatalf("ResolveStage(coastal_town_square) failed: %v", err)
	}

	wantBounds := spatial.Bounds{MinX: -25.5, MaxX: 39.5, MinZ: -41.5, MaxZ: 21.5}
	if coastal.Bounds != wantBounds {
		t.Fatalf("expected bounds %+v, got %+v", wantBounds, coastal.Bounds)
	}
	if coastal.VisualAsset != "/api/stages/coastal_town_square/visual.glb" {
		t.Fatalf("unexpected visual_asset %q", coastal.VisualAsset)
	}

	// Verify all 5 spawns are strictly inside bounds and survive ClampPosition unchanged.
	for spID, tr := range coastal.SpawnPoints {
		if !coastal.IsInBounds(tr.Position) {
			t.Errorf("spawn %q at %+v is out of bounds %+v", spID, tr.Position, coastal.Bounds)
		}
		if got := coastal.ClampPosition(tr.Position); got != tr.Position {
			t.Errorf("spawn %q clamped from %+v to %+v", spID, tr.Position, got)
		}
	}

	// Clamp out-of-bounds points to explicit min/max (not 0).
	farNeg := spatial.Vec3{X: -120, Y: 3, Z: -140}
	if got := coastal.ClampPosition(farNeg); got.X != wantBounds.MinX || got.Z != wantBounds.MinZ || got.Y != 3 {
		t.Fatalf("unexpected clamp for %+v: got %+v", farNeg, got)
	}
	farPos := spatial.Vec3{X: 200, Y: 0, Z: 100}
	if got := coastal.ClampPosition(farPos); got.X != wantBounds.MaxX || got.Z != wantBounds.MaxZ {
		t.Fatalf("unexpected clamp for %+v: got %+v", farPos, got)
	}

	// Verify parented door WorldTransforms match Pass 2 coordinates within 1mm.
	wantDoors := map[string]spatial.Vec3{
		"11111111-0000-4000-8000-000000000003": {X: -16.5, Y: 3.0, Z: -6.8},
		"11111111-0000-4000-8000-000000000007": {X: 9.8, Y: 3.0, Z: -4.0},
		"11111111-0000-4000-8000-000000000009": {X: 0.0, Y: 6.0, Z: -30.8},
	}
	for idStr, want := range wantDoors {
		eid := uuid.MustParse(idStr)
		got, ok := coastal.WorldTransform(eid)
		if !ok {
			t.Fatalf("missing WorldTransform for door %s", idStr)
		}
		if math.Abs(got.Position.X-want.X) > 1e-3 ||
			math.Abs(got.Position.Y-want.Y) > 1e-3 ||
			math.Abs(got.Position.Z-want.Z) > 1e-3 {
			t.Errorf("door %s world pos mismatch: got %+v, want %+v", idStr, got.Position, want)
		}
	}
}

func TestCoastalStage_S2_CollisionBlocksWallsAndGates(t *testing.T) {
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	stageCatalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}
	coastal, err := stageCatalog.ResolveStage("coastal_town_square")
	if err != nil {
		t.Fatalf("ResolveStage(coastal_town_square) failed: %v", err)
	}
	if coastal.Collision == nil || len(coastal.Collision.Colliders) != 46 {
		t.Fatalf("expected 46 loaded colliders, got %v", coastal.Collision)
	}

	// Perimeter walls and closed gates must block escaping the self-contained town.
	wallCount, gateCount := 0, 0
	for _, c := range coastal.Collision.Colliders {
		if c.Kind == "wall" || c.Kind == "gate" {
			if blocked, _ := coastal.Collision.CheckCylinder(c.WorldPos, 0.35, 1.8); !blocked {
				t.Errorf("expected %s collider %q at %+v to block actor cylinder", c.Kind, c.Name, c.WorldPos)
			}
			if c.Kind == "wall" {
				wallCount++
			} else {
				gateCount++
			}
		}
	}
	if wallCount < 10 || gateCount != 2 {
		t.Fatalf("expected >= 10 wall colliders and 2 closed gate colliders, got walls=%d gates=%d", wallCount, gateCount)
	}
}

func TestCoastalStage_S3_TraversalMultiElevationAndSeams(t *testing.T) {
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	stageCatalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}
	coastal, err := stageCatalog.ResolveStage("coastal_town_square")
	if err != nil {
		t.Fatalf("ResolveStage(coastal_town_square) failed: %v", err)
	}
	if coastal.Traversal == nil || len(coastal.Traversal.Surfaces) != 7 || len(coastal.Traversal.Seams) != 8 {
		t.Fatalf("expected 7 traversal surfaces and 8 exact seams")
	}
	if coastal.NavGrid == nil || coastal.NavGrid.LinkCount < 8 {
		t.Fatalf("expected NavGrid with >= 8 directed seam links, got %d", coastal.NavGrid.LinkCount)
	}
}

func TestCoastalStage_S4_ElevationAwareInteractionAndLoot(t *testing.T) {
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	stageCatalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}
	coastal, err := stageCatalog.ResolveStage("coastal_town_square")
	if err != nil {
		t.Fatalf("ResolveStage(coastal_town_square) failed: %v", err)
	}

	lowID := coastal.SpawnEntity(uuid.New(), "Low", stage.EntityPlayer, "", spatial.NewTransform(spatial.Vec3{X: 0, Y: 0, Z: 0}))
	highID := coastal.SpawnEntity(uuid.New(), "High", stage.EntityNPC, "", spatial.NewTransform(spatial.Vec3{X: 0, Y: 3, Z: 0}))
	ecs.Set(coastal.ECS, highID, stage.InteractableComponent{Action: stage.ActionNPCTalk, Label: "Talk", Range: 3.5})

	if err := coastal.ResolveInteractable(lowID, highID, stage.ActionNPCTalk); err == nil {
		t.Fatal("expected ResolveInteractable to reject 3m vertical separation")
	}
}

func TestCoastalStage_S5_StageLoadMetadata(t *testing.T) {
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	stageCatalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}
	coastal, err := stageCatalog.ResolveStage("coastal_town_square")
	if err != nil {
		t.Fatalf("ResolveStage(coastal_town_square) failed: %v", err)
	}
	if coastal.Slug != "coastal_town_square" {
		t.Fatalf("expected slug coastal_town_square, got %q", coastal.Slug)
	}
	if !coastal.Bounds.IsValid() {
		t.Fatalf("expected valid bounds, got %+v", coastal.Bounds)
	}
	if coastal.VisualAsset != "/api/stages/coastal_town_square/visual.glb" {
		t.Fatalf("expected visual_asset /api/stages/coastal_town_square/visual.glb, got %q", coastal.VisualAsset)
	}
}

func TestCoastalTownSquareAIWorldAndReachability(t *testing.T) {
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	stageCatalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}
	coastal, err := stageCatalog.ResolveStage("coastal_town_square")
	if err != nil {
		t.Fatalf("ResolveStage(coastal_town_square) failed: %v", err)
	}
	if coastal.AI == nil {
		t.Fatal("expected coastal.AI to be populated")
	}
	if len(coastal.AI.POIs) != 15 {
		t.Fatalf("expected 15 POIs, got %d", len(coastal.AI.POIs))
	}
	if len(coastal.AI.Routes) != 4 {
		t.Fatalf("expected 4 patrol routes, got %d", len(coastal.AI.Routes))
	}

	plazaSurfID, ok := coastal.Traversal.SurfaceID("TRV_Tier2_Plaza")
	if !ok {
		t.Fatal("missing TRV_Tier2_Plaza surface")
	}
	plazaStart := spatial.Vec3{X: 0.0, Y: 3.0, Z: -0.5}

	// Every POI must be walkable, collider-clear, and reachable from Civic Plaza.
	for id, poi := range coastal.AI.POIs {
		if blocked, _ := coastal.Collision.CheckCylinder(poi.Position, spatial.DefaultActorRadius, spatial.DefaultActorHeight); blocked {
			t.Errorf("POI %q at %+v clips static collider", id, poi.Position)
		}
		targetY := poi.Position.Y
		if _, err := coastal.NavGrid.FindPath(plazaStart, plazaSurfID, poi.Position.X, poi.Position.Z, &targetY); err != nil {
			t.Errorf("POI %q at %+v unreachable from Civic Plaza: %v", id, poi.Position, err)
		}
	}

	// Every consecutive leg of every patrol route must be pathfindable across tiers.
	for routeID, route := range coastal.AI.Routes {
		for i := 0; i < len(route.Stops); i++ {
			from := route.Stops[i]
			to := route.Stops[(i+1)%len(route.Stops)]
			if route.Mode == stage.PatrolModePingPong && i == len(route.Stops)-1 {
				to = route.Stops[i-1]
			}
			goalY := to.Position.Y
			if _, err := coastal.NavGrid.FindPath(from.Position, from.SurfaceID, to.Position.X, to.Position.Z, &goalY); err != nil {
				t.Errorf("route %q leg %d->next (%+v -> %+v) failed: %v", routeID, i, from.Position, to.Position, err)
			}
		}
	}

	// Every NPC carrying NPCRoutineComponent must spawn on a collider-clear walkable cell.
	routineCount := 0
	for eid := range ecs.NewQuery(ecs.Comp[stage.NPCRoutineComponent]()).Iter(coastal.ECS) {
		routineCount++
		tr, _ := ecs.Get[spatial.Transform](coastal.ECS, eid)
		ident, _ := ecs.Get[stage.IdentityComponent](coastal.ECS, eid)
		if blocked, _ := coastal.Collision.CheckCylinder(tr.Position, spatial.DefaultActorRadius, spatial.DefaultActorHeight); blocked {
			t.Errorf("NPC %s (%s) spawn %+v clips static collider", eid, ident.Name, tr.Position)
		}
		py := tr.Position.Y
		if _, _, ok := coastal.NavGrid.FindNearestWalkable(tr.Position.X, tr.Position.Z, &py, 0.75); !ok {
			t.Errorf("NPC %s (%s) spawn %+v has no walkable cell within 0.75m", eid, ident.Name, tr.Position)
		}
	}
	if routineCount != 12 {
		t.Fatalf("expected 12 NPCs with npc_routine (Guard + Informant + 10 townsfolk), got %d", routineCount)
	}
}
