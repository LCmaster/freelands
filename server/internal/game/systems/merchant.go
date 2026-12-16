package systems

import (
	"errors"
	"fmt"
	"math"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
)

var (
	ErrNotMerchant        = errors.New("target is not a merchant")
	ErrOfferNotFound      = errors.New("merchant does not sell this item")
	ErrInsufficientStock  = errors.New("merchant is out of stock")
	ErrInsufficientGold   = errors.New("insufficient gold")
	ErrCannotSellCurrency = errors.New("cannot sell currency")
)

type MerchantOfferState struct {
	Definition item.ItemDefinition
	Price      int64
	Stock      int32 // -1 means unlimited
}

type Merchant struct {
	offersByArch map[string][]item.MerchantOfferDef
}

func NewMerchant(cat *item.MerchantCatalog) *Merchant {
	offersByArch := make(map[string][]item.MerchantOfferDef)
	if cat != nil {
		for archID, def := range cat.Definitions {
			cp := make([]item.MerchantOfferDef, len(def.Offers))
			copy(cp, def.Offers)
			offersByArch[archID] = cp
		}
	}
	return &Merchant{offersByArch: offersByArch}
}

func (m *Merchant) Name() string { return "merchant" }

func (m *Merchant) IsMerchant(s *stage.Stage, entityID stage.EntityID) bool {
	if m == nil || s == nil || s.ECS == nil {
		return false
	}
	ident, ok := stage.Get[stage.IdentityComponent](s.ECS, entityID)
	if !ok || ident.ArchetypeID == "" {
		return false
	}
	_, exists := m.offersByArch[ident.ArchetypeID]
	return exists
}

func SellUnitPrice(def item.ItemDefinition) int64 {
	if def.Value <= 1 {
		return 1
	}
	return max(1, def.Value/2)
}

func (m *Merchant) resolveMerchant(s *stage.Stage, actorID, merchantEntityID stage.EntityID) (string, string, []item.MerchantOfferDef, error) {
	if m == nil || s == nil || s.ECS == nil || s.ItemCatalog == nil {
		return "", "", nil, fmt.Errorf("%w: stage item catalog unavailable", stage.ErrNotInteractable)
	}
	if err := s.ResolveInteractable(actorID, merchantEntityID, stage.ActionMerchantOpen); err != nil {
		return "", "", nil, err
	}
	ident, ok := stage.Get[stage.IdentityComponent](s.ECS, merchantEntityID)
	if !ok || ident.ArchetypeID == "" {
		return "", "", nil, ErrNotMerchant
	}
	offers, ok := m.offersByArch[ident.ArchetypeID]
	if !ok {
		return "", "", nil, ErrNotMerchant
	}
	name := ident.Name
	if name == "" {
		name = "Merchant"
	}
	var greeting string
	if dlg, hasDlg := stage.Get[stage.DialogueComponent](s.ECS, merchantEntityID); hasDlg {
		greeting = dlg.Greeting
	}
	return name, greeting, offers, nil
}

func (m *Merchant) Open(s *stage.Stage, actorID, merchantEntityID stage.EntityID) (string, string, []MerchantOfferState, error) {
	name, greeting, offers, err := m.resolveMerchant(s, actorID, merchantEntityID)
	if err != nil {
		return "", "", nil, err
	}
	out := make([]MerchantOfferState, 0, len(offers))
	for _, offer := range offers {
		def, ok := s.ItemCatalog.Get(offer.ItemID)
		if !ok {
			continue
		}
		out = append(out, MerchantOfferState{
			Definition: def,
			Price:      offer.Price,
			Stock:      offer.Stock,
		})
	}
	return name, greeting, out, nil
}

func (m *Merchant) Buy(
	s *stage.Stage,
	p *stage.Player,
	merchantEntityID stage.EntityID,
	defID item.ItemDefinitionID,
	qty int32,
	persistFn func() error,
) (stage.ItemEntry, error) {
	if p == nil {
		return stage.ItemEntry{}, stage.ErrEntityNotFound
	}
	_, _, offers, err := m.resolveMerchant(s, p.EntityID, merchantEntityID)
	if err != nil {
		return stage.ItemEntry{}, err
	}
	if qty <= 0 {
		return stage.ItemEntry{}, stage.ErrInvalidQuantity
	}

	offerIdx := -1
	for i := range offers {
		if offers[i].ItemID == defID {
			offerIdx = i
			break
		}
	}
	if offerIdx < 0 {
		return stage.ItemEntry{}, ErrOfferNotFound
	}
	offer := &offers[offerIdx]

	def, ok := s.ItemCatalog.Get(defID)
	if !ok {
		return stage.ItemEntry{}, ErrOfferNotFound
	}
	if !def.IsStackable() && qty != 1 {
		return stage.ItemEntry{}, stage.ErrInvalidQuantity
	}
	if offer.Stock >= 0 && offer.Stock < qty {
		return stage.ItemEntry{}, ErrInsufficientStock
	}

	inv, ok := stage.Get[stage.InventoryComponent](s.ECS, p.EntityID)
	if !ok {
		return stage.ItemEntry{}, fmt.Errorf("%w: actor has no inventory", stage.ErrNotInteractable)
	}

	totalCost := offer.Price * int64(qty)
	var goldDef item.ItemDefinition
	if totalCost > 0 {
		goldDef, ok = s.ItemCatalog.Get(item.GoldCoinDefinitionID)
		if !ok {
			return stage.ItemEntry{}, stage.ErrInvalidItem
		}
		if totalCost > math.MaxInt32 || inv.TotalQuantity64(goldDef.ID) < totalCost {
			return stage.ItemEntry{}, ErrInsufficientGold
		}
	}

	// Snapshot state for atomic rollback across inventory, coin stack, and stock.
	prevInv := inv.Clone()
	prevStock := offer.Stock

	// Deduct coins first so spending the entire coin stack frees its slot for the purchased item.
	if totalCost > 0 {
		if err := inv.RemoveStack(goldDef.ID, int32(totalCost)); err != nil {
			*inv = prevInv
			return stage.ItemEntry{}, ErrInsufficientGold
		}
	}

	var acquired stage.ItemEntry
	if def.IsStackable() {
		if !inv.CanAddStack(def, qty) {
			*inv = prevInv
			return stage.ItemEntry{}, stage.ErrInventoryFull
		}
		_, rem, addErr := inv.AddStack(def, qty)
		if addErr != nil || rem != 0 {
			*inv = prevInv
			return stage.ItemEntry{}, stage.ErrInventoryFull
		}
		acquired = stage.ItemEntry{DefinitionID: def.ID, Quantity: qty}
	} else {
		if inv.EmptySlotCount() < 1 {
			*inv = prevInv
			return stage.ItemEntry{}, stage.ErrInventoryFull
		}
		inst, instErr := item.NewItemInstance(def)
		if instErr != nil {
			*inv = prevInv
			return stage.ItemEntry{}, instErr
		}
		if _, addErr := inv.AddInstance(inst, def); addErr != nil {
			*inv = prevInv
			return stage.ItemEntry{}, addErr
		}
		acquired = stage.ItemEntry{DefinitionID: def.ID, InstanceID: inst.ID, Quantity: 1}
	}

	if offer.Stock >= 0 {
		offer.Stock -= qty
	}
	p.Inventory = inv.Clone()

	if persistFn != nil {
		if persistErr := persistFn(); persistErr != nil {
			*inv = prevInv
			p.Inventory = prevInv.Clone()
			offer.Stock = prevStock
			return stage.ItemEntry{}, persistErr
		}
	}

	return acquired, nil
}

func (m *Merchant) Sell(
	s *stage.Stage,
	p *stage.Player,
	merchantEntityID stage.EntityID,
	invSlot int,
	qty int32,
	persistFn func() error,
) (int64, error) {
	if p == nil {
		return 0, stage.ErrEntityNotFound
	}
	if _, _, _, err := m.resolveMerchant(s, p.EntityID, merchantEntityID); err != nil {
		return 0, err
	}
	if qty <= 0 {
		return 0, stage.ErrInvalidQuantity
	}

	inv, ok := stage.Get[stage.InventoryComponent](s.ECS, p.EntityID)
	if !ok {
		return 0, fmt.Errorf("%w: actor has no inventory", stage.ErrNotInteractable)
	}
	if invSlot < 0 || invSlot >= len(inv.Slots) {
		return 0, stage.ErrInvalidSlot
	}
	entry := inv.Slots[invSlot]
	if entry.IsEmpty() {
		return 0, stage.ErrItemNotFound
	}
	if qty > entry.Quantity {
		return 0, stage.ErrInsufficientQuantity
	}
	if !entry.InstanceID.IsNil() && qty != 1 {
		return 0, stage.ErrInvalidQuantity
	}

	def, ok := s.ItemCatalog.Get(entry.DefinitionID)
	if !ok {
		return 0, stage.ErrInvalidItem
	}
	if def.IsCurrency() {
		return 0, ErrCannotSellCurrency
	}
	goldDef, ok := s.ItemCatalog.Get(item.GoldCoinDefinitionID)
	if !ok {
		return 0, stage.ErrInvalidItem
	}

	earned := SellUnitPrice(def) * int64(qty)
	if earned <= 0 || earned > math.MaxInt32 {
		return 0, stage.ErrInvalidQuantity
	}

	prevInv := inv.Clone()

	// Remove sold items first so selling a whole slot/instance frees room for earned coins.
	if _, err := inv.RemoveFromSlot(invSlot, qty); err != nil {
		return 0, err
	}
	if _, rem, addErr := inv.AddStack(goldDef, int32(earned)); addErr != nil || rem != 0 {
		*inv = prevInv
		return 0, stage.ErrInventoryFull
	}
	p.Inventory = inv.Clone()

	if persistFn != nil {
		if persistErr := persistFn(); persistErr != nil {
			*inv = prevInv
			p.Inventory = prevInv.Clone()
			return 0, persistErr
		}
	}

	return earned, nil
}
