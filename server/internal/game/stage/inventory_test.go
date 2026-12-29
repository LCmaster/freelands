package stage_test

import (
	"errors"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

func testInventoryItemCatalog() (*item.Catalog, item.ItemDefinition, item.ItemDefinition) {
	stackable := item.ItemDefinition{
		ID:       "/materials/rat_tail",
		Name:     "Rat Tail",
		Type:     item.ItemTypeMaterial,
		Category: "materials",
		Weight:   150,
		MaxStack: 5,
		Value:    6,
		Slot:     item.EquipmentNoSlot,
	}
	dagger := item.ItemDefinition{
		ID:       "/weapons/rusty_dagger",
		Name:     "Rusty Dagger",
		Type:     item.ItemTypeEquipment,
		Category: "weapons",
		Weight:   1000,
		MaxStack: 1,
		Unique:   true,
		Value:    10,
		Slot:     item.EquipmentMainHandSlot,
		Weapon: &item.WeaponStats{
			BaseDamage:     10,
			MightScaling:   0.5,
			AttackInterval: item.Duration(1100 * time.Millisecond),
			Range:          2.2,
		},
	}
	cat := &item.Catalog{
		ItemDefinitions: map[item.ItemDefinitionID]item.ItemDefinition{
			stackable.ID: stackable,
			dagger.ID:    dagger,
		},
	}
	return cat, stackable, dagger
}

func TestInventoryAddStackMergeOverflowAndPartial(t *testing.T) {
	cat, ratTail, dagger := testInventoryItemCatalog()
	inv := stage.NewInventory(3)

	// Invalid quantities and non-stackable rejection.
	if _, _, err := inv.AddStack(ratTail, 0); !errors.Is(err, stage.ErrInvalidQuantity) {
		t.Fatalf("expected ErrInvalidQuantity for 0, got %v", err)
	}
	if _, _, err := inv.AddStack(ratTail, -2); !errors.Is(err, stage.ErrInvalidQuantity) {
		t.Fatalf("expected ErrInvalidQuantity for -2, got %v", err)
	}
	if _, _, err := inv.AddStack(dagger, 1); !errors.Is(err, stage.ErrNotStackable) {
		t.Fatalf("expected ErrNotStackable for dagger, got %v", err)
	}

	// Add 3 -> 1 slot of 3.
	added, rem, err := inv.AddStack(ratTail, 3)
	if err != nil || added != 3 || rem != 0 {
		t.Fatalf("AddStack(3) = (%d, %d, %v), want (3, 0, nil)", added, rem, err)
	}

	// Merge 4 more -> slot 0 fills to 5, slot 1 gets 2.
	added, rem, err = inv.AddStack(ratTail, 4)
	if err != nil || added != 4 || rem != 0 {
		t.Fatalf("AddStack(4) = (%d, %d, %v), want (4, 0, nil)", added, rem, err)
	}
	if inv.Slots[0].Quantity != 5 || inv.Slots[1].Quantity != 2 || !inv.Slots[2].IsEmpty() {
		t.Fatalf("unexpected slots after merge: %+v", inv.Slots)
	}
	if !inv.Slots[0].InstanceID.IsNil() || !inv.Slots[1].InstanceID.IsNil() {
		t.Fatal("stackable entries must keep nil InstanceID")
	}

	// Partial addition when capacity is nearly exhausted: capacity remaining = 3 (slot 1) + 5 (slot 2) = 8.
	added, rem, err = inv.AddStack(ratTail, 10)
	if err != nil || added != 8 || rem != 2 {
		t.Fatalf("AddStack(10) = (%d, %d, %v), want (8, 2, nil)", added, rem, err)
	}
	if inv.TotalQuantity(ratTail.ID) != 15 {
		t.Fatalf("expected total 15, got %d", inv.TotalQuantity(ratTail.ID))
	}
	for i := range inv.Slots {
		if err := inv.Slots[i].Validate(cat); err != nil {
			t.Fatalf("slot %d failed validation: %v", i, err)
		}
	}

	// Completely full inventory returns ErrInventoryFull with full remainder.
	added, rem, err = inv.AddStack(ratTail, 1)
	if !errors.Is(err, stage.ErrInventoryFull) || added != 0 || rem != 1 {
		t.Fatalf("AddStack on full inv = (%d, %d, %v), want (0, 1, ErrInventoryFull)", added, rem, err)
	}
}

func TestInventoryAddAndRemoveInstance(t *testing.T) {
	cat, ratTail, dagger := testInventoryItemCatalog()
	inv := stage.NewInventory(2)

	inst1, err := item.NewItemInstance(dagger)
	if err != nil {
		t.Fatalf("NewItemInstance failed: %v", err)
	}
	inst2, err := item.NewItemInstance(dagger)
	if err != nil {
		t.Fatalf("NewItemInstance failed: %v", err)
	}

	// Stackable rejected by AddInstance.
	if _, err := inv.AddInstance(item.NewItem(ratTail.ID), ratTail); !errors.Is(err, stage.ErrNotInstance) {
		t.Fatalf("expected ErrNotInstance for stackable, got %v", err)
	}

	slot, err := inv.AddInstance(inst1, dagger)
	if err != nil || slot != 0 {
		t.Fatalf("AddInstance(inst1) = (%d, %v), want (0, nil)", slot, err)
	}
	// Duplicate instance ID rejected.
	if _, err := inv.AddInstance(inst1, dagger); !errors.Is(err, stage.ErrDuplicateInstance) {
		t.Fatalf("expected ErrDuplicateInstance, got %v", err)
	}

	slot, err = inv.AddInstance(inst2, dagger)
	if err != nil || slot != 1 {
		t.Fatalf("AddInstance(inst2) = (%d, %v), want (1, nil)", slot, err)
	}

	// Full inventory rejects third instance.
	inst3, _ := item.NewItemInstance(dagger)
	if _, err := inv.AddInstance(inst3, dagger); !errors.Is(err, stage.ErrInventoryFull) {
		t.Fatalf("expected ErrInventoryFull, got %v", err)
	}

	// Remove by instance ID clears exact slot.
	removed, removedSlot, err := inv.RemoveInstance(inst1.ID)
	if err != nil || removedSlot != 0 || removed.InstanceID != inst1.ID {
		t.Fatalf("RemoveInstance(inst1) = (%+v, %d, %v)", removed, removedSlot, err)
	}
	if !inv.Slots[0].IsEmpty() {
		t.Fatalf("expected slot 0 cleared, got %+v", inv.Slots[0])
	}
	if err := inv.Slots[1].Validate(cat); err != nil {
		t.Fatalf("slot 1 failed validation: %v", err)
	}
}

func TestInventoryRemoveStackAndSlot(t *testing.T) {
	inv := stage.NewInventory(3)
	_, ratTail, _ := testInventoryItemCatalog()
	_, _, _ = inv.AddStack(ratTail, 7) // slots: [5, 2, empty]

	// Over-removal fails without modifying slots.
	if err := inv.RemoveStack(ratTail.ID, 8); !errors.Is(err, stage.ErrInsufficientQuantity) {
		t.Fatalf("expected ErrInsufficientQuantity, got %v", err)
	}
	if inv.TotalQuantity(ratTail.ID) != 7 {
		t.Fatalf("expected unmodified total 7, got %d", inv.TotalQuantity(ratTail.ID))
	}

	// Remove 3 clears slot 1 (2) and reduces slot 0 by 1 (to 4).
	if err := inv.RemoveStack(ratTail.ID, 3); err != nil {
		t.Fatalf("RemoveStack(3) failed: %v", err)
	}
	if inv.Slots[0].Quantity != 4 || !inv.Slots[1].IsEmpty() {
		t.Fatalf("unexpected slots after RemoveStack(3): %+v", inv.Slots)
	}

	// RemoveFromSlot partial and clearing.
	removed, err := inv.RemoveFromSlot(0, 4)
	if err != nil || removed.Quantity != 4 || !inv.Slots[0].IsEmpty() {
		t.Fatalf("RemoveFromSlot(0, 4) = (%+v, %v), slots=%+v", removed, err, inv.Slots)
	}
}

func TestStagePlayerLifecycleInitializesAndPreservesInventory(t *testing.T) {
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	s.SetSpawnPoint(stage.DefaultSpawnPoint, spatial.NewTransform(spatial.Vec3{X: 10, Z: 10}))

	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Packer",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}

	p := &stage.Player{Character: ch}
	eid := s.AddPlayer(p, stage.DefaultSpawnPoint)
	ecsInv, ok := ecs.Get[stage.InventoryComponent](s.ECS, eid)
	if !ok || ecsInv.Capacity() != stage.DefaultInventoryCapacity {
		t.Fatalf("expected default %d-slot InventoryComponent on player, got %+v ok=%v", stage.DefaultInventoryCapacity, ecsInv, ok)
	}

	_, ratTail, _ := testInventoryItemCatalog()
	if _, _, err := ecsInv.AddStack(ratTail, 3); err != nil {
		t.Fatalf("AddStack on ECS inventory failed: %v", err)
	}

	s.RemovePlayer(ch.ID)
	if p.Inventory.TotalQuantity(ratTail.ID) != 3 {
		t.Fatalf("expected RemovePlayer to preserve inventory on stage.Player, got %+v", p.Inventory.Slots)
	}

	eid2 := s.AddPlayer(p, stage.DefaultSpawnPoint)
	ecsInv2, ok := ecs.Get[stage.InventoryComponent](s.ECS, eid2)
	if !ok || ecsInv2.TotalQuantity(ratTail.ID) != 3 {
		t.Fatalf("expected re-entering stage to restore inventory on ECS, got %+v", ecsInv2)
	}
}
