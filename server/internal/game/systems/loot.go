package systems

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

const (
	lootBagLifetime     = 60 * time.Second
	lootBagGatherRadius = 1.5
)

var lootContainerQuery = ecs.NewQuery(
	ecs.Comp[stage.LootContainerComponent](),
)

type DropResult struct {
	Entry stage.ItemEntry
	BagID ecs.EntityID
}

type Loot struct {
	RandFloat func() float64
	RandIntN  func(int) int
	Now       func() time.Time
}

func NewLoot() *Loot {
	return &Loot{
		RandFloat: rand.Float64,
		RandIntN:  rand.IntN,
		Now:       time.Now,
	}
}

func (l *Loot) now() time.Time {
	if l != nil && l.Now != nil {
		return l.Now()
	}
	return time.Now()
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
	now := l.now()
	var expired []ecs.EntityID
	for id := range lootContainerQuery.Iter(s.ECS) {
		lc, ok := ecs.Get[stage.LootContainerComponent](s.ECS, id)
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
func (l *Loot) GenerateForCreature(s *stage.Stage, entityID ecs.EntityID) ecs.EntityID {
	if s == nil || s.ECS == nil || s.ItemCatalog == nil {
		return uuid.Nil
	}
	ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, entityID)
	if !ok || ident.Kind != stage.EntityCreature || ident.ArchetypeID == "" {
		return uuid.Nil
	}
	tr, ok := ecs.Get[spatial.Transform](s.ECS, entityID)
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
	if s.Bounds.IsValid() {
		inset := s.Bounds.Inset(0.5)
		bagPos = inset.Clamp(bagPos)
	} else {
		if s.Width > 1 {
			bagPos.X = min(max(bagPos.X, 0.5), float64(s.Width)-0.5)
		}
		if s.Height > 1 {
			bagPos.Z = min(max(bagPos.Z, 0.5), float64(s.Height)-0.5)
		}
	}
	if s.Traversal != nil {
		py := tr.Position.Y
		if _, exactY, ok := s.Traversal.ResolvePoint(bagPos.X, bagPos.Z, &py, 1.5); ok {
			bagPos.Y = exactY
		}
	}

	return l.spawnLootBag(s, bagName, bagPos, rolled)
}

func (l *Loot) spawnLootBag(s *stage.Stage, bagName string, pos spatial.Vec3, items []stage.ItemEntry) ecs.EntityID {
	bagID := s.SpawnEntity(uuid.Nil, bagName, stage.EntityObject, stage.ArchetypeLootBag, spatial.NewTransform(pos))
	ecs.Set(s.ECS, bagID, stage.LootContainerComponent{
		Name:           bagName,
		Items:          items,
		DespawnOnEmpty: true,
		ExpiresAt:      l.now().Add(lootBagLifetime),
	})
	ecs.Set(s.ECS, bagID, stage.InteractableComponent{
		Action: stage.ActionContainerOpen,
		Label:  "Open Loot Bag",
		Range:  3.0,
	})
	return bagID
}

// DropFromInventory removes qty (all items in the slot when qty == 0) from invSlot,
// drops it into the nearest existing Loot Bag within lootBagGatherRadius or spawns a new
// Loot Bag, and returns an undo closure to roll back both inventory and bag state.
func (l *Loot) DropFromInventory(
	s *stage.Stage,
	p *stage.Player,
	invSlot int,
	qty int32,
) (DropResult, func(), error) {
	if s == nil || s.ECS == nil || s.ItemCatalog == nil {
		return DropResult{}, nil, fmt.Errorf("%w: stage item catalog unavailable", stage.ErrNotInteractable)
	}
	if p == nil || p.EntityID == uuid.Nil || !s.ECS.HasEntity(p.EntityID) {
		return DropResult{}, nil, stage.ErrEntityNotFound
	}
	if ecs.Has[stage.DeathComponent](s.ECS, p.EntityID) {
		return DropResult{}, nil, ErrActorDead
	}
	if health, hasHealth := ecs.Get[stage.HealthComponent](s.ECS, p.EntityID); hasHealth && health.IsDead() {
		return DropResult{}, nil, ErrActorDead
	}

	tr, hasTr := ecs.Get[spatial.Transform](s.ECS, p.EntityID)
	if !hasTr {
		return DropResult{}, nil, stage.ErrEntityNotFound
	}
	inv, hasInv := ecs.Get[stage.InventoryComponent](s.ECS, p.EntityID)
	if !hasInv {
		return DropResult{}, nil, fmt.Errorf("%w: actor has no inventory", stage.ErrNotInteractable)
	}
	if invSlot < 0 || invSlot >= len(inv.Slots) {
		return DropResult{}, nil, stage.ErrInvalidSlot
	}
	entry := inv.Slots[invSlot]
	if entry.IsEmpty() {
		return DropResult{}, nil, stage.ErrItemNotFound
	}
	if qty == 0 {
		qty = entry.Quantity
	}
	if qty < 0 {
		return DropResult{}, nil, stage.ErrInvalidQuantity
	}
	if qty > entry.Quantity {
		return DropResult{}, nil, stage.ErrInsufficientQuantity
	}
	if !entry.InstanceID.IsNil() && qty != 1 {
		return DropResult{}, nil, stage.ErrInvalidQuantity
	}

	def, ok := s.ItemCatalog.Get(entry.DefinitionID)
	if !ok {
		return DropResult{}, nil, stage.ErrInvalidItem
	}

	prevInv := inv.Clone()
	dropped, err := inv.RemoveFromSlot(invSlot, qty)
	if err != nil {
		return DropResult{}, nil, err
	}

	dropPos := s.ClampPosition(tr.Position)
	if s.Traversal != nil {
		py := tr.Position.Y
		if _, exactY, ok := s.Traversal.ResolvePoint(dropPos.X, dropPos.Z, &py, 1.5); ok {
			dropPos.Y = exactY
		}
	}

	var nearestBagID ecs.EntityID
	var nearestLC *stage.LootContainerComponent
	bestDistSq := lootBagGatherRadius*lootBagGatherRadius + 1e-9

	for id := range lootContainerQuery.Iter(s.ECS) {
		ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, id)
		if !ok || ident.Kind != stage.EntityObject || ident.ArchetypeID != stage.ArchetypeLootBag {
			continue
		}
		lc, ok := ecs.Get[stage.LootContainerComponent](s.ECS, id)
		if !ok || !lc.DespawnOnEmpty {
			continue
		}
		bagTr, ok := ecs.Get[spatial.Transform](s.ECS, id)
		if !ok {
			continue
		}
		if math.Abs(bagTr.Position.Y-dropPos.Y) > 1.5 {
			continue
		}
		dx := bagTr.Position.X - dropPos.X
		dz := bagTr.Position.Z - dropPos.Z
		distSq := dx*dx + dz*dz
		if distSq <= lootBagGatherRadius*lootBagGatherRadius && distSq < bestDistSq {
			bestDistSq = distSq
			nearestBagID = id
			nearestLC = lc
		}
	}

	var prevLC stage.LootContainerComponent
	var bagID ecs.EntityID
	if nearestLC != nil {
		prevLC = *nearestLC
		prevLC.Items = slices.Clone(nearestLC.Items)
		appendEntryToContainer(nearestLC, dropped, def)
		nearestLC.ExpiresAt = l.now().Add(lootBagLifetime)
		bagID = nearestBagID
	} else {
		bagID = l.spawnLootBag(s, "Loot Bag", dropPos, []stage.ItemEntry{dropped})
	}

	p.Inventory = inv.Clone()

	undo := func() {
		*inv = prevInv
		p.Inventory = prevInv.Clone()
		if nearestLC != nil {
			*nearestLC = prevLC
		} else {
			s.RemoveEntity(bagID)
		}
	}

	return DropResult{
		Entry: dropped,
		BagID: bagID,
	}, undo, nil
}

func appendEntryToContainer(lc *stage.LootContainerComponent, dropped stage.ItemEntry, def item.ItemDefinition) {
	if def.IsStackable() {
		rem := dropped.Quantity
		for i := range lc.Items {
			if rem == 0 {
				break
			}
			it := &lc.Items[i]
			if it.IsEmpty() || it.DefinitionID != def.ID || !it.InstanceID.IsNil() || it.Quantity >= def.MaxStack {
				continue
			}
			delta := min(def.MaxStack-it.Quantity, rem)
			it.Quantity += delta
			rem -= delta
		}
		for rem > 0 {
			chunk := min(def.MaxStack, rem)
			lc.Items = append(lc.Items, stage.ItemEntry{
				DefinitionID: def.ID,
				Quantity:     chunk,
			})
			rem -= chunk
		}
		return
	}
	lc.Items = append(lc.Items, dropped)
}

func (l *Loot) Open(s *stage.Stage, actorID, targetID ecs.EntityID) (string, []stage.ItemEntry, error) {
	if s == nil || s.ECS == nil {
		return "", nil, fmt.Errorf("%w: stage unavailable", stage.ErrNotInteractable)
	}
	if err := s.ResolveInteractable(actorID, targetID, stage.ActionContainerOpen); err != nil {
		return "", nil, err
	}
	lc, ok := ecs.Get[stage.LootContainerComponent](s.ECS, targetID)
	if !ok {
		return "", nil, fmt.Errorf("%w: target has no loot container", stage.ErrNotInteractable)
	}
	return lc.Name, slices.Clone(lc.Items), nil
}

// Take transfers up to qty items (or the full slot when qty == 0) from slotIdx
// in targetID's LootContainerComponent into actorID's InventoryComponent.
// It returns an undo closure that restores inventory and container state (including
// resurrecting despawned bags) on rollback.
func (l *Loot) Take(s *stage.Stage, actorID, targetID ecs.EntityID, slotIdx int, qty int32) (stage.ItemEntry, []stage.ItemEntry, func(), error) {
	if s == nil || s.ECS == nil || s.ItemCatalog == nil {
		return stage.ItemEntry{}, nil, nil, fmt.Errorf("%w: stage item catalog unavailable", stage.ErrNotInteractable)
	}
	if err := s.ResolveInteractable(actorID, targetID, stage.ActionContainerOpen); err != nil {
		return stage.ItemEntry{}, nil, nil, err
	}
	lc, ok := ecs.Get[stage.LootContainerComponent](s.ECS, targetID)
	if !ok {
		return stage.ItemEntry{}, nil, nil, fmt.Errorf("%w: target has no loot container", stage.ErrNotInteractable)
	}
	if slotIdx < 0 || slotIdx >= len(lc.Items) {
		return stage.ItemEntry{}, nil, nil, stage.ErrInvalidSlot
	}
	entry := lc.Items[slotIdx]
	if entry.IsEmpty() {
		return stage.ItemEntry{}, nil, nil, stage.ErrItemNotFound
	}
	if err := entry.Validate(s.ItemCatalog); err != nil {
		return stage.ItemEntry{}, nil, nil, err
	}
	if qty == 0 {
		qty = entry.Quantity
	}
	if qty < 0 {
		return stage.ItemEntry{}, nil, nil, stage.ErrInvalidQuantity
	}
	if qty > entry.Quantity {
		return stage.ItemEntry{}, nil, nil, stage.ErrInsufficientQuantity
	}
	def, ok := s.ItemCatalog.Get(entry.DefinitionID)
	if !ok {
		return stage.ItemEntry{}, nil, nil, fmt.Errorf("%w: unknown item %q", stage.ErrInvalidItem, entry.DefinitionID)
	}
	if !def.IsStackable() && qty != 1 {
		return stage.ItemEntry{}, nil, nil, stage.ErrInvalidQuantity
	}

	inv, ok := ecs.Get[stage.InventoryComponent](s.ECS, actorID)
	if !ok {
		return stage.ItemEntry{}, nil, nil, fmt.Errorf("%w: actor has no inventory", stage.ErrNotInteractable)
	}

	prevInv := inv.Clone()
	prevLC := *lc
	prevLC.Items = slices.Clone(lc.Items)
	prevIdent, hadIdent := ecs.Get[stage.IdentityComponent](s.ECS, targetID)
	prevTr, hadTr := ecs.Get[spatial.Transform](s.ECS, targetID)
	prevInteract, hadInteract := ecs.Get[stage.InteractableComponent](s.ECS, targetID)

	var transferred stage.ItemEntry
	if def.IsStackable() {
		added, _, err := inv.AddStack(def, qty)
		if err != nil {
			*inv = prevInv
			return stage.ItemEntry{}, nil, nil, err
		}
		transferred = stage.ItemEntry{
			DefinitionID: entry.DefinitionID,
			Quantity:     added,
		}
		leftover := entry.Quantity - added
		if leftover > 0 {
			lc.Items[slotIdx].Quantity = leftover
		} else {
			lc.Items = slices.Delete(lc.Items, slotIdx, slotIdx+1)
		}
	} else {
		inst := item.Item{
			ID:           entry.InstanceID,
			DefinitionID: entry.DefinitionID,
		}
		if _, err := inv.AddInstance(inst, def); err != nil {
			*inv = prevInv
			return stage.ItemEntry{}, nil, nil, err
		}
		transferred = entry
		lc.Items = slices.Delete(lc.Items, slotIdx, slotIdx+1)
	}

	remaining := slices.Clone(lc.Items)
	despawned := len(remaining) == 0 && lc.DespawnOnEmpty
	if despawned {
		s.RemoveEntity(targetID)
	}

	undo := func() {
		*inv = prevInv
		if despawned && !s.ECS.HasEntity(targetID) && hadIdent && hadTr {
			s.SpawnEntity(targetID, prevIdent.Name, prevIdent.Kind, prevIdent.ArchetypeID, *prevTr)
			if hadInteract {
				ecs.Set(s.ECS, targetID, *prevInteract)
			}
			ecs.Set(s.ECS, targetID, prevLC)
		} else {
			*lc = prevLC
		}
	}

	return transferred, remaining, undo, nil
}
