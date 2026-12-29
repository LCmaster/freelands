package systems

import (
	"errors"
	"testing"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

func TestPickupWorldItems(t *testing.T) {
	itemCat, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	catalog, err := stage.LoadCatalog("../../../../data", itemCat)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}
	outfitter, err := catalog.ResolveStage("outfitter")
	if err != nil {
		t.Fatalf("ResolveStage(outfitter) failed: %v", err)
	}

	pickup := NewPickup()

	actorID := outfitter.SpawnEntity(uuid.New(), "Collector", stage.EntityPlayer, "", spatial.NewTransform(spatial.Vec3{X: 8.8, Z: 7.6}))
	ecs.Set(outfitter.ECS, actorID, stage.InventoryComponent{Slots: make([]stage.ItemEntry, 2)})

	daggerID := uuid.MustParse("55555555-0000-4000-8000-000000000007")
	daggerBefore, _ := ecs.Get[stage.ItemComponent](outfitter.ECS, daggerID)
	if !daggerBefore.Entry.InstanceID.IsNil() {
		t.Fatalf("expected stackable world dagger to have nil InstanceID, got %s", daggerBefore.Entry.InstanceID)
	}

	// Non-interactable display leather cap cannot be collected.
	capID := uuid.MustParse("55555555-0000-4000-8000-000000000008")
	if _, _, err := pickup.Pickup(outfitter, actorID, capID); !errors.Is(err, stage.ErrNotInteractable) {
		t.Fatalf("expected ErrNotInteractable for display cap, got %v", err)
	}
	if !outfitter.ECS.HasEntity(capID) {
		t.Fatal("non-interactable cap must remain in world")
	}

	// Out-of-range pickup fails without removing item.
	ecs.Set(outfitter.ECS, actorID, spatial.NewTransform(spatial.Vec3{X: 1, Z: 1}))
	if _, _, err := pickup.Pickup(outfitter, actorID, daggerID); !errors.Is(err, stage.ErrOutOfRange) {
		t.Fatalf("expected ErrOutOfRange, got %v", err)
	}
	if !outfitter.ECS.HasEntity(daggerID) {
		t.Fatal("out-of-range item must remain in world")
	}

	// Move in range, but dead actor cannot pick up.
	ecs.Set(outfitter.ECS, actorID, spatial.NewTransform(spatial.Vec3{X: 8.8, Z: 7.6}))
	ecs.Set(outfitter.ECS, actorID, stage.DeathComponent{})
	if _, _, err := pickup.Pickup(outfitter, actorID, daggerID); !errors.Is(err, stage.ErrNotInteractable) {
		t.Fatalf("expected ErrNotInteractable for dead actor, got %v", err)
	}
	ecs.Remove[stage.DeathComponent](outfitter.ECS, actorID)

	// Full inventory rejects pickup and keeps world entity untouched.
	ratTailDef, _ := itemCat.Get("/materials/rat_tail")
	invPtr, _ := ecs.Get[stage.InventoryComponent](outfitter.ECS, actorID)
	invPtr.Slots[0] = stage.ItemEntry{DefinitionID: ratTailDef.ID, Quantity: 20}
	invPtr.Slots[1] = stage.ItemEntry{DefinitionID: ratTailDef.ID, Quantity: 20}
	if _, _, err := pickup.Pickup(outfitter, actorID, daggerID); !errors.Is(err, stage.ErrInventoryFull) {
		t.Fatalf("expected ErrInventoryFull, got %v", err)
	}
	if !outfitter.ECS.HasEntity(daggerID) {
		t.Fatal("world dagger must remain when inventory is full")
	}

	// Free slot 1 and pick up dagger -> removes world entity and adds stackable entry.
	invPtr.Slots[1] = stage.ItemEntry{}
	entry, undoDagger, err := pickup.Pickup(outfitter, actorID, daggerID)
	if err != nil {
		t.Fatalf("Pickup(dagger) failed: %v", err)
	}
	if !entry.InstanceID.IsNil() || entry.DefinitionID != "/weapons/rusty_dagger" || entry.Quantity != 1 {
		t.Fatalf("unexpected transferred entry: %+v", entry)
	}
	if outfitter.ECS.HasEntity(daggerID) {
		t.Fatal("expected world dagger entity removed after pickup")
	}
	if invPtr.Slots[1].DefinitionID != "/weapons/rusty_dagger" || invPtr.Slots[1].Quantity != 1 {
		t.Fatalf("expected dagger in slot 1, got %+v", invPtr.Slots[1])
	}

	// Undo restores world item entity + interactable component and clears inventory; then re-pick up.
	undoDagger()
	if !outfitter.ECS.HasEntity(daggerID) || !invPtr.Slots[1].IsEmpty() {
		t.Fatal("expected Pickup undo to resurrect world dagger and clear inventory")
	}
	entry, _, err = pickup.Pickup(outfitter, actorID, daggerID)
	if err != nil || entry.DefinitionID != "/weapons/rusty_dagger" {
		t.Fatalf("re-Pickup(dagger) failed: %+v, %v", entry, err)
	}

	// Stackable world item merges into slot 0 (which has room for more? Replace slot 0 with qty 5 and test merge!).
	invPtr.Slots[0] = stage.ItemEntry{DefinitionID: ratTailDef.ID, Quantity: 5}
	tailWorldID := outfitter.SpawnItem(uuid.Nil, "", ratTailDef, 4, spatial.NewTransform(spatial.Vec3{X: 8.8, Z: 7.6}))
	ecs.Set(outfitter.ECS, tailWorldID, stage.InteractableComponent{Action: stage.ActionItemPickup, Label: "Pick up Rat Tail", Range: 2.5})

	tailEntry, _, err := pickup.Pickup(outfitter, actorID, tailWorldID)
	if err != nil {
		t.Fatalf("Pickup(rat_tail) failed: %v", err)
	}
	if tailEntry.Quantity != 4 || !tailEntry.InstanceID.IsNil() || invPtr.Slots[0].Quantity != 9 {
		t.Fatalf("expected merged stack qty 9, got entry=%+v slot0=%+v", tailEntry, invPtr.Slots[0])
	}
	if outfitter.ECS.HasEntity(tailWorldID) {
		t.Fatal("expected stackable world item removed after pickup")
	}
}
