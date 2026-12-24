package stage

import (
	"errors"
	"fmt"
	"maps"

	"github.com/LCmaster/freelands/server/internal/item"
)

var (
	ErrNotEquippable        = errors.New("item is not equippable")
	ErrInvalidEquipmentSlot = errors.New("invalid equipment slot")
	ErrEquipmentSlotEmpty   = errors.New("equipment slot is empty")
)

type EquipmentComponent struct {
	Slots map[item.EquipmentSlot]ItemEntry
}

func (EquipmentComponent) ComponentName() string { return "equipment" }

func NewEquipment() EquipmentComponent {
	return EquipmentComponent{
		Slots: make(map[item.EquipmentSlot]ItemEntry),
	}
}

func (eq *EquipmentComponent) Clone() EquipmentComponent {
	if eq == nil || eq.Slots == nil {
		return NewEquipment()
	}
	return EquipmentComponent{
		Slots: maps.Clone(eq.Slots),
	}
}

func (eq *EquipmentComponent) Get(slot item.EquipmentSlot) (ItemEntry, bool) {
	if eq == nil || eq.Slots == nil {
		return ItemEntry{}, false
	}
	entry, ok := eq.Slots[slot]
	if !ok || entry.IsEmpty() {
		return ItemEntry{}, false
	}
	return entry, true
}

func (eq *EquipmentComponent) HasInstance(id item.ItemID) bool {
	if eq == nil || id.IsNil() {
		return false
	}
	for _, entry := range eq.Slots {
		if !entry.IsEmpty() && entry.InstanceID == id {
			return true
		}
	}
	return false
}

// SetEntry places a validated persisted equipment entry into its matching slot without overwriting.
// Equipped slots always hold quantity 1; unique items carry an InstanceID while stackable equipment
// keeps a nil InstanceID.
func (eq *EquipmentComponent) SetEntry(slot item.EquipmentSlot, entry ItemEntry, cat *item.Catalog) error {
	if eq == nil {
		return ErrInvalidEquipmentSlot
	}
	if !slot.IsEquipSlot() {
		return ErrInvalidEquipmentSlot
	}
	if eq.Slots == nil {
		eq.Slots = make(map[item.EquipmentSlot]ItemEntry)
	}
	if existing, occupied := eq.Slots[slot]; occupied && !existing.IsEmpty() {
		return ErrSlotOccupied
	}
	if err := entry.Validate(cat); err != nil {
		return err
	}
	def, ok := cat.Get(entry.DefinitionID)
	if !ok || !def.IsEquippable() || def.Slot != slot {
		return fmt.Errorf("%w: %q cannot occupy slot %q", ErrNotEquippable, entry.DefinitionID, slot)
	}
	if entry.Quantity != 1 {
		return fmt.Errorf("%w: equipped item must have quantity 1, got %d", ErrInvalidQuantity, entry.Quantity)
	}
	if !entry.InstanceID.IsNil() && eq.HasInstance(entry.InstanceID) {
		return ErrDuplicateInstance
	}
	eq.Slots[slot] = entry
	return nil
}

// EquipFromSlot moves one equippable item from inv.Slots[invSlot] into eq.Slots[def.Slot].
// Unique items preserve their InstanceID; stackable equipment decrements the stack by 1 and stores
// Quantity 1 with a nil InstanceID in the equipment slot. Swaps with an occupied equipment slot are
// atomic and return ErrInventoryFull without mutating either container if the replaced item cannot fit.
func EquipFromSlot(inv *InventoryComponent, eq *EquipmentComponent, cat *item.Catalog, invSlot int) (ItemEntry, *ItemEntry, error) {
	if inv == nil || eq == nil {
		return ItemEntry{}, nil, ErrInvalidItem
	}
	if invSlot < 0 || invSlot >= len(inv.Slots) {
		return ItemEntry{}, nil, ErrInvalidSlot
	}
	entry := inv.Slots[invSlot]
	if entry.IsEmpty() {
		return ItemEntry{}, nil, ErrItemNotFound
	}
	if err := entry.Validate(cat); err != nil {
		return ItemEntry{}, nil, err
	}
	def, ok := cat.Get(entry.DefinitionID)
	if !ok {
		return ItemEntry{}, nil, fmt.Errorf("%w: unknown definition %q", ErrInvalidItem, entry.DefinitionID)
	}
	if !def.IsEquippable() {
		return ItemEntry{}, nil, ErrNotEquippable
	}
	if eq.Slots == nil {
		eq.Slots = make(map[item.EquipmentSlot]ItemEntry)
	}

	if !def.IsStackable() {
		if entry.InstanceID.IsNil() || entry.Quantity != 1 {
			return ItemEntry{}, nil, ErrNotEquippable
		}
		if eq.HasInstance(entry.InstanceID) {
			return ItemEntry{}, nil, ErrDuplicateInstance
		}
		if prev, occupied := eq.Slots[def.Slot]; occupied && !prev.IsEmpty() {
			prevDef, ok := cat.Get(prev.DefinitionID)
			if !ok {
				return ItemEntry{}, nil, fmt.Errorf("%w: unknown definition %q", ErrInvalidItem, prev.DefinitionID)
			}
			if !prevDef.IsStackable() {
				eq.Slots[def.Slot] = entry
				inv.Slots[invSlot] = prev
				return entry, &prev, nil
			}
			invCopy := inv.Clone()
			invCopy.Slots[invSlot] = ItemEntry{}
			if _, rem, err := invCopy.AddStack(prevDef, 1); err != nil || rem != 0 {
				return ItemEntry{}, nil, ErrInventoryFull
			}
			*inv = invCopy
			eq.Slots[def.Slot] = entry
			return entry, &prev, nil
		}
		inv.Slots[invSlot] = ItemEntry{}
		eq.Slots[def.Slot] = entry
		return entry, nil, nil
	}

	if !entry.InstanceID.IsNil() || entry.Quantity < 1 {
		return ItemEntry{}, nil, ErrNotEquippable
	}
	equipped := ItemEntry{
		DefinitionID: def.ID,
		Quantity:     1,
	}

	if prev, occupied := eq.Slots[def.Slot]; occupied && !prev.IsEmpty() {
		if prev.DefinitionID == def.ID && prev.InstanceID.IsNil() {
			return equipped, &prev, nil
		}
		prevDef, ok := cat.Get(prev.DefinitionID)
		if !ok {
			return ItemEntry{}, nil, fmt.Errorf("%w: unknown definition %q", ErrInvalidItem, prev.DefinitionID)
		}
		invCopy := inv.Clone()
		decrementSlot(&invCopy, invSlot)
		if prevDef.IsStackable() {
			if _, rem, err := invCopy.AddStack(prevDef, 1); err != nil || rem != 0 {
				return ItemEntry{}, nil, ErrInventoryFull
			}
		} else {
			if _, err := invCopy.AddInstance(item.Item{
				ID:           prev.InstanceID,
				DefinitionID: prev.DefinitionID,
			}, prevDef); err != nil {
				return ItemEntry{}, nil, err
			}
		}
		*inv = invCopy
		eq.Slots[def.Slot] = equipped
		return equipped, &prev, nil
	}

	decrementSlot(inv, invSlot)
	eq.Slots[def.Slot] = equipped
	return equipped, nil, nil
}

func decrementSlot(inv *InventoryComponent, slot int) {
	inv.Slots[slot].Quantity--
	if inv.Slots[slot].Quantity <= 0 {
		inv.Slots[slot] = ItemEntry{}
	}
}

// UnequipToInventory moves an equipped item from eq.Slots[slot] back into inv.
// Stackable equipment merges into existing stacks or allocates an empty slot; unique items keep
// their InstanceID. Inventory capacity is verified before mutating either container.
func UnequipToInventory(inv *InventoryComponent, eq *EquipmentComponent, cat *item.Catalog, slot item.EquipmentSlot) (ItemEntry, int, error) {
	if inv == nil || eq == nil {
		return ItemEntry{}, -1, ErrInvalidItem
	}
	if !slot.IsEquipSlot() {
		return ItemEntry{}, -1, ErrInvalidEquipmentSlot
	}
	entry, ok := eq.Get(slot)
	if !ok {
		return ItemEntry{}, -1, ErrEquipmentSlotEmpty
	}
	def, ok := cat.Get(entry.DefinitionID)
	if !ok {
		return ItemEntry{}, -1, fmt.Errorf("%w: unknown definition %q", ErrInvalidItem, entry.DefinitionID)
	}

	if def.IsStackable() {
		invCopy := inv.Clone()
		if _, rem, err := invCopy.AddStack(def, 1); err != nil || rem != 0 {
			return ItemEntry{}, -1, ErrInventoryFull
		}
		destSlot := -1
		for i := range invCopy.Slots {
			if invCopy.Slots[i] != inv.Slots[i] {
				destSlot = i
				break
			}
		}
		*inv = invCopy
		delete(eq.Slots, slot)
		return entry, destSlot, nil
	}

	destSlot, err := inv.AddInstance(item.Item{
		ID:           entry.InstanceID,
		DefinitionID: entry.DefinitionID,
	}, def)
	if err != nil {
		return ItemEntry{}, -1, err
	}

	delete(eq.Slots, slot)
	return entry, destSlot, nil
}
