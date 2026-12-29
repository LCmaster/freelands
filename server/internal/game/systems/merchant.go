package systems

import (
	"errors"
	"fmt"
	"math"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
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
	offersByArch    map[string][]item.MerchantOfferDef
	greetingsByArch map[string]string
}

func NewMerchant(cat *item.MerchantCatalog) *Merchant {
	offersByArch := make(map[string][]item.MerchantOfferDef)
	greetingsByArch := make(map[string]string)
	if cat != nil {
		for archID, def := range cat.Definitions {
			cp := make([]item.MerchantOfferDef, len(def.Offers))
			copy(cp, def.Offers)
			offersByArch[archID] = cp
			if def.Greeting != "" {
				greetingsByArch[archID] = def.Greeting
			}
		}
	}
	return &Merchant{
		offersByArch:    offersByArch,
		greetingsByArch: greetingsByArch,
	}
}

func (m *Merchant) Name() string { return "merchant" }

func (m *Merchant) IsMerchant(s *stage.Stage, entityID ecs.EntityID) bool {
	if m == nil || s == nil || s.ECS == nil {
		return false
	}
	ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, entityID)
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

func (m *Merchant) resolveMerchant(s *stage.Stage, actorID, merchantEntityID ecs.EntityID) (string, string, []item.MerchantOfferDef, error) {
	if m == nil || s == nil || s.ECS == nil || s.ItemCatalog == nil {
		return "", "", nil, fmt.Errorf("%w: stage item catalog unavailable", stage.ErrNotInteractable)
	}
	if err := s.ResolveInteractable(actorID, merchantEntityID, stage.ActionMerchantOpen); err != nil {
		if !errors.Is(err, stage.ErrNotInteractable) {
			return "", "", nil, err
		}
		if talkErr := s.ResolveInteractable(actorID, merchantEntityID, stage.ActionNPCTalk); talkErr != nil {
			return "", "", nil, talkErr
		}
	}
	if ecs.Has[stage.DeathComponent](s.ECS, merchantEntityID) {
		return "", "", nil, fmt.Errorf("%w: target is dead", stage.ErrNotInteractable)
	}
	ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, merchantEntityID)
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
	greeting := m.greetingsByArch[ident.ArchetypeID]
	return name, greeting, offers, nil
}

func (m *Merchant) Open(s *stage.Stage, actorID, merchantEntityID ecs.EntityID) (string, string, []MerchantOfferState, error) {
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
	merchantEntityID ecs.EntityID,
	defID item.ItemDefinitionID,
	qty int32,
) (stage.ItemEntry, func(), error) {
	if p == nil {
		return stage.ItemEntry{}, nil, stage.ErrEntityNotFound
	}
	_, _, offers, err := m.resolveMerchant(s, p.EntityID, merchantEntityID)
	if err != nil {
		return stage.ItemEntry{}, nil, err
	}
	if qty <= 0 {
		return stage.ItemEntry{}, nil, stage.ErrInvalidQuantity
	}

	offerIdx := -1
	for i := range offers {
		if offers[i].ItemID == defID {
			offerIdx = i
			break
		}
	}
	if offerIdx < 0 {
		return stage.ItemEntry{}, nil, ErrOfferNotFound
	}
	offer := &offers[offerIdx]

	def, ok := s.ItemCatalog.Get(defID)
	if !ok {
		return stage.ItemEntry{}, nil, ErrOfferNotFound
	}
	if !def.IsStackable() && qty != 1 {
		return stage.ItemEntry{}, nil, stage.ErrInvalidQuantity
	}
	if offer.Stock >= 0 && offer.Stock < qty {
		return stage.ItemEntry{}, nil, ErrInsufficientStock
	}

	inv, ok := ecs.Get[stage.InventoryComponent](s.ECS, p.EntityID)
	if !ok {
		return stage.ItemEntry{}, nil, fmt.Errorf("%w: actor has no inventory", stage.ErrNotInteractable)
	}

	totalCost := offer.Price * int64(qty)
	var goldDef item.ItemDefinition
	if totalCost > 0 {
		goldDef, ok = s.ItemCatalog.Get(item.GoldCoinDefinitionID)
		if !ok {
			return stage.ItemEntry{}, nil, stage.ErrInvalidItem
		}
		if totalCost > math.MaxInt32 || inv.TotalQuantity64(goldDef.ID) < totalCost {
			return stage.ItemEntry{}, nil, ErrInsufficientGold
		}
	}

	// Snapshot state for atomic rollback across inventory, coin stack, and stock.
	prevInv := inv.Clone()
	prevStock := offer.Stock

	// Deduct coins first so spending the entire coin stack frees its slot for the purchased item.
	if totalCost > 0 {
		if err := inv.RemoveStack(goldDef.ID, int32(totalCost)); err != nil {
			*inv = prevInv
			return stage.ItemEntry{}, nil, ErrInsufficientGold
		}
	}

	var acquired stage.ItemEntry
	if def.IsStackable() {
		if !inv.CanAddStack(def, qty) {
			*inv = prevInv
			return stage.ItemEntry{}, nil, stage.ErrInventoryFull
		}
		_, rem, addErr := inv.AddStack(def, qty)
		if addErr != nil || rem != 0 {
			*inv = prevInv
			return stage.ItemEntry{}, nil, stage.ErrInventoryFull
		}
		acquired = stage.ItemEntry{DefinitionID: def.ID, Quantity: qty}
	} else {
		if inv.EmptySlotCount() < 1 {
			*inv = prevInv
			return stage.ItemEntry{}, nil, stage.ErrInventoryFull
		}
		inst, instErr := item.NewItemInstance(def)
		if instErr != nil {
			*inv = prevInv
			return stage.ItemEntry{}, nil, instErr
		}
		if _, addErr := inv.AddInstance(inst, def); addErr != nil {
			*inv = prevInv
			return stage.ItemEntry{}, nil, addErr
		}
		acquired = stage.ItemEntry{DefinitionID: def.ID, InstanceID: inst.ID, Quantity: 1}
	}

	if offer.Stock >= 0 {
		offer.Stock -= qty
	}
	p.Inventory = inv.Clone()

	undo := func() {
		*inv = prevInv
		p.Inventory = prevInv.Clone()
		offer.Stock = prevStock
	}
	return acquired, undo, nil
}

func (m *Merchant) Sell(
	s *stage.Stage,
	p *stage.Player,
	merchantEntityID ecs.EntityID,
	invSlot int,
	qty int32,
) (int64, func(), error) {
	if p == nil {
		return 0, nil, stage.ErrEntityNotFound
	}
	if _, _, _, err := m.resolveMerchant(s, p.EntityID, merchantEntityID); err != nil {
		return 0, nil, err
	}
	if qty <= 0 {
		return 0, nil, stage.ErrInvalidQuantity
	}

	inv, ok := ecs.Get[stage.InventoryComponent](s.ECS, p.EntityID)
	if !ok {
		return 0, nil, fmt.Errorf("%w: actor has no inventory", stage.ErrNotInteractable)
	}
	if invSlot < 0 || invSlot >= len(inv.Slots) {
		return 0, nil, stage.ErrInvalidSlot
	}
	entry := inv.Slots[invSlot]
	if entry.IsEmpty() {
		return 0, nil, stage.ErrItemNotFound
	}
	if qty > entry.Quantity {
		return 0, nil, stage.ErrInsufficientQuantity
	}
	if !entry.InstanceID.IsNil() && qty != 1 {
		return 0, nil, stage.ErrInvalidQuantity
	}

	def, ok := s.ItemCatalog.Get(entry.DefinitionID)
	if !ok {
		return 0, nil, stage.ErrInvalidItem
	}
	if def.IsCurrency() {
		return 0, nil, ErrCannotSellCurrency
	}
	goldDef, ok := s.ItemCatalog.Get(item.GoldCoinDefinitionID)
	if !ok {
		return 0, nil, stage.ErrInvalidItem
	}

	earned := SellUnitPrice(def) * int64(qty)
	if earned <= 0 || earned > math.MaxInt32 {
		return 0, nil, stage.ErrInvalidQuantity
	}

	prevInv := inv.Clone()

	// Remove sold items first so selling a whole slot/instance frees room for earned coins.
	if _, err := inv.RemoveFromSlot(invSlot, qty); err != nil {
		return 0, nil, err
	}
	if _, rem, addErr := inv.AddStack(goldDef, int32(earned)); addErr != nil || rem != 0 {
		*inv = prevInv
		return 0, nil, stage.ErrInventoryFull
	}
	p.Inventory = inv.Clone()

	undo := func() {
		*inv = prevInv
		p.Inventory = prevInv.Clone()
	}
	return earned, undo, nil
}
