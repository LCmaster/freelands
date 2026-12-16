package systems

import (
	"errors"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

func TestLootBagGenerationAndTransfers(t *testing.T) {
	itemCat, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	catalog, err := stage.LoadCatalog("../../../../data", itemCat)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}
	forest, err := catalog.ResolveStage("forest")
	if err != nil {
		t.Fatalf("ResolveStage(forest) failed: %v", err)
	}

	var wolfID stage.EntityID
	for id := range forest.ECS.Entities() {
		if ident, ok := stage.Get[stage.IdentityComponent](forest.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/wolf" {
			wolfID = id
			break
		}
	}
	if wolfID == uuid.Nil {
		t.Fatal("expected wolf entity in forest")
	}

	wolfTr, _ := stage.Get[stage.Transform](forest.ECS, wolfID)
	playerID := forest.SpawnEntity(uuid.New(), "Looter", stage.EntityPlayer, "", *wolfTr)
	stage.Set(forest.ECS, playerID, stage.InventoryComponent{Slots: make([]stage.ItemEntry, 2)})

	// Kill wolf and deterministically roll all wolf loot (wolf_pelt chance 1.0, leather_cap chance 0.35).
	NewDamage().Apply(forest, stage.DamageEvent{StageID: forest.ID, Target: wolfID, RawAmount: 100})
	if !stage.Has[stage.DeathComponent](forest.ECS, wolfID) {
		t.Fatal("expected wolf to have DeathComponent")
	}

	loot := &Loot{
		RandFloat: func() float64 { return 0.1 },
		RandIntN:  func(int) int { return 0 },
	}
	bagID := loot.GenerateForCreature(forest, wolfID)
	if bagID == uuid.Nil || bagID == wolfID {
		t.Fatalf("expected dedicated loot bag EntityID distinct from wolfID, got %s", bagID)
	}
	if stage.Has[stage.LootContainerComponent](forest.ECS, wolfID) {
		t.Fatal("creature corpse must not hold LootContainerComponent directly")
	}
	bagIdent, ok := stage.Get[stage.IdentityComponent](forest.ECS, bagID)
	if !ok || bagIdent.Kind != stage.EntityObject || bagIdent.ArchetypeID != stage.ArchetypeLootBag {
		t.Fatalf("unexpected loot bag identity: %+v ok=%v", bagIdent, ok)
	}
	if arch, ok := catalog.Archetypes[stage.ArchetypeLootBag]; !ok || arch.Kind != stage.EntityObject {
		t.Fatalf("expected %s object archetype in catalog, got %+v ok=%v", stage.ArchetypeLootBag, arch, ok)
	}

	name, items, err := loot.Open(forest, playerID, bagID)
	if err != nil {
		t.Fatalf("Loot.Open failed: %v", err)
	}
	if name == "" || len(items) != 2 {
		t.Fatalf("expected 2 rolled wolf items in loot bag, got name=%q items=%+v", name, items)
	}
	capInstID := items[1].InstanceID
	if capInstID.IsNil() || items[0].DefinitionID != "/materials/wolf_pelt" || items[1].DefinitionID != "/armor/leather_cap" {
		t.Fatalf("unexpected rolled wolf loot items: %+v", items)
	}

	// Fill inventory completely -> Take fails cleanly and preserves loot bag items.
	invPtr, _ := stage.Get[stage.InventoryComponent](forest.ECS, playerID)
	ratTailDef, _ := itemCat.Get("/materials/rat_tail")
	invPtr.Slots[0] = stage.ItemEntry{DefinitionID: ratTailDef.ID, Quantity: 20}
	invPtr.Slots[1] = stage.ItemEntry{DefinitionID: ratTailDef.ID, Quantity: 20}
	if _, _, err := loot.Take(forest, playerID, bagID, 1); !errors.Is(err, stage.ErrInventoryFull) {
		t.Fatalf("expected ErrInventoryFull, got %v", err)
	}
	if _, curItems, _ := loot.Open(forest, playerID, bagID); len(curItems) != 2 {
		t.Fatalf("failed Take must preserve loot bag items, got %+v", curItems)
	}

	// Partial stack overflow leaves remainder in container.
	invPtr.Slots[0] = stage.ItemEntry{DefinitionID: ratTailDef.ID, Quantity: 18} // room for 2 more in slot 0
	invPtr.Slots[1] = stage.ItemEntry{DefinitionID: "/armor/padded_tunic", InstanceID: item.NewItemID(), Quantity: 1}
	chestID := forest.SpawnEntity(uuid.New(), "Chest", stage.EntityObject, "", *wolfTr)
	stage.Set(forest.ECS, chestID, stage.InteractableComponent{Action: stage.ActionContainerOpen, Label: "Open Chest", Range: 3.0})
	stage.Set(forest.ECS, chestID, stage.LootContainerComponent{
		Name: "Chest",
		Items: []stage.ItemEntry{
			{DefinitionID: ratTailDef.ID, Quantity: 3},
		},
	})
	takenTail, remChest, err := loot.Take(forest, playerID, chestID, 0)
	if err != nil {
		t.Fatalf("partial stack Take failed: %v", err)
	}
	if takenTail.Quantity != 2 || len(remChest) != 1 || remChest[0].Quantity != 1 || invPtr.Slots[0].Quantity != 20 {
		t.Fatalf("expected 2 taken and 1 remaining in chest, got taken=%+v rem=%+v slot0=%+v", takenTail, remChest, invPtr.Slots[0])
	}

	// Clear inventory -> loot both items off loot bag -> InstanceID preserved and loot bag despawns on empty.
	invPtr.Slots[0] = stage.ItemEntry{}
	invPtr.Slots[1] = stage.ItemEntry{}

	takenCap, remBag, err := loot.Take(forest, playerID, bagID, 1)
	if err != nil || takenCap.InstanceID != capInstID || len(remBag) != 1 {
		t.Fatalf("Take(cap) = (%+v, %+v, %v)", takenCap, remBag, err)
	}
	if !invPtr.HasInstance(capInstID) {
		t.Fatalf("expected cap instance %s in player inventory", capInstID)
	}

	takenPelt, remBag, err := loot.Take(forest, playerID, bagID, 0)
	if err != nil || takenPelt.DefinitionID != "/materials/wolf_pelt" || len(remBag) != 0 {
		t.Fatalf("Take(pelt) = (%+v, %+v, %v)", takenPelt, remBag, err)
	}
	if forest.ECS.HasEntity(bagID) {
		t.Fatal("expected empty loot bag entity despawned after taking all items")
	}

	// Verify expired loot bags despawn on Loot.Tick while static chests (zero ExpiresAt) stay.
	expBagID := loot.GenerateForCreature(forest, wolfID)
	if expBagID == uuid.Nil {
		t.Fatal("expected second loot bag for expiry check")
	}
	bagLC, _ := stage.Get[stage.LootContainerComponent](forest.ECS, expBagID)
	bagLC.ExpiresAt = time.Now().Add(-time.Second)
	loot.Tick(forest, 0.05)
	if forest.ECS.HasEntity(expBagID) {
		t.Fatal("expected expired loot bag despawned on Loot.Tick")
	}
	if !forest.ECS.HasEntity(chestID) {
		t.Fatal("static chest without ExpiresAt should not be despawned by Loot.Tick")
	}
}
