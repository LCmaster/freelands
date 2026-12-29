package stage

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

func buildFlatTestNavGrid(minX, maxX, minZ, maxZ float64, blockers ...StaticCollider) *NavGrid {
	tris := []Tri3{
		newTri3(Vec3{X: minX, Y: 0, Z: minZ}, Vec3{X: minX, Y: 0, Z: maxZ}, Vec3{X: maxX, Y: 0, Z: maxZ}),
		newTri3(Vec3{X: minX, Y: 0, Z: minZ}, Vec3{X: maxX, Y: 0, Z: maxZ}, Vec3{X: maxX, Y: 0, Z: minZ}),
	}
	grid := make(map[gridKey][]int)
	for ti, tri := range tris {
		x0 := int(math.Floor(tri.MinX / traversalGridCellSize))
		x1 := int(math.Floor(tri.MaxX / traversalGridCellSize))
		z0 := int(math.Floor(tri.MinZ / traversalGridCellSize))
		z1 := int(math.Floor(tri.MaxZ / traversalGridCellSize))
		for gz := z0; gz <= z1; gz++ {
			for gx := x0; gx <= x1; gx++ {
				k := gridKey{X: gx, Z: gz}
				grid[k] = append(grid[k], ti)
			}
		}
	}
	trv := &TraversalWorld{
		Surfaces: []TraversalSurface{
			{
				ID:        0,
				Name:      "flat_ground",
				MinX:      minX,
				MaxX:      maxX,
				MinZ:      minZ,
				MaxZ:      maxZ,
				MinY:      0,
				MaxY:      0,
				Triangles: tris,
				cellSize:  traversalGridCellSize,
				grid:      grid,
			},
		},
		byName: map[string]int{"flat_ground": 0},
	}
	var col *CollisionWorld
	if len(blockers) > 0 {
		col = &CollisionWorld{Colliders: blockers, BoxCount: len(blockers)}
	}
	return BuildNavGrid(trv, col)
}

func makeBoxCollider(name string, center, half Vec3) StaticCollider {
	return StaticCollider{
		Name:        name,
		Shape:       CollisionShapeBox,
		WorldPos:    center,
		Rotation:    QuatIdentity(),
		InvRotation: QuatIdentity(),
		HalfExtents: half,
		MinX:        center.X - half.X,
		MaxX:        center.X + half.X,
		MinY:        center.Y - half.Y,
		MaxY:        center.Y + half.Y,
		MinZ:        center.Z - half.Z,
		MaxZ:        center.Z + half.Z,
	}
}

func TestBuildAIWorld_AutoSnapAndSlots(t *testing.T) {
	nav := buildFlatTestNavGrid(-10, 10, -10, 10)
	bounds := StageBounds{MinX: -10, MaxX: 10, MinZ: -10, MaxZ: 10}
	yaw := 90.0

	world, err := BuildAIWorld(
		map[string]PointOfInterestDef{
			"plaza_well": {
				Position:      Vec3{X: 0.2, Y: 0.8, Z: -0.1}, // offset vertically & slightly horizontally
				FacingYaw:     &yaw,
				Tags:          []string{"plaza", "civic", "plaza"},
				Capacity:      3,
				ScatterRadius: 1.4,
				DwellMin:      Duration(2 * time.Second),
				DwellMax:      Duration(5 * time.Second),
			},
			"edge_snap": {
				Position: Vec3{X: 10.4, Y: 0.0, Z: 0.0}, // outside maxX=10, but within 1.0m of walkable cell
				Tags:     []string{"edge"},
			},
		},
		map[string]PatrolRouteDef{
			"guard_loop": {
				Mode: "loop",
				Stops: []PatrolStopDef{
					{POIID: "plaza_well"},
					{Position: &Vec3{X: 4.0, Y: 0.5, Z: 2.0}},
				},
			},
		},
		nav,
		bounds,
	)
	if err != nil {
		t.Fatalf("BuildAIWorld failed: %v", err)
	}

	poi := world.POIs["plaza_well"]
	if poi == nil {
		t.Fatal("missing plaza_well POI")
	}
	if math.Abs(poi.Position.Y) > 1e-4 {
		t.Fatalf("expected auto-snap Y=0, got %+v", poi.Position)
	}
	if len(poi.Tags) != 2 {
		t.Fatalf("expected deduplicated tags, got %v", poi.Tags)
	}
	if len(poi.Slots) != 3 {
		t.Fatalf("expected 3 slots, got %d", len(poi.Slots))
	}
	for i := 0; i < len(poi.Slots); i++ {
		for j := i + 1; j < len(poi.Slots); j++ {
			d := math.Hypot(poi.Slots[i].X-poi.Slots[j].X, poi.Slots[i].Z-poi.Slots[j].Z)
			if d < MinPOISlotSpacing-1e-6 {
				t.Fatalf("slots %d and %d too close: %.3fm", i, j, d)
			}
		}
	}

	e1, e2, e3, e4 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	p1, s1, ok := world.ReservePOI("plaza_well", e1)
	if !ok || s1 != 0 {
		t.Fatalf("expected slot 0 for e1, got (%d, %v)", s1, ok)
	}
	p1Repeat, s1Repeat, ok := world.ReservePOI("plaza_well", e1)
	if !ok || s1Repeat != 0 || p1Repeat != p1 {
		t.Fatalf("expected idempotent reservation for e1")
	}
	_, s2, ok := world.ReservePOI("plaza_well", e2)
	if !ok || s2 != 1 {
		t.Fatalf("expected slot 1 for e2, got (%d, %v)", s2, ok)
	}
	_, s3, ok := world.ReservePOI("plaza_well", e3)
	if !ok || s3 != 2 {
		t.Fatalf("expected slot 2 for e3, got (%d, %v)", s3, ok)
	}
	if _, _, ok := world.ReservePOI("plaza_well", e4); ok {
		t.Fatal("expected capacity limit to reject e4")
	}
	world.ReleasePOI("plaza_well", e2)
	_, s4, ok := world.ReservePOI("plaza_well", e4)
	if !ok || s4 != 1 {
		t.Fatalf("expected e4 to reuse freed slot 1, got (%d, %v)", s4, ok)
	}

	route := world.Routes["guard_loop"]
	if route == nil || len(route.Stops) != 2 {
		t.Fatalf("unexpected route: %+v", route)
	}
	if route.Stops[0].FacingYaw == nil || *route.Stops[0].FacingYaw != 90.0 {
		t.Fatalf("expected stop[0] to inherit FacingYaw=90, got %+v", route.Stops[0].FacingYaw)
	}
	if math.Abs(route.Stops[1].Position.Y) > 1e-4 {
		t.Fatalf("expected stop[1] auto-snap Y=0, got %+v", route.Stops[1].Position)
	}
}

func TestBuildAIWorld_ValidationErrors(t *testing.T) {
	nav := buildFlatTestNavGrid(-5, 5, -5, 5, makeBoxCollider("wall", Vec3{X: 0, Y: 1, Z: 0}, Vec3{X: 2.0, Y: 2.0, Z: 2.0}))
	bounds := StageBounds{MinX: -5, MaxX: 5, MinZ: -5, MaxZ: 5}

	t.Run("outside snap radius", func(t *testing.T) {
		_, err := BuildAIWorld(map[string]PointOfInterestDef{
			"far": {Position: Vec3{X: 20, Y: 0, Z: 0}},
		}, nil, nav, bounds)
		if err == nil {
			t.Fatal("expected error for POI > 1.0m from walkable cell")
		}
	})

	t.Run("inside collider", func(t *testing.T) {
		_, err := BuildAIWorld(map[string]PointOfInterestDef{
			"blocked": {Position: Vec3{X: 0, Y: 0, Z: 0}},
		}, nil, nav, bounds)
		if err == nil {
			t.Fatal("expected error for POI deep inside collider")
		}
	})

	t.Run("unknown poi_id in route", func(t *testing.T) {
		_, err := BuildAIWorld(nil, map[string]PatrolRouteDef{
			"r": {Stops: []PatrolStopDef{{POIID: "missing"}, {Position: &Vec3{X: 3, Y: 0, Z: 3}}}},
		}, nav, bounds)
		if err == nil {
			t.Fatal("expected error for unknown poi_id")
		}
	})

	t.Run("fewer than 2 stops", func(t *testing.T) {
		_, err := BuildAIWorld(nil, map[string]PatrolRouteDef{
			"r": {Stops: []PatrolStopDef{{Position: &Vec3{X: 3, Y: 0, Z: 3}}}},
		}, nav, bounds)
		if err == nil {
			t.Fatal("expected error for < 2 stops")
		}
	})

	t.Run("invalid patrol mode", func(t *testing.T) {
		_, err := BuildAIWorld(nil, map[string]PatrolRouteDef{
			"r": {Mode: "zigzag", Stops: []PatrolStopDef{{Position: &Vec3{X: 3, Y: 0, Z: 3}}, {Position: &Vec3{X: -3, Y: 0, Z: -3}}}},
		}, nav, bounds)
		if err == nil {
			t.Fatal("expected error for invalid patrol mode")
		}
	})
}

func TestLoadStage_NPCRoutineValidation(t *testing.T) {
	items, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}

	writeTestCatalog := func(t *testing.T, stageJSON string) string {
		t.Helper()
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "archetypes", "npcs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(dir, "stages"), 0o755); err != nil {
			t.Fatal(err)
		}
		arch := `{"version":1,"archetypes":[{"id":"walker","name":"Walker","kind":"npc","components":{"movement":{"speed":1.7}}},{"id":"statue","name":"Statue","kind":"npc"}]}`
		if err := os.WriteFile(filepath.Join(dir, "archetypes", "npcs", "test.json"), []byte(arch), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "stages", "test.json"), []byte(stageJSON), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}

	t.Run("valid stage with poi and patrol", func(t *testing.T) {
		dir := writeTestCatalog(t, `{
			"version": 1,
			"id": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
			"slug": "ai_test",
			"name": "AI Test",
			"width": 20,
			"height": 20,
			"points_of_interest": {
				"a": {"position": {"x": 2, "y": 0, "z": 2}, "tags": ["plaza"], "dwell_min": "2s", "dwell_max": "4s"},
				"b": {"position": {"x": 8, "y": 0, "z": 8}, "tags": ["market"]}
			},
			"patrol_routes": {
				"p": {"mode": "ping_pong", "stops": [{"poi_id": "a"}, {"poi_id": "b"}]}
			},
			"entities": [
				{
					"id": "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
					"name": "Patroller",
					"archetype_id": "/npcs/test/walker",
					"transform": {"position": {"x": 2, "y": 0, "z": 2}},
					"components": {"npc_routine": {"mode": "patrol", "route_id": "p"}}
				}
			]
		}`)
		cat, err := LoadCatalog(dir, items)
		if err != nil {
			t.Fatalf("expected valid stage, got error: %v", err)
		}
		s, _ := cat.ResolveStage("ai_test")
		if s.AI == nil || len(s.AI.POIs) != 2 || len(s.AI.Routes) != 1 {
			t.Fatalf("unexpected AI world: %+v", s.AI)
		}
	})

	t.Run("unknown route_id rejected", func(t *testing.T) {
		dir := writeTestCatalog(t, `{
			"version": 1,
			"id": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
			"slug": "ai_bad_route",
			"name": "AI Bad Route",
			"width": 20,
			"height": 20,
			"entities": [
				{
					"id": "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
					"name": "Patroller",
					"archetype_id": "/npcs/test/walker",
					"transform": {"position": {"x": 2, "y": 0, "z": 2}},
					"components": {"npc_routine": {"mode": "patrol", "route_id": "nope"}}
				}
			]
		}`)
		if _, err := LoadCatalog(dir, items); err == nil {
			t.Fatal("expected error for unknown route_id")
		}
	})

	t.Run("unmatched allowed_tags rejected", func(t *testing.T) {
		dir := writeTestCatalog(t, `{
			"version": 1,
			"id": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
			"slug": "ai_bad_tags",
			"name": "AI Bad Tags",
			"width": 20,
			"height": 20,
			"points_of_interest": {
				"a": {"position": {"x": 2, "y": 0, "z": 2}, "tags": ["plaza"]}
			},
			"entities": [
				{
					"id": "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
					"name": "Roamer",
					"archetype_id": "/npcs/test/walker",
					"transform": {"position": {"x": 2, "y": 0, "z": 2}},
					"components": {"npc_routine": {"mode": "poi_roam", "allowed_tags": ["harbor"]}}
				}
			]
		}`)
		if _, err := LoadCatalog(dir, items); err == nil {
			t.Fatal("expected error for unmatched allowed_tags")
		}
	})

	t.Run("moving routine without movement speed rejected", func(t *testing.T) {
		dir := writeTestCatalog(t, `{
			"version": 1,
			"id": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
			"slug": "ai_no_speed",
			"name": "AI No Speed",
			"width": 20,
			"height": 20,
			"points_of_interest": {
				"a": {"position": {"x": 2, "y": 0, "z": 2}, "tags": ["plaza"]}
			},
			"entities": [
				{
					"id": "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
					"name": "Statue",
					"archetype_id": "/npcs/test/statue",
					"transform": {"position": {"x": 2, "y": 0, "z": 2}},
					"components": {"npc_routine": {"mode": "poi_roam", "allowed_tags": ["plaza"]}}
				}
			]
		}`)
		if _, err := LoadCatalog(dir, items); err == nil {
			t.Fatal("expected error for moving routine without movement speed")
		}
	})
}
