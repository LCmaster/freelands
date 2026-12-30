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

func TestInnAuthoredStageContract(t *testing.T) {
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	stageCatalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}
	inn, err := stageCatalog.ResolveStage("inn")
	if err != nil {
		t.Fatalf("ResolveStage(inn) failed: %v", err)
	}

	if inn.VisualAsset != "/api/stages/inn/visual.glb" {
		t.Fatalf("expected visual_asset /api/stages/inn/visual.glb, got %q", inn.VisualAsset)
	}
	wantBounds := spatial.Bounds{MinX: -11.8, MaxX: 11.8, MinZ: -10.8, MaxZ: 10.8}
	if inn.Bounds != wantBounds {
		t.Fatalf("expected bounds %+v, got %+v", wantBounds, inn.Bounds)
	}
	if inn.Collision == nil || len(inn.Collision.Colliders) != 29 {
		t.Fatalf("expected 29 loaded colliders, got %v", inn.Collision)
	}
	if inn.Traversal == nil || len(inn.Traversal.Surfaces) != 3 || len(inn.Traversal.Seams) != 2 {
		t.Fatalf("expected 3 traversal surfaces and 2 explicit seams, got %v", inn.Traversal)
	}
	if inn.NavGrid == nil {
		t.Fatal("expected NavGrid to be built for inn")
	}

	// Verify Exit Door points back to coastal_town_square inn_entrance.
	exitDoorID := uuid.MustParse("22222222-0000-4000-8000-000000000001")
	exitPortal, ok := ecs.Get[stage.PortalComponent](inn.ECS, exitDoorID)
	if !ok {
		t.Fatal("expected Exit Door PortalComponent")
	}
	coastal, err := stageCatalog.ResolveStage("coastal_town_square")
	if err != nil {
		t.Fatalf("ResolveStage(coastal_town_square) failed: %v", err)
	}
	if exitPortal.TargetStageID != coastal.ID || exitPortal.TargetSpawn != "inn_entrance" {
		t.Fatalf("expected Exit Door portal to target coastal_town_square:inn_entrance (%s), got %+v", coastal.ID, exitPortal)
	}

	// Verify Traveler's Chest loot container exists on mezzanine.
	chestID := uuid.MustParse("22222222-0000-4000-8000-000000000007")
	chestTr, ok := ecs.Get[spatial.Transform](inn.ECS, chestID)
	if !ok || math.Abs(chestTr.Position.Y-3.4) > 1e-3 {
		t.Fatalf("expected Traveler's Chest on mezzanine Y=3.4, got ok=%v pos=%+v", ok, chestTr.Position)
	}
	if !ecs.Has[stage.LootContainerComponent](inn.ECS, chestID) {
		t.Fatal("expected Traveler's Chest to carry LootContainerComponent")
	}

	groundSurf, ok := inn.Traversal.SurfaceID("TRV_Ground_Floor")
	if !ok {
		t.Fatal("missing TRV_Ground_Floor surface")
	}
	mezzSurf, ok := inn.Traversal.SurfaceID("TRV_Mezzanine_Gallery")
	if !ok {
		t.Fatal("missing TRV_Mezzanine_Gallery surface")
	}

	// All 3 spawn points must be in bounds, collider-clear, and on walkable ground floor.
	for _, spID := range []stage.SpawnPointID{"default", "entrance", "cellar_entrance"} {
		tr, ok := inn.SpawnPoints[spID]
		if !ok {
			t.Fatalf("missing spawn point %q", spID)
		}
		if !inn.IsInBounds(tr.Position) {
			t.Errorf("spawn %q at %+v out of bounds", spID, tr.Position)
		}
		if blocked, _ := inn.Collision.CheckCylinder(tr.Position, spatial.DefaultActorRadius, spatial.DefaultActorHeight); blocked {
			t.Errorf("spawn %q at %+v clips static collider", spID, tr.Position)
		}
		py := tr.Position.Y
		if _, _, ok := inn.NavGrid.FindNearestWalkable(tr.Position.X, tr.Position.Z, &py, 0.5); !ok {
			t.Errorf("spawn %q at %+v not on walkable surface", spID, tr.Position)
		}
	}

	// All 5 POIs must be in bounds, collider-clear, and reachable from default spawn across tiers.
	defaultSpawn := inn.SpawnPoints["default"].Position
	if inn.AI == nil || len(inn.AI.POIs) != 5 {
		t.Fatalf("expected 5 inn POIs, got %v", inn.AI)
	}
	for id, poi := range inn.AI.POIs {
		if !inn.IsInBounds(poi.Position) {
			t.Errorf("POI %q at %+v out of bounds", id, poi.Position)
		}
		if blocked, _ := inn.Collision.CheckCylinder(poi.Position, spatial.DefaultActorRadius, spatial.DefaultActorHeight); blocked {
			t.Errorf("POI %q at %+v clips static collider", id, poi.Position)
		}
		goalY := poi.Position.Y
		if _, err := inn.NavGrid.FindPath(defaultSpawn, groundSurf, poi.Position.X, poi.Position.Z, &goalY); err != nil {
			t.Errorf("POI %q at %+v unreachable from default spawn: %v", id, poi.Position, err)
		}
	}

	// Innkeeper approach and Traveler's Chest approach must be collider-clear and reachable.
	innkeeperApproach := spatial.Vec3{X: 0.9, Y: 0.0, Z: -4.8}
	if blocked, _ := inn.Collision.CheckCylinder(innkeeperApproach, spatial.DefaultActorRadius, spatial.DefaultActorHeight); blocked {
		t.Errorf("innkeeper approach %+v clips static collider", innkeeperApproach)
	}
	goalGround := innkeeperApproach.Y
	if _, err := inn.NavGrid.FindPath(defaultSpawn, groundSurf, innkeeperApproach.X, innkeeperApproach.Z, &goalGround); err != nil {
		t.Errorf("innkeeper approach %+v unreachable: %v", innkeeperApproach, err)
	}

	chestApproach := spatial.Vec3{X: -0.8, Y: 3.4, Z: -9.2}
	if blocked, _ := inn.Collision.CheckCylinder(chestApproach, spatial.DefaultActorRadius, spatial.DefaultActorHeight); blocked {
		t.Errorf("chest approach %+v clips static collider", chestApproach)
	}
	goalMezz := chestApproach.Y
	pathToChest, err := inn.NavGrid.FindPath(defaultSpawn, groundSurf, chestApproach.X, chestApproach.Z, &goalMezz)
	if err != nil {
		t.Fatalf("chest approach %+v unreachable via stairs from default spawn: %v", chestApproach, err)
	}
	if len(pathToChest) == 0 || math.Abs(pathToChest[len(pathToChest)-1].Pos.Y-3.4) > 0.25 {
		t.Fatalf("expected path to chest to end on mezzanine Y≈3.4, got %+v", pathToChest)
	}
	if _, _, ok := inn.NavGrid.FindNearestWalkable(chestApproach.X, chestApproach.Z, &goalMezz, 0.5); !ok {
		t.Errorf("expected chest approach %+v walkable on mezzanine", chestApproach)
	}
	// Mezzanine railing blocks stepping off the north gallery south edge.
	railProbe := spatial.Vec3{X: 1.9, Y: 3.4, Z: -7.68}
	if blocked, _ := inn.Collision.CheckCylinder(railProbe, spatial.DefaultActorRadius, spatial.DefaultActorHeight); !blocked {
		t.Errorf("expected mezzanine railing COL_Rail_NorthS to block %+v", railProbe)
	}
	// Sanity-check the mezzanine surface ID is distinct from ground floor.
	if mezzSurf == groundSurf {
		t.Fatal("expected distinct ground and mezzanine traversal surfaces")
	}
}
