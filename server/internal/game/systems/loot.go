package systems

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

const lootBagLifetime = 60 * time.Second

var lootContainerQuery = stage.NewQuery(
	stage.Comp[stage.LootContainerComponent](),
)

type Loot struct {
	RandFloat func() float64
	RandIntN  func(int) int
}

func NewLoot() *Loot {
	return &Loot{
		RandFloat: rand.Float64,
		RandIntN:  rand.IntN,
	}
}

func (l *Loot) Name() string { return "loot" }

func (l *Loot) randFloat() float64 {
	if l != nil && l.RandFloat != nil {
		return l.RandFloat()
	}
	return rand.Float64()
}

func (l *Loot) randIntN(n int) int {
	if n <= 1 {
		return 0
	}
	if l != nil && l.RandIntN != nil {
		return l.RandIntN(n)
	}
	return rand.IntN(n)
}

// Tick removes expired loot bags from the stage.
func (l *Loot) Tick(s *stage.Stage, _ float64) {
	if s == nil || s.ECS == nil {
		return
	}
	now := time.Now()
	var expired []stage.EntityID
	for id := range lootContainerQuery.Iter(s.ECS) {
		lc, ok := stage.Get[stage.LootContainerComponent](s.ECS, id)
		if !ok || lc.ExpiresAt.IsZero() {
			continue
		}
		if !now.Before(lc.ExpiresAt) {
			expired = append(expired, id)
		}
	}
	for _, id := range expired {
		s.RemoveEntity(id)
	}
}

// GenerateForCreature rolls loot entries for a deceased non-player creature and spawns
// a separate Loot Bag entity at the creature's position when any items drop.
func (l *Loot) GenerateForCreature(s *stage.Stage, entityID stage.EntityID) stage.EntityID {
	if s == nil || s.ECS == nil || s.ItemCatalog == nil {
		return uuid.Nil
	}
	ident, ok := stage.Get[stage.IdentityComponent](s.ECS, entityID)
	if !ok || ident.Kind != stage.EntityCreature || ident.ArchetypeID == "" {
		return uuid.Nil
	}
	tr, ok := stage.Get[stage.Transform](s.ECS, entityID)
	if !ok {
		return uuid.Nil
	}
	arch, ok := s.Archetypes[ident.ArchetypeID]
	if !ok || len(arch.Loot) == 0 {
		return uuid.Nil
	}

	var rolled []stage.ItemEntry
	for _, entry := range arch.Loot {
		if l.randFloat() >= entry.Chance {
			continue
		}
		def, ok := s.ItemCatalog.Get(entry.ItemID)
		if !ok {
			continue
		}
		qty := entry.Min
		if entry.Max > entry.Min {
			qty += int32(l.randIntN(int(entry.Max-entry.Min) + 1))
		}
		if qty <= 0 {
			continue
		}

		if def.IsStackable() {
			for qty > 0 {
				chunk := min(qty, def.MaxStack)
				rolled = append(rolled, stage.ItemEntry{
					DefinitionID: def.ID,
					Quantity:     chunk,
				})
				qty -= chunk
			}
		} else {
			for range qty {
				inst, err := item.NewItemInstance(def)
				if err != nil {
					continue
				}
				rolled = append(rolled, stage.ItemEntry{
					DefinitionID: def.ID,
					InstanceID:   inst.ID,
					Quantity:     1,
				})
			}
		}
	}

	if len(rolled) == 0 {
		return uuid.Nil
	}

	creatureName := ident.Name
	if creatureName == "" {
		creatureName = arch.Name
	}
	bagName := "Loot Bag"
	if creatureName != "" {
		bagName = creatureName + " Loot Bag"
	}

	bagPos := tr.Position
	bagPos.X += 0.65
	bagPos.Z += 0.45
	if s.Width > 1 {
		bagPos.X = min(max(bagPos.X, 0.5), float64(s.Width)-0.5)
	}
	if s.Height > 1 {
		bagPos.Z = min(max(bagPos.Z, 0.5), float64(s.Height)-0.5)
	}

	bagID := s.SpawnEntity(uuid.Nil, bagName, stage.EntityObject, stage.ArchetypeLootBag, stage.NewTransform(bagPos))
	stage.Set(s.ECS, bagID, stage.LootContainerComponent{
		Name:           bagName,
		Items:          rolled,
		DespawnOnEmpty: true,
		ExpiresAt:      time.Now().Add(lootBagLifetime),
	})
	stage.Set(s.ECS, bagID, stage.InteractableComponent{
		Action: stage.ActionContainerOpen,
		Label:  "Open Loot Bag",
		Range:  3.0,
	})
	return bagID
}

func (l *Loot) Open(s *stage.Stage, actorID, targetID stage.EntityID) (string, []stage.ItemEntry, error) {
	if s == nil || s.ECS == nil {
		return "", nil, fmt.Errorf("%w: stage unavailable", stage.ErrNotInteractable)
	}
	if err := s.ResolveInteractable(actorID, targetID, stage.ActionContainerOpen); err != nil {
		return "", nil, err
	}
	lc, ok := stage.Get[stage.LootContainerComponent](s.ECS, targetID)
	if !ok {
		return "", nil, fmt.Errorf("%w: target has no loot container", stage.ErrNotInteractable)
	}
	return lc.Name, slices.Clone(lc.Items), nil
}

// Take transfers the entry at slotIdx from targetID's LootContainerComponent into actorID's InventoryComponent.
// It preserves individual InstanceIDs and leaves partial stack remainders or full-inventory failures intact.
func (l *Loot) Take(s *stage.Stage, actorID, targetID stage.EntityID, slotIdx int) (stage.ItemEntry, []stage.ItemEntry, error) {
	if s == nil || s.ECS == nil || s.ItemCatalog == nil {
		return stage.ItemEntry{}, nil, fmt.Errorf("%w: stage item catalog unavailable", stage.ErrNotInteractable)
	}
	if err := s.ResolveInteractable(actorID, targetID, stage.ActionContainerOpen); err != nil {
		return stage.ItemEntry{}, nil, err
	}
	lc, ok := stage.Get[stage.LootContainerComponent](s.ECS, targetID)
	if !ok {
		return stage.ItemEntry{}, nil, fmt.Errorf("%w: target has no loot container", stage.ErrNotInteractable)
	}
	if slotIdx < 0 || slotIdx >= len(lc.Items) {
		return stage.ItemEntry{}, nil, stage.ErrInvalidSlot
	}
	entry := lc.Items[slotIdx]
	if entry.IsEmpty() {
		return stage.ItemEntry{}, nil, stage.ErrItemNotFound
	}
	if err := entry.Validate(s.ItemCatalog); err != nil {
		return stage.ItemEntry{}, nil, err
	}
	def, ok := s.ItemCatalog.Get(entry.DefinitionID)
	if !ok {
		return stage.ItemEntry{}, nil, fmt.Errorf("%w: unknown item %q", stage.ErrInvalidItem, entry.DefinitionID)
	}

	inv, ok := stage.Get[stage.InventoryComponent](s.ECS, actorID)
	if !ok {
		return stage.ItemEntry{}, nil, fmt.Errorf("%w: actor has no inventory", stage.ErrNotInteractable)
	}

	var transferred stage.ItemEntry
	if def.IsStackable() {
		added, rem, err := inv.AddStack(def, entry.Quantity)
		if err != nil {
			return stage.ItemEntry{}, nil, err
		}
		transferred = stage.ItemEntry{
			DefinitionID: entry.DefinitionID,
			Quantity:     added,
		}
		if rem > 0 {
			lc.Items[slotIdx].Quantity = rem
		} else {
			lc.Items = slices.Delete(lc.Items, slotIdx, slotIdx+1)
		}
	} else {
		inst := item.Item{
			ID:           entry.InstanceID,
			DefinitionID: entry.DefinitionID,
		}
		if _, err := inv.AddInstance(inst, def); err != nil {
			return stage.ItemEntry{}, nil, err
		}
		transferred = entry
		lc.Items = slices.Delete(lc.Items, slotIdx, slotIdx+1)
	}

	remaining := slices.Clone(lc.Items)
	if len(remaining) == 0 && lc.DespawnOnEmpty {
		s.RemoveEntity(targetID)
	}

	return transferred, remaining, nil
}
