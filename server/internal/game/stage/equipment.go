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
	if entry.InstanceID.IsNil() || entry.Quantity != 1 {
		return fmt.Errorf("%w: equipment requires an individual instance", ErrInvalidItem)
	}
	if eq.HasInstance(entry.InstanceID) {
		return ErrDuplicateInstance
	}
	eq.Slots[slot] = entry
	return nil
}

// EquipFromSlot moves an equippable item instance from inv.Slots[invSlot] into eq.Slots[def.Slot].
// If the destination equipment slot is already occupied, the previous item is atomically swapped
// back into inv.Slots[invSlot] so neither item is duplicated or lost.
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
	if !def.IsEquippable() || def.IsStackable() || entry.InstanceID.IsNil() || entry.Quantity != 1 {
		return ItemEntry{}, nil, ErrNotEquippable
	}
	if eq.HasInstance(entry.InstanceID) {
		return ItemEntry{}, nil, ErrDuplicateInstance
	}
	if eq.Slots == nil {
		eq.Slots = make(map[item.EquipmentSlot]ItemEntry)
	}

	if prev, occupied := eq.Slots[def.Slot]; occupied && !prev.IsEmpty() {
		eq.Slots[def.Slot] = entry
		inv.Slots[invSlot] = prev
		return entry, &prev, nil
	}

	inv.Slots[invSlot] = ItemEntry{}
	eq.Slots[def.Slot] = entry
	return entry, nil, nil
}

// UnequipToInventory moves an equipped item from eq.Slots[slot] back into inv.
// It verifies available inventory capacity before mutating either container.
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
