package stage_test

import (
	"errors"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

func testEquipmentCatalog() (*item.Catalog, item.ItemDefinition, item.ItemDefinition, item.ItemDefinition) {
	dagger := item.ItemDefinition{
		ID:       "/weapons/rusty_dagger",
		Name:     "Rusty Dagger",
		Type:     item.ItemTypeEquipment,
		Category: "weapons",
		Weight:   1000,
		MaxStack: 1,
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
		MaxStack: 1,
		Value:    25,
		Slot:     item.EquipmentMainHandSlot,
		Weapon: &item.WeaponStats{
			BaseDamage:     14,
			MightScaling:   1.0,
			AttackInterval: item.Duration(1400 * time.Millisecond),
			Range:          2.4,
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
			mat.ID:    mat,
		},
	}
	return cat, dagger, sword, mat
}

func TestEquipUnequipSwapAndCapacity(t *testing.T) {
	cat, dagger, sword, mat := testEquipmentCatalog()
	inv := stage.NewInventory(2)
	eq := stage.NewEquipment()

	instDagger, _ := item.NewItemInstance(dagger)
	instSword, _ := item.NewItemInstance(sword)

	slotDagger, _ := inv.AddInstance(instDagger, dagger)
	slotSword, _ := inv.AddInstance(instSword, sword)

	// Invalid equip: non-equippable item rejected.
	invFull := stage.NewInventory(2)
	_, _, _ = invFull.AddStack(mat, 3)
	if _, _, err := stage.EquipFromSlot(&invFull, &eq, cat, 0); !errors.Is(err, stage.ErrNotEquippable) {
		t.Fatalf("expected ErrNotEquippable for material, got %v", err)
	}

	// Equip dagger from slot 0 -> moves out of inventory into main_hand.
	equipped, replaced, err := stage.EquipFromSlot(&inv, &eq, cat, slotDagger)
	if err != nil || replaced != nil || equipped.InstanceID != instDagger.ID {
		t.Fatalf("EquipFromSlot(dagger) = (%+v, %v, %v)", equipped, replaced, err)
	}
	if !inv.Slots[slotDagger].IsEmpty() {
		t.Fatalf("expected inv slot %d emptied after equip, got %+v", slotDagger, inv.Slots[slotDagger])
	}
	if inv.HasInstance(instDagger.ID) {
		t.Fatal("equipped item must not remain in inventory")
	}

	// Fill remaining empty slot in inventory, then swap sword into occupied main_hand.
	_, _, _ = inv.AddStack(mat, 2) // occupies slot 0
	equipped2, replaced2, err := stage.EquipFromSlot(&inv, &eq, cat, slotSword)
	if err != nil || replaced2 == nil || replaced2.InstanceID != instDagger.ID || equipped2.InstanceID != instSword.ID {
		t.Fatalf("EquipFromSlot(swap) = (%+v, %+v, %v)", equipped2, replaced2, err)
	}
	if inv.Slots[slotSword].InstanceID != instDagger.ID {
		t.Fatalf("expected replaced dagger in slot %d, got %+v", slotSword, inv.Slots[slotSword])
	}
	if got, ok := eq.Get(item.EquipmentMainHandSlot); !ok || got.InstanceID != instSword.ID {
		t.Fatalf("expected sword in main_hand, got %+v ok=%v", got, ok)
	}

	// Inventory is now completely full ([mat, dagger]) -> unequip sword fails cleanly without loss.
	if _, _, err := stage.UnequipToInventory(&inv, &eq, cat, item.EquipmentMainHandSlot); !errors.Is(err, stage.ErrInventoryFull) {
		t.Fatalf("expected ErrInventoryFull on unequip, got %v", err)
	}
	if got, ok := eq.Get(item.EquipmentMainHandSlot); !ok || got.InstanceID != instSword.ID {
		t.Fatal("failed unequip must preserve equipped sword")
	}

	// Free slot 0 -> unequip moves sword back with exact InstanceID.
	_, _ = inv.RemoveFromSlot(0, 2)
	unequipped, destSlot, err := stage.UnequipToInventory(&inv, &eq, cat, item.EquipmentMainHandSlot)
	if err != nil || destSlot != 0 || unequipped.InstanceID != instSword.ID {
		t.Fatalf("UnequipToInventory = (%+v, %d, %v)", unequipped, destSlot, err)
	}
	if _, stillEq := eq.Get(item.EquipmentMainHandSlot); stillEq {
		t.Fatal("expected main_hand empty after unequip")
	}
	if inv.Slots[0].InstanceID != instSword.ID {
		t.Fatalf("expected sword in slot 0 after unequip, got %+v", inv.Slots[0])
	}
}

func TestStagePlayerLifecyclePreservesEquipment(t *testing.T) {
	cat, dagger, _, _ := testEquipmentCatalog()
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	s.ItemCatalog = cat
	s.SetSpawnPoint(stage.DefaultSpawnPoint, stage.NewTransform(stage.Vec3{X: 10, Z: 10}))

	ch, _ := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Armored",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	p := &stage.Player{Character: ch}
	eid := s.AddPlayer(p, stage.DefaultSpawnPoint)

	inst, _ := item.NewItemInstance(dagger)
	inv, _ := stage.Get[stage.InventoryComponent](s.ECS, eid)
	eq, _ := stage.Get[stage.EquipmentComponent](s.ECS, eid)
	slot, err := inv.AddInstance(inst, dagger)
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
	eq2, ok := stage.Get[stage.EquipmentComponent](s.ECS, eid2)
	if !ok {
		t.Fatal("expected EquipmentComponent restored on re-entering stage")
	}
	if got, ok := eq2.Get(item.EquipmentMainHandSlot); !ok || got.InstanceID != inst.ID {
		t.Fatalf("expected main_hand restored on ECS, got %+v ok=%v", got, ok)
	}
}
