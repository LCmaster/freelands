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

func testEquipmentCatalog() (*item.Catalog, item.ItemDefinition, item.ItemDefinition, item.ItemDefinition, item.ItemDefinition) {
	dagger := item.ItemDefinition{
		ID:       "/weapons/relic_dagger",
		Name:     "Relic Dagger",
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
	sword := item.ItemDefinition{
		ID:       "/weapons/worn_shortsword",
		Name:     "Worn Shortsword",
		Type:     item.ItemTypeEquipment,
		Category: "weapons",
		Weight:   2500,
		MaxStack: 10,
		Value:    25,
		Slot:     item.EquipmentMainHandSlot,
		Weapon: &item.WeaponStats{
			BaseDamage:     14,
			MightScaling:   1.0,
			AttackInterval: item.Duration(1400 * time.Millisecond),
			Range:          2.4,
		},
	}
	axe := item.ItemDefinition{
		ID:       "/weapons/woodcutters_axe",
		Name:     "Woodcutter's Axe",
		Type:     item.ItemTypeEquipment,
		Category: "weapons",
		Weight:   4000,
		MaxStack: 10,
		Value:    45,
		Slot:     item.EquipmentMainHandSlot,
		Weapon: &item.WeaponStats{
			BaseDamage:     18,
			MightScaling:   1.5,
			AttackInterval: item.Duration(1800 * time.Millisecond),
			Range:          2.5,
		},
	}
	mat := item.ItemDefinition{
		ID:       "/materials/rat_tail",
		Name:     "Rat Tail",
		Type:     item.ItemTypeMaterial,
		Category: "materials",
		Weight:   150,
		MaxStack: 20,
		Slot:     item.EquipmentNoSlot,
	}
	cat := &item.Catalog{
		ItemDefinitions: map[item.ItemDefinitionID]item.ItemDefinition{
			dagger.ID: dagger,
			sword.ID:  sword,
			axe.ID:    axe,
			mat.ID:    mat,
		},
	}
	return cat, dagger, sword, axe, mat
}

func TestEquipUnequipSwapAndCapacity(t *testing.T) {
	cat, uniqueDagger, sword, axe, mat := testEquipmentCatalog()
	inv := stage.NewInventory(2)
	eq := stage.NewEquipment()

	instDagger, _ := item.NewItemInstance(uniqueDagger)
	slotDagger, _ := inv.AddInstance(instDagger, uniqueDagger)

	// Invalid equip: non-equippable item rejected.
	invFull := stage.NewInventory(2)
	_, _, _ = invFull.AddStack(mat, 3)
	if _, _, err := stage.EquipFromSlot(&invFull, &eq, cat, 0); !errors.Is(err, stage.ErrNotEquippable) {
		t.Fatalf("expected ErrNotEquippable for material, got %v", err)
	}

	// Equip unique dagger from slot 0 -> preserves InstanceID.
	equipped, replaced, err := stage.EquipFromSlot(&inv, &eq, cat, slotDagger)
	if err != nil || replaced != nil || equipped.InstanceID != instDagger.ID {
		t.Fatalf("EquipFromSlot(unique dagger) = (%+v, %v, %v)", equipped, replaced, err)
	}
	if !inv.Slots[slotDagger].IsEmpty() || inv.HasInstance(instDagger.ID) {
		t.Fatal("equipped unique item must not remain in inventory")
	}

	// Add stack of 2 shortswords into slot 1, and material into slot 0 (bag full: [mat, sword x2]).
	_, _, _ = inv.AddStack(mat, 2)
	_, _, _ = inv.AddStack(sword, 2)

	// Swapping from a stack of 2 shortswords against an equipped unique dagger requires a free slot -> fails atomically!
	if _, _, err := stage.EquipFromSlot(&inv, &eq, cat, 1); !errors.Is(err, stage.ErrInventoryFull) {
		t.Fatalf("expected ErrInventoryFull swapping partial stack with unique dagger, got %v", err)
	}
	if eq.Slots[item.EquipmentMainHandSlot].InstanceID != instDagger.ID || inv.Slots[1].Quantity != 2 {
		t.Fatal("failed stack swap must leave both equipment and inventory untouched")
	}

	// Drop 1 sword (leaving sword x1 in slot 1) -> swap now succeeds atomically (dagger lands in freed slot 1)!
	_, _ = inv.RemoveFromSlot(1, 1)
	equipped2, replaced2, err := stage.EquipFromSlot(&inv, &eq, cat, 1)
	if err != nil || replaced2 == nil || replaced2.InstanceID != instDagger.ID || equipped2.DefinitionID != sword.ID || !equipped2.InstanceID.IsNil() {
		t.Fatalf("EquipFromSlot(swap stackable) = (%+v, %+v, %v)", equipped2, replaced2, err)
	}
	if inv.Slots[1].InstanceID != instDagger.ID {
		t.Fatalf("expected replaced unique dagger in slot 1, got %+v", inv.Slots[1])
	}

	// Unequip stackable sword into completely full inventory with no sword stack -> ErrInventoryFull.
	if _, _, err := stage.UnequipToInventory(&inv, &eq, cat, item.EquipmentMainHandSlot); !errors.Is(err, stage.ErrInventoryFull) {
		t.Fatalf("expected ErrInventoryFull on unequip, got %v", err)
	}

	// Free slot 0 and add 2 swords (stackable slot 0: sword x2) -> unequip merges to sword x3 even with zero empty slots!
	_, _ = inv.RemoveFromSlot(0, 2)
	_, _, _ = inv.AddStack(sword, 2)
	unequipped, destSlot, err := stage.UnequipToInventory(&inv, &eq, cat, item.EquipmentMainHandSlot)
	if err != nil || destSlot != 0 || unequipped.DefinitionID != sword.ID || inv.Slots[0].Quantity != 3 {
		t.Fatalf("expected unequip merge into slot 0 (qty 3), got (%+v, slot=%d, err=%v, slots=%+v)", unequipped, destSlot, err, inv.Slots)
	}

	// Equip 1 sword from stack of 3 -> leaves sword x2 in slot 0, main_hand has sword x1 (nil InstanceID).
	eqSword, rep, err := stage.EquipFromSlot(&inv, &eq, cat, 0)
	if err != nil || rep != nil || eqSword.DefinitionID != sword.ID || eqSword.Quantity != 1 || !eqSword.InstanceID.IsNil() || inv.Slots[0].Quantity != 2 {
		t.Fatalf("expected equip from stack leaving qty 2, got (%+v, %+v, %v) slots=%+v", eqSword, rep, err, inv.Slots)
	}

	// Swap unique dagger into occupied stackable sword slot -> merges sword back into slot 0 (qty 3) and clears slot 1!
	eqDagger, repSword, err := stage.EquipFromSlot(&inv, &eq, cat, 1)
	if err != nil || repSword == nil || repSword.DefinitionID != sword.ID || eqDagger.InstanceID != instDagger.ID || inv.Slots[0].Quantity != 3 || !inv.Slots[1].IsEmpty() {
		t.Fatalf("expected unique dagger swap merging sword into slot 0, got (%+v, %+v, %v) slots=%+v", eqDagger, repSword, err, inv.Slots)
	}

	// Equipping stackable axe into slot 1 replaces unique dagger -> dagger moves to slot 1, axe in main_hand.
	_, _ = inv.RemoveFromSlot(1, 1)
	_, _, _ = inv.AddStack(axe, 1)
	eqAxe, repDag, err := stage.EquipFromSlot(&inv, &eq, cat, 1)
	if err != nil || repDag != nil || eqAxe.DefinitionID != axe.ID {
		// main_hand still had unique dagger, so repDag must be non-nil!
		if err != nil || repDag == nil || repDag.InstanceID != instDagger.ID || eqAxe.DefinitionID != axe.ID {
			t.Fatalf("expected axe swap with unique dagger, got (%+v, %+v, %v)", eqAxe, repDag, err)
		}
	}
	if inv.Slots[1].InstanceID != instDagger.ID {
		t.Fatalf("expected unique dagger in slot 1, got %+v", inv.Slots[1])
	}
}

func TestStagePlayerLifecyclePreservesEquipment(t *testing.T) {
	cat, uniqueDagger, sword, _, _ := testEquipmentCatalog()
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	s.ItemCatalog = cat
	s.SetSpawnPoint(stage.DefaultSpawnPoint, spatial.NewTransform(spatial.Vec3{X: 10, Z: 10}))

	ch, _ := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Armored",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	p := &stage.Player{Character: ch}
	eid := s.AddPlayer(p, stage.DefaultSpawnPoint)

	inst, _ := item.NewItemInstance(uniqueDagger)
	inv, _ := ecs.Get[stage.InventoryComponent](s.ECS, eid)
	eq, _ := ecs.Get[stage.EquipmentComponent](s.ECS, eid)
	slot, err := inv.AddInstance(inst, uniqueDagger)
	if err != nil {
		t.Fatalf("AddInstance failed: %v", err)
	}
	if _, _, err := stage.EquipFromSlot(inv, eq, cat, slot); err != nil {
		t.Fatalf("EquipFromSlot failed: %v", err)
	}

	s.RemovePlayer(ch.ID)
	if got, ok := p.Equipment.Get(item.EquipmentMainHandSlot); !ok || got.InstanceID != inst.ID {
		t.Fatalf("expected equipment preserved on stage.Player across RemovePlayer, got %+v ok=%v", got, ok)
	}

	eid2 := s.AddPlayer(p, stage.DefaultSpawnPoint)
	eq2, ok := ecs.Get[stage.EquipmentComponent](s.ECS, eid2)
	if !ok {
		t.Fatal("expected EquipmentComponent restored on re-entering stage")
	}
	if got, ok := eq2.Get(item.EquipmentMainHandSlot); !ok || got.InstanceID != inst.ID {
		t.Fatalf("expected main_hand restored on ECS, got %+v ok=%v", got, ok)
	}

	// Verify stackable equipment also persists across RemovePlayer/AddPlayer.
	inv2, _ := ecs.Get[stage.InventoryComponent](s.ECS, eid2)
	_, _, _ = inv2.AddStack(sword, 3)
	if _, _, err := stage.EquipFromSlot(inv2, eq2, cat, 0); err != nil {
		t.Fatalf("EquipFromSlot(stackable sword) failed: %v", err)
	}
	s.RemovePlayer(ch.ID)
	if got, ok := p.Equipment.Get(item.EquipmentMainHandSlot); !ok || got.DefinitionID != sword.ID || !got.InstanceID.IsNil() || got.Quantity != 1 {
		t.Fatalf("expected stackable sword equipped across RemovePlayer, got %+v ok=%v", got, ok)
	}
}
