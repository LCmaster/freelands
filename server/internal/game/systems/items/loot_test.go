package items

import (
	"errors"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/combat"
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

	var wolfID ecs.EntityID
	for id := range forest.ECS.Entities() {
		if ident, ok := ecs.Get[stage.IdentityComponent](forest.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/wolf" {
			wolfID = id
			break
		}
	}
	if wolfID == uuid.Nil {
		t.Fatal("expected wolf entity in forest")
	}

	wolfTr, _ := ecs.Get[spatial.Transform](forest.ECS, wolfID)
	playerID := forest.SpawnEntity(uuid.New(), "Looter", stage.EntityPlayer, "", *wolfTr)
	ecs.Set(forest.ECS, playerID, stage.InventoryComponent{Slots: make([]stage.ItemEntry, 2)})

	// Kill wolf and deterministically roll all wolf loot (wolf_pelt chance 1.0, leather_cap chance 0.35).
	combat.NewDamage().Apply(forest, stage.DamageEvent{StageID: forest.ID, Target: wolfID, RawAmount: 100})
	if !ecs.Has[stage.DeathComponent](forest.ECS, wolfID) {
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
	if ecs.Has[stage.LootContainerComponent](forest.ECS, wolfID) {
		t.Fatal("creature corpse must not hold LootContainerComponent directly")
	}
	bagIdent, ok := ecs.Get[stage.IdentityComponent](forest.ECS, bagID)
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
	if !items[1].InstanceID.IsNil() || items[0].DefinitionID != "/materials/wolf_pelt" || items[1].DefinitionID != "/armor/leather_cap" || items[1].Quantity != 1 {
		t.Fatalf("unexpected rolled wolf loot items: %+v", items)
	}

	// Fill inventory completely -> Take fails cleanly and preserves loot bag items.
	invPtr, _ := ecs.Get[stage.InventoryComponent](forest.ECS, playerID)
	ratTailDef, _ := itemCat.Get("/materials/rat_tail")
	invPtr.Slots[0] = stage.ItemEntry{DefinitionID: ratTailDef.ID, Quantity: 20}
	invPtr.Slots[1] = stage.ItemEntry{DefinitionID: ratTailDef.ID, Quantity: 20}
	if _, _, _, err := loot.Take(forest, playerID, bagID, 1, 0); !errors.Is(err, stage.ErrInventoryFull) {
		t.Fatalf("expected ErrInventoryFull, got %v", err)
	}
	if _, curItems, _ := loot.Open(forest, playerID, bagID); len(curItems) != 2 {
		t.Fatalf("failed Take must preserve loot bag items, got %+v", curItems)
	}

	// Partial stack overflow leaves remainder in container.
	invPtr.Slots[0] = stage.ItemEntry{DefinitionID: ratTailDef.ID, Quantity: 18} // room for 2 more in slot 0
	invPtr.Slots[1] = stage.ItemEntry{DefinitionID: "/armor/padded_tunic", Quantity: 1}
	chestID := forest.SpawnEntity(uuid.New(), "Chest", stage.EntityObject, "", *wolfTr)
	ecs.Set(forest.ECS, chestID, stage.InteractableComponent{Action: stage.ActionContainerOpen, Label: "Open Chest", Range: 3.0})
	ecs.Set(forest.ECS, chestID, stage.LootContainerComponent{
		Name: "Chest",
		Items: []stage.ItemEntry{
			{DefinitionID: ratTailDef.ID, Quantity: 3},
		},
	})
	takenTail, remChest, _, err := loot.Take(forest, playerID, chestID, 0, 0)
	if err != nil {
		t.Fatalf("partial stack Take failed: %v", err)
	}
	if takenTail.Quantity != 2 || len(remChest) != 1 || remChest[0].Quantity != 1 || invPtr.Slots[0].Quantity != 20 {
		t.Fatalf("expected 2 taken and 1 remaining in chest, got taken=%+v rem=%+v slot0=%+v", takenTail, remChest, invPtr.Slots[0])
	}

	// Clear inventory -> loot both items off loot bag -> loot bag despawns on empty.
	invPtr.Slots[0] = stage.ItemEntry{}
	invPtr.Slots[1] = stage.ItemEntry{}

	takenCap, remBag, _, err := loot.Take(forest, playerID, bagID, 1, 0)
	if err != nil || !takenCap.InstanceID.IsNil() || takenCap.DefinitionID != "/armor/leather_cap" || len(remBag) != 1 {
		t.Fatalf("Take(cap) = (%+v, %+v, %v)", takenCap, remBag, err)
	}
	if invPtr.Slots[0].DefinitionID != "/armor/leather_cap" || invPtr.Slots[0].Quantity != 1 {
		t.Fatalf("expected cap in player inventory slot 0, got %+v", invPtr.Slots[0])
	}

	takenPelt, remBag, undoEmptyBag, err := loot.Take(forest, playerID, bagID, 0, 0)
	if err != nil || takenPelt.DefinitionID != "/materials/wolf_pelt" || len(remBag) != 0 {
		t.Fatalf("Take(pelt) = (%+v, %+v, %v)", takenPelt, remBag, err)
	}
	if forest.ECS.HasEntity(bagID) {
		t.Fatal("expected empty loot bag entity despawned after taking all items")
	}
	// Undo taking the last item resurrects the despawned bag and restores inventory; then re-take to finish.
	undoEmptyBag()
	if !forest.ECS.HasEntity(bagID) || !invPtr.Slots[1].IsEmpty() {
		t.Fatal("expected Take undo to resurrect despawned bag and clear taken slot")
	}
	takenPelt, remBag, _, err = loot.Take(forest, playerID, bagID, 0, 0)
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
	bagLC, _ := ecs.Get[stage.LootContainerComponent](forest.ECS, expBagID)
	bagLC.ExpiresAt = time.Now().Add(-time.Second)
	loot.Tick(forest, 0.05)
	if forest.ECS.HasEntity(expBagID) {
		t.Fatal("expected expired loot bag despawned on Loot.Tick")
	}
	if !forest.ECS.HasEntity(chestID) {
		t.Fatal("static chest without ExpiresAt should not be despawned by Loot.Tick")
	}

	// Clear inventory then test partial take of a stack leaving remainder intact; invalid/over-sized takes fail cleanly.
	invPtr.Slots[0] = stage.ItemEntry{}
	invPtr.Slots[1] = stage.ItemEntry{}
	partialBagID := loot.spawnLootBag(forest, "Loot Bag", wolfTr.Position, []stage.ItemEntry{
		{DefinitionID: ratTailDef.ID, Quantity: 5},
		{DefinitionID: "/armor/leather_cap", Quantity: 1},
	})
	if _, _, _, err := loot.Take(forest, playerID, partialBagID, 0, 6); !errors.Is(err, stage.ErrInsufficientQuantity) {
		t.Fatalf("expected ErrInsufficientQuantity taking 6 of 5, got %v", err)
	}
	if _, _, _, err := loot.Take(forest, playerID, partialBagID, 0, -1); !errors.Is(err, stage.ErrInvalidQuantity) {
		t.Fatalf("expected ErrInvalidQuantity taking -1, got %v", err)
	}
	if _, _, _, err := loot.Take(forest, playerID, partialBagID, 1, 2); !errors.Is(err, stage.ErrInsufficientQuantity) {
		t.Fatalf("expected ErrInsufficientQuantity taking 2 of 1 non-stackable item, got %v", err)
	}
	partialTaken, remPartial, _, err := loot.Take(forest, playerID, partialBagID, 0, 2)
	if err != nil || partialTaken.Quantity != 2 || len(remPartial) != 2 || remPartial[0].Quantity != 3 {
		t.Fatalf("partial Take(2 of 5) = (%+v, %+v, %v)", partialTaken, remPartial, err)
	}
	if !forest.ECS.HasEntity(partialBagID) {
		t.Fatal("loot bag with remaining items must not despawn")
	}
}

func TestDropFromInventoryGatheringSplittingIdentityAndRollback(t *testing.T) {
	itemCat, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	stageCat, err := stage.LoadCatalog("../../../../data", itemCat)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}
	town, err := stageCat.ResolveStage("town_square")
	if err != nil {
		t.Fatalf("ResolveStage(town_square) failed: %v", err)
	}

	daggerDef, _ := itemCat.Get("/weapons/rusty_dagger")
	tailDef, _ := itemCat.Get("/materials/rat_tail")
	goldDef, _ := itemCat.Get(item.GoldCoinDefinitionID)

	inv := stage.NewInventory(6)
	_, _, _ = inv.AddStack(daggerDef, 1) // slot 0
	_, _, _ = inv.AddStack(tailDef, 5)   // slot 1
	_, _, _ = inv.AddStack(tailDef, 2)   // slot 1 -> total 7 rat tails
	_, _, _ = inv.AddStack(goldDef, 25)  // slot 2

	ch, _ := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Dropper",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	p := &stage.Player{Character: ch, Inventory: inv}
	town.AddPlayer(p, stage.DefaultSpawnPoint)

	// Static crate nearby must NOT absorb dropped player items.
	crateID := town.SpawnEntity(uuid.New(), "Crate", stage.EntityObject, "", spatial.NewTransform(spatial.Vec3{X: 20, Z: 20}))
	ecs.Set(town.ECS, crateID, stage.InteractableComponent{Action: stage.ActionContainerOpen, Label: "Search Crate", Range: 3.0})
	ecs.Set(town.ECS, crateID, stage.LootContainerComponent{Name: "Crate", Items: nil})

	invPtr, _ := ecs.Get[stage.InventoryComponent](town.ECS, p.EntityID)
	ecs.Set(town.ECS, p.EntityID, spatial.NewTransform(spatial.Vec3{X: 20, Z: 20}))

	now := time.Unix(4000, 0).UTC()
	loot := &Loot{Now: func() time.Time { return now }}

	// Drop Rusty Dagger at (20, 20) -> creates Loot Bag (not crate).
	res1, _, err := loot.DropFromInventory(town, p, 0, 1)
	if err != nil {
		t.Fatalf("DropFromInventory(dagger) failed: %v", err)
	}
	if res1.BagID == uuid.Nil || res1.BagID == crateID || !res1.Entry.InstanceID.IsNil() || res1.Entry.DefinitionID != daggerDef.ID {
		t.Fatalf("unexpected drop1 result: %+v (crate=%s)", res1, crateID)
	}
	if !invPtr.Slots[0].IsEmpty() {
		t.Fatalf("expected slot 0 cleared after dropping dagger, got %+v", invPtr.Slots[0])
	}

	// Move slightly within gather radius (<= 1.5m), drop 3 of 7 rat tails -> gathers into same bag!
	ecs.Set(town.ECS, p.EntityID, spatial.NewTransform(spatial.Vec3{X: 20.8, Z: 20.5}))
	res2, _, err := loot.DropFromInventory(town, p, 1, 3)
	if err != nil || res2.BagID != res1.BagID || invPtr.Slots[1].Quantity != 4 {
		t.Fatalf("expected partial tail drop to gather into bag %s, got res=%+v err=%v slot1=%+v", res1.BagID, res2, err, invPtr.Slots[1])
	}

	// Drop remaining 4 rat tails -> merges into existing rat_tail stack (3+4=7) in the same bag!
	res3, _, err := loot.DropFromInventory(town, p, 1, 0)
	if err != nil || res3.BagID != res1.BagID || !invPtr.Slots[1].IsEmpty() {
		t.Fatalf("expected second tail drop to gather and merge into bag %s, got res=%+v err=%v slot1=%+v", res1.BagID, res3, err, invPtr.Slots[1])
	}

	_, bagItems, err := loot.Open(town, p.EntityID, res1.BagID)
	if err != nil || len(bagItems) != 2 {
		t.Fatalf("expected 2 merged entries in bag (dagger + 7x rat_tail), got items=%+v err=%v", bagItems, err)
	}
	if bagItems[0].DefinitionID != daggerDef.ID || bagItems[0].Quantity != 1 || bagItems[1].DefinitionID != tailDef.ID || bagItems[1].Quantity != 7 {
		t.Fatalf("unexpected gathered bag items: %+v", bagItems)
	}

	// Move far (> 1.5m away) and drop gold coins -> creates a distinct second Loot Bag.
	ecs.Set(town.ECS, p.EntityID, spatial.NewTransform(spatial.Vec3{X: 25, Z: 25}))
	resFar, _, err := loot.DropFromInventory(town, p, 2, 10)
	if err != nil || resFar.BagID == uuid.Nil || resFar.BagID == res1.BagID || invPtr.Slots[2].Quantity != 15 {
		t.Fatalf("expected second distinct bag at far location, got res=%+v bag1=%s err=%v slot2=%+v", resFar, res1.BagID, err, invPtr.Slots[2])
	}

	// Undo closure rolls back both inventory and Loot Bag state atomically.
	_, undoDropMerge, err := loot.DropFromInventory(town, p, 2, 5)
	if err != nil {
		t.Fatalf("DropFromInventory(gold into far bag) failed: %v", err)
	}
	undoDropMerge()
	if invPtr.Slots[2].Quantity != 15 {
		t.Fatalf("expected slot 2 restored to 15 coins after undo, got %+v", invPtr.Slots[2])
	}
	_, farItems, _ := loot.Open(town, p.EntityID, resFar.BagID)
	if len(farItems) != 1 || farItems[0].Quantity != 10 {
		t.Fatalf("expected far bag items rolled back to 10 coins, got %+v", farItems)
	}

	// Undo on a brand new bag removes the newly spawned bag cleanly.
	ecs.Set(town.ECS, p.EntityID, spatial.NewTransform(spatial.Vec3{X: 30, Z: 30}))
	_, undoNewBag, err := loot.DropFromInventory(town, p, 2, 5)
	if err != nil {
		t.Fatalf("DropFromInventory(new bag) failed: %v", err)
	}
	undoNewBag()
	bagCount := 0
	for id := range lootContainerQuery.Iter(town.ECS) {
		if ident, ok := ecs.Get[stage.IdentityComponent](town.ECS, id); ok && ident.ArchetypeID == stage.ArchetypeLootBag {
			bagCount++
		}
	}
	if bagCount != 2 {
		t.Fatalf("expected rolled-back new bag removed so only 2 loot bags remain, got %d", bagCount)
	}

	// Dead player cannot drop items.
	ecs.Set(town.ECS, p.EntityID, stage.DeathComponent{KilledBy: uuid.New()})
	if _, _, err := loot.DropFromInventory(town, p, 2, 5); !errors.Is(err, ErrActorDead) {
		t.Fatalf("expected ErrActorDead when dead, got %v", err)
	}
}
