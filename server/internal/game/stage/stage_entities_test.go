package stage_test

import (
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
	"math"
	"slices"
	"testing"
)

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
