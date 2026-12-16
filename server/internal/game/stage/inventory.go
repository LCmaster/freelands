package stage

import (
	"errors"
	"fmt"

	"github.com/LCmaster/freelands/server/internal/item"
)

const DefaultInventoryCapacity = 20

var (
	ErrInventoryFull        = errors.New("inventory is full")
	ErrInvalidQuantity      = errors.New("invalid item quantity")
	ErrInvalidSlot          = errors.New("invalid inventory slot")
	ErrInvalidItem          = errors.New("invalid item")
	ErrItemNotFound         = errors.New("item not found")
	ErrDuplicateInstance    = errors.New("duplicate item instance id")
	ErrNotStackable         = errors.New("item definition is not stackable")
	ErrNotInstance          = errors.New("stackable item cannot use individual instance")
	ErrInsufficientQuantity = errors.New("insufficient item quantity")
	ErrSlotOccupied         = errors.New("inventory slot is already occupied")
)

type ItemEntry struct {
	DefinitionID item.ItemDefinitionID `json:"definition_id"`
	InstanceID   item.ItemID           `json:"instance_id,omitempty"`
	Quantity     int32                 `json:"quantity"`
}

func (e ItemEntry) IsEmpty() bool {
	return e.DefinitionID == "" && e.InstanceID.IsNil() && e.Quantity == 0
}

func (e ItemEntry) Validate(cat *item.Catalog) error {
	if e.IsEmpty() {
		return nil
	}
	if e.DefinitionID == "" {
		return fmt.Errorf("%w: missing definition id", ErrInvalidItem)
	}
	if e.Quantity < 1 {
		return fmt.Errorf("%w: non-empty entry must have quantity >= 1", ErrInvalidQuantity)
	}
	def, ok := cat.Get(e.DefinitionID)
	if !ok {
		return fmt.Errorf("%w: unknown definition %q", ErrInvalidItem, e.DefinitionID)
	}
	if def.IsStackable() {
		if !e.InstanceID.IsNil() {
			return fmt.Errorf("%w: stackable item %q must have nil instance id", ErrNotInstance, e.DefinitionID)
		}
		if e.Quantity > def.MaxStack {
			return fmt.Errorf("%w: quantity %d exceeds max_stack %d for %q", ErrInvalidQuantity, e.Quantity, def.MaxStack, e.DefinitionID)
		}
	} else {
		if e.InstanceID.IsNil() {
			return fmt.Errorf("%w: non-stackable item %q requires instance id", ErrInvalidItem, e.DefinitionID)
		}
		if e.Quantity != 1 {
			return fmt.Errorf("%w: non-stackable item %q must have quantity 1, got %d", ErrInvalidQuantity, e.DefinitionID, e.Quantity)
		}
	}
	return nil
}

type InventoryComponent struct {
	Slots []ItemEntry
}

func (InventoryComponent) ComponentName() string { return "inventory" }

func NewInventory(capacity int) InventoryComponent {
	if capacity <= 0 {
		capacity = DefaultInventoryCapacity
	}
	return InventoryComponent{
		Slots: make([]ItemEntry, capacity),
	}
}

func (inv *InventoryComponent) Clone() InventoryComponent {
	if inv == nil {
		return NewInventory(DefaultInventoryCapacity)
	}
	out := make([]ItemEntry, len(inv.Slots))
	copy(out, inv.Slots)
	return InventoryComponent{Slots: out}
}

func (inv *InventoryComponent) Capacity() int {
	if inv == nil {
		return 0
	}
	return len(inv.Slots)
}

func (inv *InventoryComponent) EmptySlotCount() int {
	if inv == nil {
		return 0
	}
	count := 0
	for _, entry := range inv.Slots {
		if entry.IsEmpty() {
			count++
		}
	}
	return count
}

func (inv *InventoryComponent) HasInstance(id item.ItemID) bool {
	_, ok := inv.FindInstance(id)
	return ok
}

func (inv *InventoryComponent) FindInstance(id item.ItemID) (int, bool) {
	if inv == nil || id.IsNil() {
		return -1, false
	}
	for i, entry := range inv.Slots {
		if !entry.IsEmpty() && entry.InstanceID == id {
			return i, true
		}
	}
	return -1, false
}

func (inv *InventoryComponent) TotalQuantity(defID item.ItemDefinitionID) int32 {
	if inv == nil || defID == "" {
		return 0
	}
	var total int32
	for _, entry := range inv.Slots {
		if !entry.IsEmpty() && entry.DefinitionID == defID {
			total += entry.Quantity
		}
	}
	return total
}

func (inv *InventoryComponent) TotalQuantity64(defID item.ItemDefinitionID) int64 {
	if inv == nil || defID == "" {
		return 0
	}
	var total int64
	for _, entry := range inv.Slots {
		if !entry.IsEmpty() && entry.DefinitionID == defID {
			total += int64(entry.Quantity)
		}
	}
	return total
}

func (inv *InventoryComponent) CanAddStack(def item.ItemDefinition, qty int32) bool {
	if inv == nil || !def.IsStackable() || qty <= 0 {
		return false
	}
	var capacity int64
	for _, entry := range inv.Slots {
		if entry.IsEmpty() {
			capacity += int64(def.MaxStack)
		} else if entry.DefinitionID == def.ID && entry.InstanceID.IsNil() && entry.Quantity < def.MaxStack {
			capacity += int64(def.MaxStack - entry.Quantity)
		}
		if capacity >= int64(qty) {
			return true
		}
	}
	return false
}

// AddStack adds qty of a stackable item definition, merging into existing compatible
// stacks before allocating empty slots. It returns (added, remainder, err).
// If no capacity is available at all, it returns (0, qty, ErrInventoryFull).
// If part of qty fits, it adds as much as fits and returns (added, remainder, nil).
func (inv *InventoryComponent) AddStack(def item.ItemDefinition, qty int32) (int32, int32, error) {
	if inv == nil {
		return 0, qty, ErrInventoryFull
	}
	if err := def.Validate(); err != nil {
		return 0, qty, fmt.Errorf("%w: %v", ErrInvalidItem, err)
	}
	if !def.IsStackable() {
		return 0, qty, ErrNotStackable
	}
	if qty <= 0 {
		return 0, qty, ErrInvalidQuantity
	}

	remaining := qty

	// Pass 1: merge into existing stacks up to MaxStack.
	for i := range inv.Slots {
		if remaining == 0 {
			break
		}
		entry := &inv.Slots[i]
		if entry.IsEmpty() || entry.DefinitionID != def.ID || !entry.InstanceID.IsNil() {
			continue
		}
		space := def.MaxStack - entry.Quantity
		if space <= 0 {
			continue
		}
		delta := min(space, remaining)
		entry.Quantity += delta
		remaining -= delta
	}

	// Pass 2: allocate empty slots up to MaxStack each.
	for i := range inv.Slots {
		if remaining == 0 {
			break
		}
		if !inv.Slots[i].IsEmpty() {
			continue
		}
		delta := min(def.MaxStack, remaining)
		inv.Slots[i] = ItemEntry{
			DefinitionID: def.ID,
			Quantity:     delta,
		}
		remaining -= delta
	}

	added := qty - remaining
	if added == 0 {
		return 0, qty, ErrInventoryFull
	}
	return added, remaining, nil
}

// AddInstance inserts an individually identified non-stackable item into the first empty slot.
func (inv *InventoryComponent) AddInstance(it item.Item, def item.ItemDefinition) (int, error) {
	if inv == nil {
		return -1, ErrInventoryFull
	}
	if err := def.Validate(); err != nil {
		return -1, fmt.Errorf("%w: %v", ErrInvalidItem, err)
	}
	if def.IsStackable() {
		return -1, ErrNotInstance
	}
	if it.ID.IsNil() {
		return -1, fmt.Errorf("%w: instance id cannot be nil", ErrInvalidItem)
	}
	if it.DefinitionID != def.ID {
		return -1, fmt.Errorf("%w: item definition %q does not match %q", ErrInvalidItem, it.DefinitionID, def.ID)
	}
	if inv.HasInstance(it.ID) {
		return -1, ErrDuplicateInstance
	}

	for i := range inv.Slots {
		if inv.Slots[i].IsEmpty() {
			inv.Slots[i] = ItemEntry{
				DefinitionID: it.DefinitionID,
				InstanceID:   it.ID,
				Quantity:     1,
			}
			return i, nil
		}
	}
	return -1, ErrInventoryFull
}

// SetEntryAt places a validated persisted entry into an empty slot index without overwriting.
func (inv *InventoryComponent) SetEntryAt(slot int, entry ItemEntry, cat *item.Catalog) error {
	if inv == nil || slot < 0 || slot >= len(inv.Slots) {
		return ErrInvalidSlot
	}
	if !inv.Slots[slot].IsEmpty() {
		return ErrSlotOccupied
	}
	if err := entry.Validate(cat); err != nil {
		return err
	}
	if !entry.InstanceID.IsNil() && inv.HasInstance(entry.InstanceID) {
		return ErrDuplicateInstance
	}
	inv.Slots[slot] = entry
	return nil
}

// RemoveStack removes qty of a stackable definition across slots without partial mutation on error.
func (inv *InventoryComponent) RemoveStack(defID item.ItemDefinitionID, qty int32) error {
	if inv == nil || defID == "" {
		return ErrInvalidItem
	}
	if qty <= 0 {
		return ErrInvalidQuantity
	}

	var available int64
	for _, entry := range inv.Slots {
		if !entry.IsEmpty() && entry.DefinitionID == defID {
			if !entry.InstanceID.IsNil() {
				return ErrNotStackable
			}
			available += int64(entry.Quantity)
		}
	}
	if available < int64(qty) {
		return ErrInsufficientQuantity
	}

	remaining := qty
	for i := len(inv.Slots) - 1; i >= 0 && remaining > 0; i-- {
		entry := &inv.Slots[i]
		if entry.IsEmpty() || entry.DefinitionID != defID || !entry.InstanceID.IsNil() {
			continue
		}
		if entry.Quantity <= remaining {
			remaining -= entry.Quantity
			inv.Slots[i] = ItemEntry{}
		} else {
			entry.Quantity -= remaining
			remaining = 0
		}
	}
	return nil
}

// RemoveFromSlot removes qty from the specified slot and returns the removed ItemEntry.
// When the slot reaches zero, it is cleared to an empty ItemEntry.
func (inv *InventoryComponent) RemoveFromSlot(slot int, qty int32) (ItemEntry, error) {
	if inv == nil || slot < 0 || slot >= len(inv.Slots) {
		return ItemEntry{}, ErrInvalidSlot
	}
	if qty <= 0 {
		return ItemEntry{}, ErrInvalidQuantity
	}
	entry := inv.Slots[slot]
	if entry.IsEmpty() {
		return ItemEntry{}, ErrItemNotFound
	}
	if qty > entry.Quantity {
		return ItemEntry{}, ErrInsufficientQuantity
	}
	if !entry.InstanceID.IsNil() && qty != 1 {
		return ItemEntry{}, ErrInvalidQuantity
	}

	removed := ItemEntry{
		DefinitionID: entry.DefinitionID,
		InstanceID:   entry.InstanceID,
		Quantity:     qty,
	}
	if entry.Quantity == qty {
		inv.Slots[slot] = ItemEntry{}
	} else {
		inv.Slots[slot].Quantity -= qty
	}
	return removed, nil
}

// RemoveInstance removes and returns an individually tracked item by its ItemID.
func (inv *InventoryComponent) RemoveInstance(id item.ItemID) (ItemEntry, int, error) {
	if id.IsNil() {
		return ItemEntry{}, -1, ErrInvalidItem
	}
	slot, ok := inv.FindInstance(id)
	if !ok {
		return ItemEntry{}, -1, ErrItemNotFound
	}
	entry := inv.Slots[slot]
	inv.Slots[slot] = ItemEntry{}
	return entry, slot, nil
}
