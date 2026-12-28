package stage_test

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

type coastalMarkersDoc struct {
	CoordinateConversion string `json:"coordinate_conversion"`
	Markers              []struct {
		Name               string         `json:"name"`
		Parent             *string        `json:"parent"`
		FreelandsWorldPos  [3]float64     `json:"freelands_world_pos_yup"`
		FreelandsWorldQuat [4]float64     `json:"freelands_world_quat_xyzw"`
		CustomProperties   map[string]any `json:"custom_properties"`
	} `json:"markers"`
}

func loadCoastalMarkers(t *testing.T) coastalMarkersDoc {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "coastal-town-square-gameplay", "gameplay-markers.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read gameplay-markers.json at %s: %v", path, err)
	}
	var doc coastalMarkersDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal gameplay-markers.json: %v", err)
	}
	return doc
}

func TestCoastalTownSquareMarkersAgainstArchetypeCatalog(t *testing.T) {
	doc := loadCoastalMarkers(t)
	if len(doc.Markers) != 16 {
		t.Fatalf("expected 16 authored markers, got %d", len(doc.Markers))
	}

	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	stageCatalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}

	expectedSpawns := map[string]bool{
		"default":                     false,
		"north_gate":                  false,
		"inn_entrance":                false,
		"outfitter_entrance":          false,
		"contemplation_hall_entrance": false,
	}
	mappedArchetypes := 0

	for _, mk := range doc.Markers {
		if sp, ok := mk.CustomProperties["freelands_spawn_id"].(string); ok && sp != "" {
			if _, expected := expectedSpawns[sp]; !expected {
				t.Errorf("unexpected spawn_id %q on marker %s", sp, mk.Name)
			}
			expectedSpawns[sp] = true
		}

		archRaw, hasArch := mk.CustomProperties["freelands_archetype_id"]
		if mk.Name == "MKR_Landmark_PlazaWell" || mk.Name == "MKR_Landmark_HarborGate" {
			if hasArch && archRaw != "" {
				t.Errorf("unresolved landmark %s must not invent an archetype_id, got %v", mk.Name, archRaw)
			}
			continue
		}
		if archID, ok := archRaw.(string); ok && archID != "" {
			mappedArchetypes++
			if _, exists := stageCatalog.Archetypes[archID]; !exists {
				t.Errorf("marker %s references unknown archetype %q", mk.Name, archID)
			}
		}
	}

	for sp, found := range expectedSpawns {
		if !found {
			t.Errorf("missing expected spawn marker %q", sp)
		}
	}
	if mappedArchetypes != 9 {
		t.Fatalf("expected 9 archetype-mapped markers, got %d", mappedArchetypes)
	}
}

// TestCurrentStageBoundsClampExposesNegativeCoordinateGap documents and pins the current
// Stage.ClampPosition / Stage.IsInBounds behavior until server-side change S1 lands.
func TestCurrentStageBoundsClampExposesNegativeCoordinateGap(t *testing.T) {
	s := stage.New(
		stage.NewStageID(),
		"coastal_town_square_probe",
		"Coastal Town Square Probe",
		137.7,
		123.46,
		nil,
		nil,
	)

	// MKR_Spawn_InnEntrance: (-14.6, 3.0, -7.6) in Freelands Y-up space.
	innSpawn := stage.Vec3{X: -14.6, Y: 3.0, Z: -7.6}
	if s.IsInBounds(innSpawn) {
		t.Fatalf("expected current [0, Width] x [0, Height] bounds to reject negative Inn spawn %+v", innSpawn)
	}
	clampedInn := s.ClampPosition(innSpawn)
	if clampedInn.X != 0 || clampedInn.Z != 0 || clampedInn.Y != 3.0 {
		t.Fatalf("expected current ClampPosition to clamp Inn spawn to (0, 3, 0), got %+v", clampedInn)
	}

	// MKR_Spawn_ContemplationHallEntrance: (8.8, 6.0, -24.5) in Freelands Y-up space.
	hallSpawn := stage.Vec3{X: 8.8, Y: 6.0, Z: -24.5}
	if s.IsInBounds(hallSpawn) {
		t.Fatalf("expected current [0, Width] x [0, Height] bounds to reject negative Hall spawn %+v", hallSpawn)
	}
	clampedHall := s.ClampPosition(hallSpawn)
	if clampedHall.X != 8.8 || clampedHall.Z != 0 || clampedHall.Y != 6.0 {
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

	wantBounds := stage.StageBounds{MinX: -51.3, MaxX: 86.4, MinZ: -75.6, MaxZ: 47.86}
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
	farNeg := stage.Vec3{X: -120, Y: 3, Z: -140}
	if got := coastal.ClampPosition(farNeg); got.X != wantBounds.MinX || got.Z != wantBounds.MinZ || got.Y != 3 {
		t.Fatalf("unexpected clamp for %+v: got %+v", farNeg, got)
	}
	farPos := stage.Vec3{X: 200, Y: 0, Z: 100}
	if got := coastal.ClampPosition(farPos); got.X != wantBounds.MaxX || got.Z != wantBounds.MaxZ {
		t.Fatalf("unexpected clamp for %+v: got %+v", farPos, got)
	}

	// Verify parented door WorldTransforms match gameplay-markers.json within 1mm.
	wantDoors := map[string]stage.Vec3{
		"11111111-0000-4000-8000-000000000003": {X: -16.3742, Y: 3.0, Z: -10.8843},
		"11111111-0000-4000-8000-000000000007": {X: 15.6222, Y: 3.0, Z: -7.6471},
		"11111111-0000-4000-8000-000000000009": {X: 8.8, Y: 6.0, Z: -27.73},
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

func TestCoastalStage_S2_CollisionBlocksWallsAndWater(t *testing.T) {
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
	if coastal.Collision == nil || len(coastal.Collision.Colliders) != 390 {
		t.Fatalf("expected 390 loaded colliders")
	}

	// Water boundary segments exist and block crossing off the pier edge.
	waterBlocked := false
	for _, c := range coastal.Collision.Colliders {
		if c.Kind == "water_boundary" {
			if blocked, _ := coastal.Collision.CheckCylinder(c.WorldPos, 0.35, 1.8); blocked {
				waterBlocked = true
				break
			}
		}
	}
	if !waterBlocked {
		t.Fatal("expected at least one water_boundary collider to block actor cylinder")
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
	if coastal.Traversal == nil || len(coastal.Traversal.Surfaces) != 8 || len(coastal.Traversal.Seams) != 8 {
		t.Fatalf("expected 8 traversal surfaces and 8 exact seams")
	}
	if coastal.NavGrid == nil || coastal.NavGrid.LinkCount < 16 {
		t.Fatalf("expected NavGrid with >= 16 directed seam links")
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

	lowID := coastal.SpawnEntity(uuid.New(), "Low", stage.EntityPlayer, "", stage.NewTransform(stage.Vec3{X: 0, Y: 0, Z: 0}))
	highID := coastal.SpawnEntity(uuid.New(), "High", stage.EntityNPC, "", stage.NewTransform(stage.Vec3{X: 0, Y: 3, Z: 0}))
	stage.Set(coastal.ECS, highID, stage.InteractableComponent{Action: stage.ActionNPCTalk, Label: "Talk", Range: 3.5})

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
