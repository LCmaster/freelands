package systems

import (
	"errors"
	"testing"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

func TestMerchantBuySellAndAtomicity(t *testing.T) {
	itemCat, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	shopCat, err := item.LoadMerchantCatalog("../../../../data", itemCat)
	if err != nil {
		t.Fatalf("item.LoadMerchantCatalog failed: %v", err)
	}
	stageCat, err := stage.LoadCatalog("../../../../data", itemCat)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}

	outfitter, err := stageCat.ResolveStage("outfitter")
	if err != nil {
		t.Fatalf("ResolveStage(outfitter) failed: %v", err)
	}

	merchantID := uuid.MustParse("55555555-0000-4000-8000-000000000002")
	merch := NewMerchant(shopCat)
	if !merch.IsMerchant(outfitter, merchantID) {
		t.Fatal("expected Shop Keeper entity to be recognized as merchant")
	}

	goldDef, ok := itemCat.Get(item.GoldCoinDefinitionID)
	if !ok {
		t.Fatalf("expected %s in catalog", item.GoldCoinDefinitionID)
	}

	ch, _ := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Buyer",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	inv := stage.NewInventory(3) // slot 0: coins, slots 1-2: purchased gear
	if _, _, err := inv.AddStack(goldDef, 50); err != nil {
		t.Fatalf("seed gold coins failed: %v", err)
	}
	p := &stage.Player{Character: ch, Inventory: inv}
	outfitter.AddPlayer(p, stage.DefaultSpawnPoint)
	// Move player in range of merchant at (10, 0, 5).
	ecs.Set(outfitter.ECS, p.EntityID, spatial.NewTransform(spatial.Vec3{X: 10, Z: 6.5}))

	invPtr, _ := ecs.Get[stage.InventoryComponent](outfitter.ECS, p.EntityID)

	name, greeting, offers, err := merch.Open(outfitter, p.EntityID, merchantID)
	if err != nil || name != "Shop Keeper" || greeting == "" || len(offers) != 6 {
		t.Fatalf("Merchant.Open = (%q, %q, len=%d, %v)", name, greeting, len(offers), err)
	}

	// Buy worn_shortsword (price 25, stock 3) -> succeeds, gold 50 -> 25 in slot 0, sword in slot 1 (stackable), stock 3 -> 2.
	bought, _, err := merch.Buy(outfitter, p, merchantID, "/weapons/worn_shortsword", 1)
	if err != nil || !bought.InstanceID.IsNil() || bought.Quantity != 1 || invPtr.TotalQuantity64(item.GoldCoinDefinitionID) != 25 {
		t.Fatalf("Buy(shortsword) = (%+v, %v) gold=%d", bought, err, invPtr.TotalQuantity64(item.GoldCoinDefinitionID))
	}

	// Cannot sell currency item itself.
	if _, _, err := merch.Sell(outfitter, p, merchantID, 0, 1); !errors.Is(err, ErrCannotSellCurrency) {
		t.Fatalf("expected ErrCannotSellCurrency selling coins, got %v", err)
	}

	// Buying more stackable daggers than gold allows fails with ErrInsufficientGold.
	if _, _, err := merch.Buy(outfitter, p, merchantID, "/weapons/rusty_dagger", 3); !errors.Is(err, ErrInsufficientGold) {
		t.Fatalf("expected ErrInsufficientGold buying 3 daggers for 30g with 25g, got %v", err)
	}

	// Woodcutter's axe costs 45 > remaining gold 25 -> ErrInsufficientGold, state untouched.
	if _, _, err := merch.Buy(outfitter, p, merchantID, "/weapons/woodcutters_axe", 1); !errors.Is(err, ErrInsufficientGold) {
		t.Fatalf("expected ErrInsufficientGold, got %v", err)
	}

	// Undo closure rolls back coins, stock, AND inventory atomically.
	_, undoBuy, err := merch.Buy(outfitter, p, merchantID, "/weapons/rusty_dagger", 1)
	if err != nil {
		t.Fatalf("Buy(dagger) for undo test failed: %v", err)
	}
	undoBuy()
	if invPtr.TotalQuantity64(item.GoldCoinDefinitionID) != 25 || invPtr.EmptySlotCount() != 1 {
		t.Fatalf("expected atomic rollback on buy undo, got gold=%d emptySlots=%d", invPtr.TotalQuantity64(item.GoldCoinDefinitionID), invPtr.EmptySlotCount())
	}

	// Add 75 coins (total 100), buy 2nd worn_shortsword (merges into slot 1 -> qty 2), and buy 1 rusty_dagger (slot 2) -> all 3 slots full.
	if _, _, err := invPtr.AddStack(goldDef, 75); err != nil {
		t.Fatalf("top up gold coins failed: %v", err)
	}
	if _, _, err := merch.Buy(outfitter, p, merchantID, "/weapons/worn_shortsword", 1); err != nil {
		t.Fatalf("Buy 2nd shortsword failed: %v", err)
	}
	if invPtr.Slots[1].Quantity != 2 {
		t.Fatalf("expected 2nd shortsword to stack in slot 1 (qty 2), got %+v", invPtr.Slots[1])
	}
	if _, _, err := merch.Buy(outfitter, p, merchantID, "/weapons/rusty_dagger", 1); err != nil {
		t.Fatalf("Buy dagger to fill slot 2 failed: %v", err)
	}
	// Now 3 slots are full ([65g, sword x2, dagger x1]) -> buying leather_cap (15g) fails with ErrInventoryFull before stock or coins change.
	if _, _, err := merch.Buy(outfitter, p, merchantID, "/armor/leather_cap", 1); !errors.Is(err, stage.ErrInventoryFull) {
		t.Fatalf("expected ErrInventoryFull, got %v", err)
	}
	if invPtr.TotalQuantity64(item.GoldCoinDefinitionID) != 65 {
		t.Fatalf("expected gold unchanged at 65 on ErrInventoryFull, got %d", invPtr.TotalQuantity64(item.GoldCoinDefinitionID))
	}

	// Sell 1 of 2 shortswords at slot 1 (value 25 -> sell unit price 12): undo rolls back, commit credits +12 coins & leaves qty 1.
	if _, undoSell, err := merch.Sell(outfitter, p, merchantID, 1, 1); err != nil {
		t.Fatalf("Sell for undo test failed: %v", err)
	} else {
		undoSell()
	}
	if invPtr.TotalQuantity64(item.GoldCoinDefinitionID) != 65 || invPtr.Slots[1].Quantity != 2 {
		t.Fatal("expected sell undo to keep coins and stack untouched")
	}

	earned, _, err := merch.Sell(outfitter, p, merchantID, 1, 1)
	if err != nil || earned != 12 || invPtr.TotalQuantity64(item.GoldCoinDefinitionID) != 77 || invPtr.Slots[1].Quantity != 1 {
		t.Fatalf("Sell = (%d, %v), gold=%d slot1=%+v", earned, err, invPtr.TotalQuantity64(item.GoldCoinDefinitionID), invPtr.Slots[1])
	}

	// Buy 3rd shortsword (stock 1 -> 0), then 4th fails ErrInsufficientStock.
	if _, _, err := merch.Buy(outfitter, p, merchantID, "/weapons/worn_shortsword", 1); err != nil {
		t.Fatalf("Buy 3rd shortsword failed: %v", err)
	}
	if _, _, err := merch.Buy(outfitter, p, merchantID, "/weapons/worn_shortsword", 1); !errors.Is(err, ErrInsufficientStock) {
		t.Fatalf("expected ErrInsufficientStock, got %v", err)
	}
}

func TestMerchantCurrencyItemSlotEdgeCases(t *testing.T) {
	itemCat, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	shopCat, err := item.LoadMerchantCatalog("../../../../data", itemCat)
	if err != nil {
		t.Fatalf("item.LoadMerchantCatalog failed: %v", err)
	}
	stageCat, err := stage.LoadCatalog("../../../../data", itemCat)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}

	outfitter, _ := stageCat.ResolveStage("outfitter")
	merchantID := uuid.MustParse("55555555-0000-4000-8000-000000000002")
	merch := NewMerchant(shopCat)
	goldDef, _ := itemCat.Get(item.GoldCoinDefinitionID)
	tailDef, _ := itemCat.Get("/materials/rat_tail")

	ch, _ := character.NewCharacter(
		character.AccountID(uuid.New()),
		"EdgeCase",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	inv := stage.NewInventory(1)
	if _, _, err := inv.AddStack(goldDef, 15); err != nil {
		t.Fatalf("seed 15 coins failed: %v", err)
	}
	p := &stage.Player{Character: ch, Inventory: inv}
	outfitter.AddPlayer(p, stage.DefaultSpawnPoint)
	ecs.Set(outfitter.ECS, p.EntityID, spatial.NewTransform(spatial.Vec3{X: 10, Z: 6.5}))
	invPtr, _ := ecs.Get[stage.InventoryComponent](outfitter.ECS, p.EntityID)

	// Full 1-slot bag with exact 15 coins -> buying Leather Cap (price 15) spends the coin slot and frees it for the cap.
	if _, _, err := merch.Buy(outfitter, p, merchantID, "/armor/leather_cap", 1); err != nil {
		t.Fatalf("expected exact-gold buy on full bag to succeed, got %v", err)
	}
	if invPtr.Slots[0].DefinitionID != "/armor/leather_cap" || invPtr.TotalQuantity64(item.GoldCoinDefinitionID) != 0 {
		t.Fatalf("unexpected inventory after exact-gold buy: %+v", invPtr.Slots)
	}

	// Replace with 3 rat tails in 1-slot bag (no coins).
	invPtr.Slots[0] = stage.ItemEntry{DefinitionID: tailDef.ID, Quantity: 3}

	// Selling 1 of 3 tails leaves tails in slot 0 and has nowhere to put coins -> ErrInventoryFull without mutating tails.
	if _, _, err := merch.Sell(outfitter, p, merchantID, 0, 1); !errors.Is(err, stage.ErrInventoryFull) {
		t.Fatalf("expected ErrInventoryFull on partial-stack sell with full bag and no coins, got %v", err)
	}
	if invPtr.Slots[0].Quantity != 3 || invPtr.Slots[0].DefinitionID != tailDef.ID {
		t.Fatalf("partial sell error must preserve original stack, got %+v", invPtr.Slots[0])
	}

	// Selling all 3 tails frees slot 0 for the earned 9 Gold Coins.
	earned, _, err := merch.Sell(outfitter, p, merchantID, 0, 3)
	if err != nil || earned != 9 {
		t.Fatalf("expected full-stack sell on 1-slot bag to earn 9g, got (%d, %v)", earned, err)
	}
	if invPtr.Slots[0].DefinitionID != item.GoldCoinDefinitionID || invPtr.Slots[0].Quantity != 9 {
		t.Fatalf("expected 9 gold coins in freed slot 0, got %+v", invPtr.Slots[0])
	}
}
