package systems

import (
	"fmt"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
)

type Pickup struct{}

func NewPickup() *Pickup { return &Pickup{} }

func (p *Pickup) Name() string { return "pickup" }

// Pickup validates interaction range and collectibility, transfers the world item
// into the actor's InventoryComponent, removes the world entity, and returns an undo
// closure that restores both inventory and the world entity on rollback.
func (p *Pickup) Pickup(s *stage.Stage, actorID, targetID ecs.EntityID) (stage.ItemEntry, func(), error) {
	if s == nil || s.ECS == nil || s.ItemCatalog == nil {
		return stage.ItemEntry{}, nil, fmt.Errorf("%w: stage item catalog unavailable", stage.ErrNotInteractable)
	}

	if err := s.ResolveInteractable(actorID, targetID, stage.ActionItemPickup); err != nil {
		return stage.ItemEntry{}, nil, err
	}

	itemCmp, ok := ecs.Get[stage.ItemComponent](s.ECS, targetID)
	if !ok {
		return stage.ItemEntry{}, nil, fmt.Errorf("%w: target is not a collectible item", stage.ErrNotInteractable)
	}
	if err := itemCmp.Entry.Validate(s.ItemCatalog); err != nil {
		return stage.ItemEntry{}, nil, err
	}
	def, ok := s.ItemCatalog.Get(itemCmp.Entry.DefinitionID)
	if !ok {
		return stage.ItemEntry{}, nil, fmt.Errorf("%w: unknown item definition %q", stage.ErrInvalidItem, itemCmp.Entry.DefinitionID)
	}

	inv, ok := ecs.Get[stage.InventoryComponent](s.ECS, actorID)
	if !ok {
		return stage.ItemEntry{}, nil, fmt.Errorf("%w: actor has no inventory", stage.ErrNotInteractable)
	}

	prevInv := inv.Clone()
	prevIdent, hadIdent := ecs.Get[stage.IdentityComponent](s.ECS, targetID)
	prevTr, hadTr := ecs.Get[spatial.Transform](s.ECS, targetID)
	prevInteract, hadInteract := ecs.Get[stage.InteractableComponent](s.ECS, targetID)
	savedItem := *itemCmp

	if def.IsStackable() {
		if !inv.CanAddStack(def, itemCmp.Entry.Quantity) {
			return stage.ItemEntry{}, nil, stage.ErrInventoryFull
		}
		if _, rem, err := inv.AddStack(def, itemCmp.Entry.Quantity); err != nil || rem != 0 {
			*inv = prevInv
			if err != nil {
				return stage.ItemEntry{}, nil, err
			}
			return stage.ItemEntry{}, nil, stage.ErrInventoryFull
		}
	} else {
		inst := item.Item{
			ID:           itemCmp.Entry.InstanceID,
			DefinitionID: itemCmp.Entry.DefinitionID,
		}
		if _, err := inv.AddInstance(inst, def); err != nil {
			*inv = prevInv
			return stage.ItemEntry{}, nil, err
		}
	}

	transferred := itemCmp.Entry
	s.RemoveEntity(targetID)

	undo := func() {
		*inv = prevInv
		if hadIdent && hadTr && !s.ECS.HasEntity(targetID) {
			s.SpawnEntity(targetID, prevIdent.Name, prevIdent.Kind, prevIdent.ArchetypeID, *prevTr)
			ecs.Set(s.ECS, targetID, savedItem)
			if hadInteract {
				ecs.Set(s.ECS, targetID, *prevInteract)
			}
		}
	}

	return transferred, undo, nil
}
