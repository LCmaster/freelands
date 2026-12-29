package game

import (
	"context"
	"fmt"
	"strconv"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/logger"
)

func loadPlayerItemState(store character.ItemStore, cat *item.Catalog, ch character.Character) (stage.InventoryComponent, stage.EquipmentComponent, error) {
	inv := stage.NewInventory(stage.DefaultInventoryCapacity)
	eq := stage.NewEquipment()
	if store == nil {
		return inv, eq, nil
	}

	records, err := store.LoadCharacterItems(context.Background(), ch.ID)
	if err != nil {
		return inv, eq, err
	}

	for _, rec := range records {
		var instID item.ItemID
		if rec.InstanceID != "" {
			parsed, err := item.ParseItemID(rec.InstanceID)
			if err != nil || parsed.IsNil() {
				return inv, eq, fmt.Errorf("invalid persisted instance id %q: %w", rec.InstanceID, err)
			}
			instID = parsed
		}

		entry := stage.ItemEntry{
			DefinitionID: item.ItemDefinitionID(rec.DefinitionID),
			InstanceID:   instID,
			Quantity:     rec.Quantity,
		}

		switch rec.Container {
		case character.ContainerInventory:
			slotIdx, err := strconv.Atoi(rec.Slot)
			if err != nil {
				return inv, eq, fmt.Errorf("invalid persisted inventory slot %q: %w", rec.Slot, err)
			}
			if !entry.InstanceID.IsNil() && eq.HasInstance(entry.InstanceID) {
				return inv, eq, character.ErrDuplicateItemInstance
			}
			if err := inv.SetEntryAt(slotIdx, entry, cat); err != nil {
				return inv, eq, fmt.Errorf("load inventory slot %d: %w", slotIdx, err)
			}
		case character.ContainerEquipment:
			eqSlot := item.EquipmentSlot(rec.Slot)
			if !entry.InstanceID.IsNil() && inv.HasInstance(entry.InstanceID) {
				return inv, eq, character.ErrDuplicateItemInstance
			}
			if err := eq.SetEntry(eqSlot, entry, cat); err != nil {
				return inv, eq, fmt.Errorf("load equipment slot %q: %w", eqSlot, err)
			}
		default:
			return inv, eq, fmt.Errorf("unknown item container %q", rec.Container)
		}
	}

	return inv, eq, nil
}

func encodePlayerItemRecords(inv stage.InventoryComponent, eq stage.EquipmentComponent) []character.ItemRecord {
	var records []character.ItemRecord
	for i, entry := range inv.Slots {
		if entry.IsEmpty() {
			continue
		}
		records = append(records, character.ItemRecord{
			Container:    character.ContainerInventory,
			Slot:         strconv.Itoa(i),
			DefinitionID: string(entry.DefinitionID),
			InstanceID:   formatInstanceID(entry.InstanceID),
			Quantity:     entry.Quantity,
		})
	}
	for slot, entry := range eq.Slots {
		if entry.IsEmpty() {
			continue
		}
		records = append(records, character.ItemRecord{
			Container:    character.ContainerEquipment,
			Slot:         string(slot),
			DefinitionID: string(entry.DefinitionID),
			InstanceID:   formatInstanceID(entry.InstanceID),
			Quantity:     entry.Quantity,
		})
	}
	return records
}

func formatInstanceID(id item.ItemID) string {
	if id.IsNil() {
		return ""
	}
	return id.String()
}

func syncPlayerStateFromECS(s *stage.Stage, p *stage.Player) {
	if p == nil || s == nil || s.ECS == nil || p.EntityID == (ecs.EntityID{}) {
		return
	}
	if inv, ok := ecs.Get[stage.InventoryComponent](s.ECS, p.EntityID); ok {
		p.Inventory = inv.Clone()
	}
	if eq, ok := ecs.Get[stage.EquipmentComponent](s.ECS, p.EntityID); ok {
		p.Equipment = eq.Clone()
	}
	if disc, ok := ecs.Get[stage.DisciplinesComponent](s.ECS, p.EntityID); ok {
		p.Character.Disciplines = disc.Disciplines
	}
	if prog, ok := ecs.Get[stage.ProgressionComponent](s.ECS, p.EntityID); ok {
		p.Progression = prog.State.Clone()
	}
	if qc, ok := ecs.Get[stage.QuestComponent](s.ECS, p.EntityID); ok {
		p.Quests = qc.State.Clone()
	}
}

func (g *Game) syncAndPersistPlayerState(s *stage.Stage, p *stage.Player) error {
	if p == nil {
		return nil
	}
	syncPlayerStateFromECS(s, p)
	if g.stores.items == nil {
		return nil
	}
	records := encodePlayerItemRecords(p.Inventory, p.Equipment)
	return g.stores.items.SaveCharacterState(context.Background(), p.ID, records)
}

func (g *Game) bestEffortSavePlayer(s *stage.Stage, p *stage.Player) {
	if err := g.syncAndPersistPlayerState(s, p); err != nil && p != nil {
		g.logger.Error("Failed to persist character item state",
			logger.String("character_id", p.ID.String()),
			logger.Err(err),
		)
	}
}
