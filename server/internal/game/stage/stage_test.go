package stage_test

import (
	"math"
	"slices"
	"testing"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/google/uuid"
)

func TestStoreAndQuery(t *testing.T) {
	store := stage.NewStore()

	e1 := store.CreateEntity(uuid.Nil)
	e2 := store.CreateEntity(uuid.Nil)
	e3 := store.CreateEntity(uuid.Nil)

	stage.Set(store, e1, stage.Transform{Position: stage.Vec3{X: 1}})
	stage.Set(store, e1, stage.MovementComponent{Speed: 5})

	stage.Set(store, e2, stage.Transform{Position: stage.Vec3{X: 2}})
	stage.Set(store, e2, stage.MovementComponent{Speed: 3})
	stage.Set(store, e2, stage.DoorComponent{IsOpen: false})

	stage.Set(store, e3, stage.Transform{Position: stage.Vec3{X: 3}})

	qMove := stage.NewQuery(stage.Comp[stage.MovementComponent](), stage.Comp[stage.Transform]())
	gotMove := qMove.Collect(store)
	if len(gotMove) != 2 || !slices.Contains(gotMove, e1) || !slices.Contains(gotMove, e2) {
		t.Fatalf("expected [e1, e2], got %v", gotMove)
	}

	qMoveNoDoor := qMove.Without(stage.Comp[stage.DoorComponent]())
	gotNoDoor := qMoveNoDoor.Collect(store)
	if len(gotNoDoor) != 1 || gotNoDoor[0] != e1 {
		t.Fatalf("expected [e1], got %v", gotNoDoor)
	}

	// Query with an unregistered required component returns empty without panicking.
	qMissing := stage.NewQuery(stage.Comp[stage.DialogueComponent]())
	if got := qMissing.Collect(store); len(got) != 0 {
		t.Fatalf("expected empty slice for missing component, got %v", got)
	}

	// Negative-only query falls back to all store entities.
	qNoDialogue := stage.NewQuery().Without(stage.Comp[stage.DoorComponent]())
	gotFallback := qNoDialogue.Collect(store)
	if len(gotFallback) != 2 || !slices.Contains(gotFallback, e1) || !slices.Contains(gotFallback, e3) {
		t.Fatalf("expected [e1, e3], got %v", gotFallback)
	}

	stage.Remove[stage.MovementComponent](store, e1)
	if stage.Has[stage.MovementComponent](store, e1) {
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
	catalog, err := stage.LoadCatalog("../../../../data")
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

	portal, ok := stage.Get[stage.PortalComponent](town.ECS, doorID)
	if !ok || portal.TargetStageID != inn.ID {
		t.Fatalf("expected Inn Door portal to target inn (%s), got %+v", inn.ID, portal)
	}
}
