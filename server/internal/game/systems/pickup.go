package systems

import (
	"fmt"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
)

type Pickup struct{}

func NewPickup() *Pickup { return &Pickup{} }

func (p *Pickup) Name() string { return "pickup" }

// Pickup validates interaction range and collectibility, transfers the world item
// into the actor's InventoryComponent, and removes the world entity only after
// transfer succeeds.
func (p *Pickup) Pickup(s *stage.Stage, actorID, targetID stage.EntityID) (stage.ItemEntry, error) {
	if s == nil || s.ECS == nil || s.ItemCatalog == nil {
		return stage.ItemEntry{}, fmt.Errorf("%w: stage item catalog unavailable", stage.ErrNotInteractable)
	}

	if err := s.ResolveInteractable(actorID, targetID, stage.ActionItemPickup); err != nil {
		return stage.ItemEntry{}, err
	}

	itemCmp, ok := stage.Get[stage.ItemComponent](s.ECS, targetID)
	if !ok {
		return stage.ItemEntry{}, fmt.Errorf("%w: target is not a collectible item", stage.ErrNotInteractable)
	}
	if err := itemCmp.Entry.Validate(s.ItemCatalog); err != nil {
		return stage.ItemEntry{}, err
	}
	def, ok := s.ItemCatalog.Get(itemCmp.Entry.DefinitionID)
	if !ok {
		return stage.ItemEntry{}, fmt.Errorf("%w: unknown item definition %q", stage.ErrInvalidItem, itemCmp.Entry.DefinitionID)
	}

	inv, ok := stage.Get[stage.InventoryComponent](s.ECS, actorID)
	if !ok {
		return stage.ItemEntry{}, fmt.Errorf("%w: actor has no inventory", stage.ErrNotInteractable)
	}

	if def.IsStackable() {
		if !inv.CanAddStack(def, itemCmp.Entry.Quantity) {
			return stage.ItemEntry{}, stage.ErrInventoryFull
		}
		if _, rem, err := inv.AddStack(def, itemCmp.Entry.Quantity); err != nil || rem != 0 {
			if err != nil {
				return stage.ItemEntry{}, err
			}
			return stage.ItemEntry{}, stage.ErrInventoryFull
		}
	} else {
		inst := item.Item{
			ID:           itemCmp.Entry.InstanceID,
			DefinitionID: itemCmp.Entry.DefinitionID,
		}
		if _, err := inv.AddInstance(inst, def); err != nil {
			return stage.ItemEntry{}, err
		}
	}

	transferred := itemCmp.Entry
	s.RemoveEntity(targetID)
	return transferred, nil
}
