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

	ch, _ := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Buyer",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	ch.Gold = 50
	p := &stage.Player{Character: ch, Inventory: stage.NewInventory(2)}
	outfitter.AddPlayer(p, stage.DefaultSpawnPoint)
	// Move player in range of merchant at (10, 0, 5).
	stage.Set(outfitter.ECS, p.EntityID, stage.NewTransform(stage.Vec3{X: 10, Z: 6.5}))

	name, offers, err := merch.Open(outfitter, p.EntityID, merchantID)
	if err != nil || name != "Shop Keeper" || len(offers) != 6 {
		t.Fatalf("Merchant.Open = (%q, len=%d, %v)", name, len(offers), err)
	}

	// Buy worn_shortsword (price 25, stock 3) -> succeeds, gold 50 -> 25, stock 3 -> 2.
	bought, err := merch.Buy(outfitter, p, merchantID, "/weapons/worn_shortsword", 1, nil)
	if err != nil || bought.InstanceID.IsNil() || p.Gold != 25 {
		t.Fatalf("Buy(shortsword) = (%+v, %v) gold=%d", bought, err, p.Gold)
	}

	// Buying a second unique weapon with qty=2 rejected as invalid quantity.
	if _, err := merch.Buy(outfitter, p, merchantID, "/weapons/rusty_dagger", 2, nil); !errors.Is(err, stage.ErrInvalidQuantity) {
		t.Fatalf("expected ErrInvalidQuantity buying 2 non-stackable daggers, got %v", err)
	}

	// Woodcutter's axe costs 45 > remaining gold 25 -> ErrInsufficientGold, state untouched.
	if _, err := merch.Buy(outfitter, p, merchantID, "/weapons/woodcutters_axe", 1, nil); !errors.Is(err, ErrInsufficientGold) {
		t.Fatalf("expected ErrInsufficientGold, got %v", err)
	}

	// Persistence failure rolls back gold, stock, AND inventory atomically.
	errBoom := errors.New("db write error")
	if _, err := merch.Buy(outfitter, p, merchantID, "/weapons/rusty_dagger", 1, func() error { return errBoom }); !errors.Is(err, errBoom) {
		t.Fatalf("expected persist error propagated, got %v", err)
	}
	if p.Gold != 25 || p.Inventory.EmptySlotCount() != 1 {
		t.Fatalf("expected atomic rollback on failed buy, got gold=%d emptySlots=%d", p.Gold, p.Inventory.EmptySlotCount())
	}

	// Buy remaining 2 worn_shortswords? Need gold 50 & empty slots: test finite stock depletion!
	p.Gold = 100
	if _, err := merch.Buy(outfitter, p, merchantID, "/weapons/worn_shortsword", 1, nil); err != nil {
		t.Fatalf("Buy 2nd shortsword failed: %v", err)
	}
	// Now 2 slots are full -> buying fails with ErrInventoryFull before stock or gold changes.
	if _, err := merch.Buy(outfitter, p, merchantID, "/armor/leather_cap", 1, nil); !errors.Is(err, stage.ErrInventoryFull) {
		t.Fatalf("expected ErrInventoryFull, got %v", err)
	}
	if p.Gold != 75 {
		t.Fatalf("expected gold unchanged at 75 on ErrInventoryFull, got %d", p.Gold)
	}

	// Sell one shortsword (value 25 -> sell unit price 12): persistence failure rolls back, success credits +12 gold & clears slot.
	if _, err := merch.Sell(outfitter, p, merchantID, 0, 1, func() error { return errBoom }); !errors.Is(err, errBoom) {
		t.Fatalf("expected persist error on sell, got %v", err)
	}
	if p.Gold != 75 || p.Inventory.Slots[0].IsEmpty() {
		t.Fatal("expected sell rollback to keep gold and item untouched")
	}

	earned, err := merch.Sell(outfitter, p, merchantID, 0, 1, nil)
	if err != nil || earned != 12 || p.Gold != 87 || !p.Inventory.Slots[0].IsEmpty() {
		t.Fatalf("Sell = (%d, %v), gold=%d slot0=%+v", earned, err, p.Gold, p.Inventory.Slots[0])
	}

	// Buy 3rd shortsword (stock 1 -> 0), then 4th fails ErrInsufficientStock.
	if _, err := merch.Buy(outfitter, p, merchantID, "/weapons/worn_shortsword", 1, nil); err != nil {
		t.Fatalf("Buy 3rd shortsword failed: %v", err)
	}
	if _, err := merch.Buy(outfitter, p, merchantID, "/weapons/worn_shortsword", 1, nil); !errors.Is(err, ErrInsufficientStock) {
		t.Fatalf("expected ErrInsufficientStock, got %v", err)
	}
}
