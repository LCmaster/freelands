package ecs_test

import (
	"slices"
	"testing"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/google/uuid"
)

type posComp struct{ X float64 }

func (posComp) ComponentName() string { return "pos" }

type velComp struct{ Speed float64 }

func (velComp) ComponentName() string { return "vel" }

type tagComp struct{}

func (tagComp) ComponentName() string { return "tag" }

type missingComp struct{}

func (missingComp) ComponentName() string { return "missing" }

func TestStoreAndQuery(t *testing.T) {
	store := ecs.NewStore()

	e1 := store.CreateEntity(uuid.Nil)
	e2 := store.CreateEntity(uuid.Nil)
	e3 := store.CreateEntity(uuid.Nil)

	ecs.Set(store, e1, posComp{X: 1})
	ecs.Set(store, e1, velComp{Speed: 5})

	ecs.Set(store, e2, posComp{X: 2})
	ecs.Set(store, e2, velComp{Speed: 3})
	ecs.Set(store, e2, tagComp{})

	ecs.Set(store, e3, posComp{X: 3})

	qMove := ecs.NewQuery(ecs.Comp[velComp](), ecs.Comp[posComp]())
	gotMove := qMove.Collect(store)
	if len(gotMove) != 2 || !slices.Contains(gotMove, e1) || !slices.Contains(gotMove, e2) {
		t.Fatalf("expected [e1, e2], got %v", gotMove)
	}

	qMoveNoTag := qMove.Without(ecs.Comp[tagComp]())
	gotNoTag := qMoveNoTag.Collect(store)
	if len(gotNoTag) != 1 || gotNoTag[0] != e1 {
		t.Fatalf("expected [e1], got %v", gotNoTag)
	}

	// Query with an unregistered required component returns empty without panicking.
	qMissing := ecs.NewQuery(ecs.Comp[missingComp]())
	if got := qMissing.Collect(store); len(got) != 0 {
		t.Fatalf("expected empty slice for missing component, got %v", got)
	}

	// Negative-only query falls back to all store entities.
	qNoTag := ecs.NewQuery().Without(ecs.Comp[tagComp]())
	gotFallback := qNoTag.Collect(store)
	if len(gotFallback) != 2 || !slices.Contains(gotFallback, e1) || !slices.Contains(gotFallback, e3) {
		t.Fatalf("expected [e1, e3], got %v", gotFallback)
	}

	ecs.Remove[velComp](store, e1)
	if ecs.Has[velComp](store, e1) {
		t.Fatal("expected velComp to be removed from e1")
	}

	store.DestroyEntity(e2)
	if store.HasEntity(e2) || store.EntityCount() != 2 {
		t.Fatalf("expected e2 destroyed and count 2, got count=%d", store.EntityCount())
	}
}
