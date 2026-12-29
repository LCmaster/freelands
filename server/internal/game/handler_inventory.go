package game

import (
	"errors"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/combat"
	"github.com/LCmaster/freelands/server/internal/game/systems/items"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

type inventoryHandler struct {
	closeActiveDialogue func(sess *playerSession, reason string)
	ctx                 *routerContext
	pickup              *items.Pickup
	loot                *items.Loot
	consumable          *items.Consumable
	attack              *combat.Attack
	onHealAward         func(s *stage.Stage, p *stage.Player, restoredHealth int32)
	quests              *questHandler
}

func (h *inventoryHandler) handleItemPickup(evt gameevents.ItemPickupRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	h.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
	targetArchID := entityArchetypeID(s, evt.TargetID)
	transferred, undo, err := h.pickup.Pickup(s, sess.player.EntityID, evt.TargetID)
	if err != nil {
		if errors.Is(err, stage.ErrInventoryFull) {
			h.ctx.bus.Publish(gameevents.InteractionResolved{
				SessionID:     sess.sessionID,
				CorrelationID: evt.CorrelationID,
				Action:        gameevents.InteractionItemPickup,
				TargetID:      evt.TargetID,
				Success:       false,
				Message:       "Your inventory is full.",
			})
			return
		}
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionItemPickup, err)
		return
	}

	if persistErr := h.ctx.persistOrRollback(s, sess.player, undo); persistErr != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionItemPickup, persistErr)
		return
	}

	msg := "Picked up item."
	if s.ItemCatalog != nil {
		if def, ok := s.ItemCatalog.Get(transferred.DefinitionID); ok {
			if transferred.Quantity > 1 {
				msg = "Picked up " + def.Name
			} else {
				msg = "Picked up " + def.Name + "."
			}
		}
	}

	h.ctx.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionItemPickup,
		TargetID:      evt.TargetID,
		Success:       true,
		Message:       msg,
	})
	publishPlayerInventory(h.ctx.bus, s, sess)
	h.quests.notifyInventoryChanged(s, sess)
	h.quests.notifyInteractionResolved(s, sess, targetArchID)
}

func (h *inventoryHandler) handleInventoryEquip(evt gameevents.InventoryEquipRequested) {
	h.handleEquipmentChange(evt.SessionID, evt.CorrelationID, "inventory.equip", func(s *stage.Stage, inv *stage.InventoryComponent, eq *stage.EquipmentComponent) error {
		_, _, err := stage.EquipFromSlot(inv, eq, s.ItemCatalog, evt.Slot)
		return err
	})
}

func (h *inventoryHandler) handleInventoryUnequip(evt gameevents.InventoryUnequipRequested) {
	h.handleEquipmentChange(evt.SessionID, evt.CorrelationID, "inventory.unequip", func(s *stage.Stage, inv *stage.InventoryComponent, eq *stage.EquipmentComponent) error {
		_, _, err := stage.UnequipToInventory(inv, eq, s.ItemCatalog, item.EquipmentSlot(evt.Slot))
		return err
	})
}

func (h *inventoryHandler) handleEquipmentChange(
	sessionID uuid.UUID,
	correlationID, action string,
	mutate func(s *stage.Stage, inv *stage.InventoryComponent, eq *stage.EquipmentComponent) error,
) {
	sess, s, ok := h.ctx.requireActiveStage(sessionID, correlationID)
	if !ok {
		return
	}
	if ecs.Has[stage.DeathComponent](s.ECS, sess.player.EntityID) {
		h.ctx.reject(sess.sessionID, correlationID, gameevents.RejectionNotInteractable, "Cannot change equipment while dead.")
		return
	}
	inv, hasInv := ecs.Get[stage.InventoryComponent](s.ECS, sess.player.EntityID)
	eq, hasEq := ecs.Get[stage.EquipmentComponent](s.ECS, sess.player.EntityID)
	if !hasInv || !hasEq {
		h.ctx.reject(sess.sessionID, correlationID, gameevents.RejectionInternal, "Inventory or equipment unavailable.")
		return
	}

	prevInv := inv.Clone()
	prevEq := eq.Clone()
	if err := mutate(s, inv, eq); err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, correlationID, action, err)
		return
	}

	undo := func() {
		*inv = prevInv
		*eq = prevEq
	}
	if persistErr := h.ctx.persistOrRollback(s, sess.player, undo); persistErr != nil {
		h.ctx.rejectDomainErr(sess.sessionID, correlationID, action, persistErr)
		return
	}

	if h.attack != nil {
		h.attack.RefreshActiveAttackStats(s, sess.player.EntityID)
	}
	if progCmp, ok := ecs.Get[stage.ProgressionComponent](s.ECS, sess.player.EntityID); ok {
		weaponDisc := resolveEquippedWeaponDiscipline(s, sess.player.EntityID)
		progCmp.State.OnEquipmentChanged(h.ctx.progressionCatalog, weaponDisc)
		sess.player.Progression = progCmp.State.Clone()
	}
	publishPlayerInventory(h.ctx.bus, s, sess)
	publishPlayerProgression(h.ctx.bus, s, sess, h.ctx.progressionCatalog, false, h.ctx.unarmedNoviceBase, h.ctx.unarmedEliteBase)
	h.quests.notifyInventoryChanged(s, sess)
}

func (h *inventoryHandler) handleInventoryUse(evt gameevents.InventoryUseRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if h.consumable == nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Consumable system unavailable.")
		return
	}
	res, undo, err := h.consumable.Use(s, sess.player, evt.Slot)
	if err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "inventory.use", err)
		return
	}
	if persistErr := h.ctx.persistOrRollback(s, sess.player, undo); persistErr != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "inventory.use", persistErr)
		return
	}

	h.ctx.bus.Publish(gameevents.InventoryUseResolved{
		SessionID:       sess.sessionID,
		CorrelationID:   evt.CorrelationID,
		Slot:            evt.Slot,
		ItemID:          string(res.Definition.ID),
		HealthRestored:  res.HealthRestored,
		StaminaRestored: res.StaminaRestored,
		CooldownMs:      res.Cooldown.Milliseconds(),
	})
	publishPlayerInventory(h.ctx.bus, s, sess)
	h.quests.notifyInventoryChanged(s, sess)
	if res.StaminaRestored > 0 {
		publishPlayerResources(h.ctx.bus, s, sess, true, true)
	}
}

func (h *inventoryHandler) handleInventoryDrop(evt gameevents.InventoryDropRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if h.loot == nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Loot system unavailable.")
		return
	}
	res, undo, err := h.loot.DropFromInventory(s, sess.player, evt.Slot, evt.Quantity)
	if err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "inventory.drop", err)
		return
	}
	if persistErr := h.ctx.persistOrRollback(s, sess.player, undo); persistErr != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "inventory.drop", persistErr)
		return
	}

	h.ctx.bus.Publish(gameevents.InventoryDropResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Slot:          evt.Slot,
		ItemID:        string(res.Entry.DefinitionID),
		Quantity:      res.Entry.Quantity,
		BagID:         uuid.UUID(res.BagID),
	})
	publishPlayerInventory(h.ctx.bus, s, sess)
	h.quests.notifyInventoryChanged(s, sess)
}

func (h *inventoryHandler) handleContainerOpen(evt gameevents.ContainerOpenRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if h.loot == nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Loot system unavailable.")
		return
	}
	h.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
	name, items, err := h.loot.Open(s, sess.player.EntityID, evt.TargetID)
	if err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionContainerOpen, err)
		return
	}

	h.publishContainerResolved(sess.sessionID, evt.CorrelationID, gameevents.ContainerActionOpen, s, evt.TargetID, name, items)
	h.quests.notifyInteractionResolved(s, sess, entityArchetypeID(s, evt.TargetID))
}

func (h *inventoryHandler) handleContainerTake(evt gameevents.ContainerTakeRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if h.loot == nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Loot system unavailable.")
		return
	}

	containerName := "Loot Bag"
	if lc, hasLC := ecs.Get[stage.LootContainerComponent](s.ECS, evt.TargetID); hasLC && lc.Name != "" {
		containerName = lc.Name
	}

	_, remaining, undo, err := h.loot.Take(s, sess.player.EntityID, evt.TargetID, evt.Slot, evt.Quantity)
	if err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "container.take", err)
		return
	}
	if persistErr := h.ctx.persistOrRollback(s, sess.player, undo); persistErr != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "container.take", persistErr)
		return
	}

	publishPlayerInventory(h.ctx.bus, s, sess)
	h.quests.notifyInventoryChanged(s, sess)
	h.publishContainerResolved(sess.sessionID, evt.CorrelationID, gameevents.ContainerActionTake, s, evt.TargetID, containerName, remaining)
}

func (h *inventoryHandler) publishContainerResolved(sessionID uuid.UUID, correlationID string, action gameevents.ContainerAction, s *stage.Stage, targetID uuid.UUID, name string, entries []stage.ItemEntry) {
	views := make([]gameevents.InventorySlotView, 0, len(entries))
	for idx, entry := range entries {
		if entry.IsEmpty() {
			continue
		}
		views = append(views, gameevents.InventorySlotView{
			Slot: idx,
			Item: buildItemSummaryView(s.ItemCatalog, entry),
		})
	}
	h.ctx.bus.Publish(gameevents.ContainerResolved{
		SessionID:     sessionID,
		CorrelationID: correlationID,
		Action:        action,
		TargetID:      targetID,
		Name:          name,
		Items:         views,
	})
}
