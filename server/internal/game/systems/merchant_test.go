package systems

import (
	"errors"
	"testing"

	"github.com/LCmaster/freelands/server/internal/character"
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
	stage.Set(outfitter.ECS, p.EntityID, stage.NewTransform(stage.Vec3{X: 10, Z: 6.5}))

	invPtr, _ := stage.Get[stage.InventoryComponent](outfitter.ECS, p.EntityID)

	name, greeting, offers, err := merch.Open(outfitter, p.EntityID, merchantID)
	if err != nil || name != "Shop Keeper" || greeting == "" || len(offers) != 6 {
		t.Fatalf("Merchant.Open = (%q, %q, len=%d, %v)", name, greeting, len(offers), err)
	}

	// Buy worn_shortsword (price 25, stock 3) -> succeeds, gold 50 -> 25 in slot 0, sword in slot 1, stock 3 -> 2.
	bought, err := merch.Buy(outfitter, p, merchantID, "/weapons/worn_shortsword", 1, nil)
	if err != nil || bought.InstanceID.IsNil() || invPtr.TotalQuantity64(item.GoldCoinDefinitionID) != 25 {
		t.Fatalf("Buy(shortsword) = (%+v, %v) gold=%d", bought, err, invPtr.TotalQuantity64(item.GoldCoinDefinitionID))
	}

	// Cannot sell currency item itself.
	if _, err := merch.Sell(outfitter, p, merchantID, 0, 1, nil); !errors.Is(err, ErrCannotSellCurrency) {
		t.Fatalf("expected ErrCannotSellCurrency selling coins, got %v", err)
	}

	// Buying a second unique weapon with qty=2 rejected as invalid quantity.
	if _, err := merch.Buy(outfitter, p, merchantID, "/weapons/rusty_dagger", 2, nil); !errors.Is(err, stage.ErrInvalidQuantity) {
		t.Fatalf("expected ErrInvalidQuantity buying 2 non-stackable daggers, got %v", err)
	}

	// Woodcutter's axe costs 45 > remaining gold 25 -> ErrInsufficientGold, state untouched.
	if _, err := merch.Buy(outfitter, p, merchantID, "/weapons/woodcutters_axe", 1, nil); !errors.Is(err, ErrInsufficientGold) {
		t.Fatalf("expected ErrInsufficientGold, got %v", err)
	}

	// Persistence failure rolls back coins, stock, AND inventory atomically.
	errBoom := errors.New("db write error")
	if _, err := merch.Buy(outfitter, p, merchantID, "/weapons/rusty_dagger", 1, func() error { return errBoom }); !errors.Is(err, errBoom) {
		t.Fatalf("expected persist error propagated, got %v", err)
	}
	if invPtr.TotalQuantity64(item.GoldCoinDefinitionID) != 25 || invPtr.EmptySlotCount() != 1 {
		t.Fatalf("expected atomic rollback on failed buy, got gold=%d emptySlots=%d", invPtr.TotalQuantity64(item.GoldCoinDefinitionID), invPtr.EmptySlotCount())
	}

	// Add 75 coins (total 100) and buy 2nd worn_shortsword -> all 3 slots now occupied ([75g, sword1, sword2]).
	if _, _, err := invPtr.AddStack(goldDef, 75); err != nil {
		t.Fatalf("top up gold coins failed: %v", err)
	}
	if _, err := merch.Buy(outfitter, p, merchantID, "/weapons/worn_shortsword", 1, nil); err != nil {
		t.Fatalf("Buy 2nd shortsword failed: %v", err)
	}
	// Now 3 slots are full and buying costs 15 < 75 (so coin slot stays occupied) -> fails with ErrInventoryFull before stock or coins change.
	if _, err := merch.Buy(outfitter, p, merchantID, "/armor/leather_cap", 1, nil); !errors.Is(err, stage.ErrInventoryFull) {
		t.Fatalf("expected ErrInventoryFull, got %v", err)
	}
	if invPtr.TotalQuantity64(item.GoldCoinDefinitionID) != 75 {
		t.Fatalf("expected gold unchanged at 75 on ErrInventoryFull, got %d", invPtr.TotalQuantity64(item.GoldCoinDefinitionID))
	}

	// Sell one shortsword at slot 1 (value 25 -> sell unit price 12): persistence failure rolls back, success credits +12 coins & clears slot 1.
	if _, err := merch.Sell(outfitter, p, merchantID, 1, 1, func() error { return errBoom }); !errors.Is(err, errBoom) {
		t.Fatalf("expected persist error on sell, got %v", err)
	}
	if invPtr.TotalQuantity64(item.GoldCoinDefinitionID) != 75 || invPtr.Slots[1].IsEmpty() {
		t.Fatal("expected sell rollback to keep coins and item untouched")
	}

	earned, err := merch.Sell(outfitter, p, merchantID, 1, 1, nil)
	if err != nil || earned != 12 || invPtr.TotalQuantity64(item.GoldCoinDefinitionID) != 87 || !invPtr.Slots[1].IsEmpty() {
		t.Fatalf("Sell = (%d, %v), gold=%d slot1=%+v", earned, err, invPtr.TotalQuantity64(item.GoldCoinDefinitionID), invPtr.Slots[1])
	}

	// Buy 3rd shortsword (stock 1 -> 0), then 4th fails ErrInsufficientStock.
	if _, err := merch.Buy(outfitter, p, merchantID, "/weapons/worn_shortsword", 1, nil); err != nil {
		t.Fatalf("Buy 3rd shortsword failed: %v", err)
	}
	if _, err := merch.Buy(outfitter, p, merchantID, "/weapons/worn_shortsword", 1, nil); !errors.Is(err, ErrInsufficientStock) {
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
	stage.Set(outfitter.ECS, p.EntityID, stage.NewTransform(stage.Vec3{X: 10, Z: 6.5}))
	invPtr, _ := stage.Get[stage.InventoryComponent](outfitter.ECS, p.EntityID)

	// Full 1-slot bag with exact 15 coins -> buying Leather Cap (price 15) spends the coin slot and frees it for the cap.
	if _, err := merch.Buy(outfitter, p, merchantID, "/armor/leather_cap", 1, nil); err != nil {
		t.Fatalf("expected exact-gold buy on full bag to succeed, got %v", err)
	}
	if invPtr.Slots[0].DefinitionID != "/armor/leather_cap" || invPtr.TotalQuantity64(item.GoldCoinDefinitionID) != 0 {
		t.Fatalf("unexpected inventory after exact-gold buy: %+v", invPtr.Slots)
	}

	// Replace with 3 rat tails in 1-slot bag (no coins).
	invPtr.Slots[0] = stage.ItemEntry{DefinitionID: tailDef.ID, Quantity: 3}

	// Selling 1 of 3 tails leaves tails in slot 0 and has nowhere to put coins -> ErrInventoryFull without mutating tails.
	if _, err := merch.Sell(outfitter, p, merchantID, 0, 1, nil); !errors.Is(err, stage.ErrInventoryFull) {
		t.Fatalf("expected ErrInventoryFull on partial-stack sell with full bag and no coins, got %v", err)
	}
	if invPtr.Slots[0].Quantity != 3 || invPtr.Slots[0].DefinitionID != tailDef.ID {
		t.Fatalf("partial sell error must preserve original stack, got %+v", invPtr.Slots[0])
	}

	// Selling all 3 tails frees slot 0 for the earned 9 Gold Coins.
	earned, err := merch.Sell(outfitter, p, merchantID, 0, 3, nil)
	if err != nil || earned != 9 {
		t.Fatalf("expected full-stack sell on 1-slot bag to earn 9g, got (%d, %v)", earned, err)
	}
	if invPtr.Slots[0].DefinitionID != item.GoldCoinDefinitionID || invPtr.Slots[0].Quantity != 9 {
		t.Fatalf("expected 9 gold coins in freed slot 0, got %+v", invPtr.Slots[0])
	}
}
