package game

import (
	"errors"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/google/uuid"
)

type router struct {
	bus             *events.Bus
	sessions        *sessionRegistry
	stages          map[stage.StageID]*stage.Stage
	tick            *uint64
	attack          *systems.Attack
	movement        *systems.Movement
	door            *systems.Door
	dialogue        *systems.Dialogue
	pickup          *systems.Pickup
	loot            *systems.Loot
	merchant        *systems.Merchant
	consumable      *systems.Consumable
	persistPlayer   func(s *stage.Stage, p *stage.Player) error
	onPlayerRemoved func(s *stage.Stage, departedID stage.EntityID, recipients []uuid.UUID)
	logger          *logger.Logger
}

func (r *router) handleStageLoaded(evt gameevents.StageLoadedRequested) {
	sess, ok := r.sessions.getBySession(evt.SessionID)
	if !ok || sess.player == nil || !sess.disconnectedAt.IsZero() {
		return
	}

	targetStageID := stage.StageID(evt.StageID)
	if sess.state != sessionStateStageLoading || sess.pendingStageID != targetStageID {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInvalidStageState, "Stage is not pending load.")
		return
	}

	s, ok := r.stages[targetStageID]
	if !ok {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionStageNotFound, "Target stage does not exist.")
		return
	}

	spawn := sess.pendingSpawn
	if spawn == "" {
		spawn = stage.DefaultSpawnPoint
	} else if _, exists := s.SpawnPoints[spawn]; !exists {
		spawn = stage.DefaultSpawnPoint
	}

	// Ensure the character cannot remain registered in any other stage.
	for _, other := range r.stages {
		if other.ID != s.ID {
			if prevPlayer, exists := other.Players[sess.player.ID]; exists {
				prevEntityID := prevPlayer.EntityID
				recipients := r.stageRecipients(other, sess.player.ID)
				other.RemovePlayer(sess.player.ID)
				if r.onPlayerRemoved != nil {
					r.onPlayerRemoved(other, prevEntityID, recipients)
				}
			}
		}
	}

	avatarID := s.AddPlayer(sess.player, spawn)
	sess.stageID = s.ID
	sess.state = sessionStateStageLoaded
	sess.pendingStageID = stage.StageID{}
	sess.pendingSpawn = ""

	r.bus.Publish(gameevents.StageSnapshotUpdated{
		Recipients:    []uuid.UUID{sess.sessionID},
		StageID:       uuid.UUID(s.ID),
		Tick:          *r.tick,
		Entities:      buildStageEntities(s),
		Initial:       true,
		LocalEntityID: uuid.UUID(avatarID),
	})
	publishPlayerResources(r.bus, s, sess, true, true)
	publishPlayerInventory(r.bus, s, sess)

	if others := r.stageRecipients(s, sess.player.ID); len(others) > 0 {
		r.bus.Publish(gameevents.PlayerJoinedStage{
			Recipients:  others,
			StageID:     uuid.UUID(s.ID),
			CharacterID: uuid.UUID(sess.player.ID),
			PlayerName:  sess.player.Name,
			Entity:      buildEntityView(s, avatarID),
		})
	}

	r.logger.Info("Player spawned in stage",
		logger.String("character_id", sess.player.ID.String()),
		logger.String("stage", s.Name),
		logger.Int("stage_players", s.PlayerCount()),
	)
}

func (r *router) handleChat(evt gameevents.ChatRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	recipients := r.stageRecipients(s, character.CharacterID{})
	if len(recipients) == 0 {
		return
	}

	r.bus.Publish(gameevents.ChatMessageBroadcast{
		Recipients:  recipients,
		StageID:     uuid.UUID(s.ID),
		CharacterID: uuid.UUID(sess.player.ID),
		PlayerName:  sess.player.Name,
		Text:        evt.Text,
	})
}

func (r *router) handleMove(evt gameevents.MoveRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	if err := r.movement.Move(s, sess.player.EntityID, evt.X, evt.Z); err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "player.move", err)
		return
	}
	if r.attack != nil {
		r.attack.Stop(s, sess.player.EntityID)
	}

	r.bus.Publish(gameevents.MoveResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Success:       true,
	})
}

func (r *router) handleDoorOpen(evt gameevents.DoorOpenRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	err := r.door.Open(s, sess.player.ID, sess.player.EntityID, evt.TargetID)
	if err != nil {
		var lockedErr *stage.DoorLockedError
		if errors.As(err, &lockedErr) {
			r.bus.Publish(gameevents.InteractionResolved{
				SessionID:     sess.sessionID,
				CorrelationID: evt.CorrelationID,
				Action:        gameevents.InteractionDoorOpen,
				TargetID:      evt.TargetID,
				Success:       false,
				Message:       lockedErr.Message,
			})
			return
		}
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionDoorOpen, err)
		return
	}

	r.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionDoorOpen,
		TargetID:      evt.TargetID,
		Success:       true,
	})
}

func (r *router) handleDoorClose(evt gameevents.DoorCloseRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	if err := r.door.Close(s, sess.player.ID, sess.player.EntityID, evt.TargetID); err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionDoorClose, err)
		return
	}

	r.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionDoorClose,
		TargetID:      evt.TargetID,
		Success:       true,
	})
}

func (r *router) handleNPCTalk(evt gameevents.NPCTalkRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	greeting, err := r.dialogue.Talk(s, sess.player.ID, sess.player.EntityID, evt.TargetID)
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionNPCTalk, err)
		return
	}

	r.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionNPCTalk,
		TargetID:      evt.TargetID,
		Success:       true,
		Message:       greeting,
	})
}

func (r *router) handleTargetAttack(evt gameevents.TargetAttackRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	err := r.attack.Attack(s, sess.player.EntityID, evt.TargetID)
	var msg string
	if err != nil {
		msg = err.Error()
	}

	r.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionTargetAttack,
		TargetID:      evt.TargetID,
		Success:       err == nil,
		Message:       msg,
	})
}

func (r *router) handleItemPickup(evt gameevents.ItemPickupRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	// Capture target item snapshot for atomic rollback if persistence fails.
	inv, hasInv := stage.Get[stage.InventoryComponent](s.ECS, sess.player.EntityID)
	var prevInv stage.InventoryComponent
	if hasInv {
		prevInv = inv.Clone()
	}
	prevIdent, hasIdent := stage.Get[stage.IdentityComponent](s.ECS, evt.TargetID)
	prevTr, hasTr := stage.Get[stage.Transform](s.ECS, evt.TargetID)
	prevItem, hasItem := stage.Get[stage.ItemComponent](s.ECS, evt.TargetID)
	prevInteract, hasInteract := stage.Get[stage.InteractableComponent](s.ECS, evt.TargetID)

	transferred, err := r.pickup.Pickup(s, sess.player.EntityID, evt.TargetID)
	if err != nil {
		if errors.Is(err, stage.ErrInventoryFull) {
			r.bus.Publish(gameevents.InteractionResolved{
				SessionID:     sess.sessionID,
				CorrelationID: evt.CorrelationID,
				Action:        gameevents.InteractionItemPickup,
				TargetID:      evt.TargetID,
				Success:       false,
				Message:       "Your inventory is full.",
			})
			return
		}
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionItemPickup, err)
		return
	}

	if r.persistPlayer != nil {
		if persistErr := r.persistPlayer(s, sess.player); persistErr != nil {
			if hasInv {
				stage.Set(s.ECS, sess.player.EntityID, prevInv)
				sess.player.Inventory = prevInv.Clone()
			}
			if hasIdent && hasTr && hasItem {
				s.SpawnEntity(evt.TargetID, prevIdent.Name, prevIdent.Kind, prevIdent.ArchetypeID, *prevTr)
				stage.Set(s.ECS, evt.TargetID, *prevItem)
				if hasInteract {
					stage.Set(s.ECS, evt.TargetID, *prevInteract)
				}
			}
			r.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionItemPickup, persistErr)
			return
		}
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

	r.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionItemPickup,
		TargetID:      evt.TargetID,
		Success:       true,
		Message:       msg,
	})
	publishPlayerInventory(r.bus, s, sess)
}

func (r *router) handleInventoryEquip(evt gameevents.InventoryEquipRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if stage.Has[stage.DeathComponent](s.ECS, sess.player.EntityID) {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionNotInteractable, "Cannot change equipment while dead.")
		return
	}
	inv, hasInv := stage.Get[stage.InventoryComponent](s.ECS, sess.player.EntityID)
	eq, hasEq := stage.Get[stage.EquipmentComponent](s.ECS, sess.player.EntityID)
	if !hasInv || !hasEq {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Inventory or equipment unavailable.")
		return
	}

	prevInv := inv.Clone()
	prevEq := eq.Clone()
	if _, _, err := stage.EquipFromSlot(inv, eq, s.ItemCatalog, evt.Slot); err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "inventory.equip", err)
		return
	}

	if r.persistPlayer != nil {
		if persistErr := r.persistPlayer(s, sess.player); persistErr != nil {
			*inv = prevInv
			*eq = prevEq
			sess.player.Inventory = prevInv.Clone()
			sess.player.Equipment = prevEq.Clone()
			r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "inventory.equip", persistErr)
			return
		}
	}

	if r.attack != nil {
		r.attack.RefreshActiveAttackStats(s, sess.player.EntityID)
	}
	publishPlayerInventory(r.bus, s, sess)
}

func (r *router) handleInventoryUnequip(evt gameevents.InventoryUnequipRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if stage.Has[stage.DeathComponent](s.ECS, sess.player.EntityID) {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionNotInteractable, "Cannot change equipment while dead.")
		return
	}
	inv, hasInv := stage.Get[stage.InventoryComponent](s.ECS, sess.player.EntityID)
	eq, hasEq := stage.Get[stage.EquipmentComponent](s.ECS, sess.player.EntityID)
	if !hasInv || !hasEq {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Inventory or equipment unavailable.")
		return
	}

	prevInv := inv.Clone()
	prevEq := eq.Clone()
	if _, _, err := stage.UnequipToInventory(inv, eq, s.ItemCatalog, item.EquipmentSlot(evt.Slot)); err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "inventory.unequip", err)
		return
	}

	if r.persistPlayer != nil {
		if persistErr := r.persistPlayer(s, sess.player); persistErr != nil {
			*inv = prevInv
			*eq = prevEq
			sess.player.Inventory = prevInv.Clone()
			sess.player.Equipment = prevEq.Clone()
			r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "inventory.unequip", persistErr)
			return
		}
	}

	if r.attack != nil {
		r.attack.RefreshActiveAttackStats(s, sess.player.EntityID)
	}
	publishPlayerInventory(r.bus, s, sess)
}

func (r *router) handleInventoryUse(evt gameevents.InventoryUseRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if r.consumable == nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Consumable system unavailable.")
		return
	}
	var persistFn func() error
	if r.persistPlayer != nil {
		persistFn = func() error {
			return r.persistPlayer(s, sess.player)
		}
	}
	res, err := r.consumable.Use(s, sess.player, evt.Slot, persistFn)
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "inventory.use", err)
		return
	}

	r.bus.Publish(gameevents.InventoryUseResolved{
		SessionID:       sess.sessionID,
		CorrelationID:   evt.CorrelationID,
		Slot:            evt.Slot,
		ItemID:          string(res.Definition.ID),
		HealthRestored:  res.HealthRestored,
		StaminaRestored: res.StaminaRestored,
		CooldownMs:      res.Cooldown.Milliseconds(),
	})
	publishPlayerInventory(r.bus, s, sess)
	if res.StaminaRestored > 0 {
		publishPlayerResources(r.bus, s, sess, true, true)
	}
}

func (r *router) handleInventoryDrop(evt gameevents.InventoryDropRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if r.loot == nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Loot system unavailable.")
		return
	}
	var persistFn func() error
	if r.persistPlayer != nil {
		persistFn = func() error {
			return r.persistPlayer(s, sess.player)
		}
	}
	res, err := r.loot.DropFromInventory(s, sess.player, evt.Slot, evt.Quantity, persistFn)
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "inventory.drop", err)
		return
	}

	r.bus.Publish(gameevents.InventoryDropResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Slot:          evt.Slot,
		ItemID:        string(res.Entry.DefinitionID),
		Quantity:      res.Entry.Quantity,
		BagID:         uuid.UUID(res.BagID),
	})
	publishPlayerInventory(r.bus, s, sess)
}

func (r *router) handleContainerOpen(evt gameevents.ContainerOpenRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if r.loot == nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Loot system unavailable.")
		return
	}
	name, items, err := r.loot.Open(s, sess.player.EntityID, evt.TargetID)
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionContainerOpen, err)
		return
	}

	r.publishContainerResolved(sess.sessionID, evt.CorrelationID, gameevents.ContainerActionOpen, s, evt.TargetID, name, items)
}

func (r *router) handleContainerTake(evt gameevents.ContainerTakeRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if r.loot == nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Loot system unavailable.")
		return
	}

	inv, _ := stage.Get[stage.InventoryComponent](s.ECS, sess.player.EntityID)
	lc, _ := stage.Get[stage.LootContainerComponent](s.ECS, evt.TargetID)
	prevIdent, hadIdent := stage.Get[stage.IdentityComponent](s.ECS, evt.TargetID)
	prevTr, hadTr := stage.Get[stage.Transform](s.ECS, evt.TargetID)
	prevInteract, hadInteract := stage.Get[stage.InteractableComponent](s.ECS, evt.TargetID)
	var prevInv stage.InventoryComponent
	if inv != nil {
		prevInv = inv.Clone()
	}
	var prevLC stage.LootContainerComponent
	containerName := "Loot Bag"
	if lc != nil {
		containerName = lc.Name
		prevLC = *lc
		prevLC.Items = append([]stage.ItemEntry(nil), lc.Items...)
	}

	if _, remaining, err := r.loot.Take(s, sess.player.EntityID, evt.TargetID, evt.Slot, evt.Quantity); err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "container.take", err)
		return
	} else {
		if r.persistPlayer != nil {
			if persistErr := r.persistPlayer(s, sess.player); persistErr != nil {
				if inv != nil {
					*inv = prevInv
					sess.player.Inventory = prevInv.Clone()
				}
				if !s.ECS.HasEntity(evt.TargetID) && hadIdent && hadTr {
					s.SpawnEntity(evt.TargetID, prevIdent.Name, prevIdent.Kind, prevIdent.ArchetypeID, *prevTr)
				}
				if lc != nil {
					stage.Set(s.ECS, evt.TargetID, prevLC)
				}
				if hadInteract {
					stage.Set(s.ECS, evt.TargetID, *prevInteract)
				}
				r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "container.take", persistErr)
				return
			}
		}

		publishPlayerInventory(r.bus, s, sess)
		r.publishContainerResolved(sess.sessionID, evt.CorrelationID, gameevents.ContainerActionTake, s, evt.TargetID, containerName, remaining)
	}
}

func (r *router) publishContainerResolved(sessionID uuid.UUID, correlationID string, action gameevents.ContainerAction, s *stage.Stage, targetID uuid.UUID, name string, entries []stage.ItemEntry) {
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
	r.bus.Publish(gameevents.ContainerResolved{
		SessionID:     sessionID,
		CorrelationID: correlationID,
		Action:        action,
		TargetID:      targetID,
		Name:          name,
		Items:         views,
	})
}

func (r *router) handleMerchantOpen(evt gameevents.MerchantOpenRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if r.merchant == nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Merchant system unavailable.")
		return
	}
	name, greeting, offers, err := r.merchant.Open(s, sess.player.EntityID, evt.TargetID)
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "merchant.open", err)
		return
	}
	r.publishMerchantResolved(sess.sessionID, evt.CorrelationID, gameevents.MerchantActionOpen, evt.TargetID, name, greeting, offers)
}

func (r *router) handleMerchantBuy(evt gameevents.MerchantBuyRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if r.merchant == nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Merchant system unavailable.")
		return
	}

	_, err := r.merchant.Buy(s, sess.player, evt.TargetID, item.ItemDefinitionID(evt.ItemID), evt.Quantity, func() error {
		if r.persistPlayer == nil {
			return nil
		}
		return r.persistPlayer(s, sess.player)
	})
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "merchant.buy", err)
		return
	}

	publishPlayerInventory(r.bus, s, sess)
	if name, greeting, offers, openErr := r.merchant.Open(s, sess.player.EntityID, evt.TargetID); openErr == nil {
		r.publishMerchantResolved(sess.sessionID, evt.CorrelationID, gameevents.MerchantActionBuy, evt.TargetID, name, greeting, offers)
	}
}

func (r *router) handleMerchantSell(evt gameevents.MerchantSellRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if r.merchant == nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Merchant system unavailable.")
		return
	}

	_, err := r.merchant.Sell(s, sess.player, evt.TargetID, evt.Slot, evt.Quantity, func() error {
		if r.persistPlayer == nil {
			return nil
		}
		return r.persistPlayer(s, sess.player)
	})
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "merchant.sell", err)
		return
	}

	publishPlayerInventory(r.bus, s, sess)
}

func (r *router) publishMerchantResolved(sessionID uuid.UUID, correlationID string, action gameevents.MerchantAction, targetID uuid.UUID, name, greeting string, offers []systems.MerchantOfferState) {
	views := make([]gameevents.MerchantOfferView, 0, len(offers))
	for _, o := range offers {
		summary := buildItemSummaryView(&item.Catalog{
			ItemDefinitions: map[item.ItemDefinitionID]item.ItemDefinition{o.Definition.ID: o.Definition},
		}, stage.ItemEntry{
			DefinitionID: o.Definition.ID,
			Quantity:     1,
		})
		views = append(views, gameevents.MerchantOfferView{
			Item:  summary,
			Price: o.Price,
			Stock: o.Stock,
		})
	}
	r.bus.Publish(gameevents.MerchantResolved{
		SessionID:     sessionID,
		CorrelationID: correlationID,
		Action:        action,
		TargetID:      targetID,
		Name:          name,
		Greeting:      greeting,
		Offers:        views,
	})
}

func (r *router) requireActiveStage(sessionID uuid.UUID, correlationID string) (*playerSession, *stage.Stage, bool) {
	sess, ok := r.sessions.getBySession(sessionID)
	if !ok || sess.player == nil || !sess.disconnectedAt.IsZero() {
		return nil, nil, false
	}
	if sess.state != sessionStateStageLoaded || sess.player.EntityID == uuid.Nil {
		r.reject(sess.sessionID, correlationID, gameevents.RejectionInvalidStageState, "Player has not finished loading into a stage.")
		return nil, nil, false
	}
	s, ok := r.stages[sess.stageID]
	if !ok {
		r.reject(sess.sessionID, correlationID, gameevents.RejectionStageNotFound, "Current stage not found.")
		return nil, nil, false
	}
	return sess, s, true
}

func (r *router) stageRecipients(s *stage.Stage, exclude character.CharacterID) []uuid.UUID {
	recipients := make([]uuid.UUID, 0, len(s.Players))
	for pid := range s.Players {
		if !exclude.IsNil() && pid == exclude {
			continue
		}
		if sess, ok := r.sessions.getByPlayer(pid); ok &&
			sess.disconnectedAt.IsZero() &&
			sess.state == sessionStateStageLoaded &&
			sess.stageID == s.ID {
			recipients = append(recipients, sess.sessionID)
		}
	}
	return recipients
}

func (r *router) reject(sessionID uuid.UUID, correlationID string, code gameevents.RejectionCode, message string) {
	r.bus.Publish(gameevents.ActionRejected{
		SessionID:     sessionID,
		CorrelationID: correlationID,
		Code:          code,
		Message:       message,
	})
}

func (r *router) rejectDomainErr(sessionID uuid.UUID, correlationID, action string, err error) {
	switch {
	case errors.Is(err, stage.ErrCannotMove):
		r.reject(sessionID, correlationID, gameevents.RejectionCannotMove, "Player entity cannot move.")
	case errors.Is(err, stage.ErrEntityNotFound):
		r.reject(sessionID, correlationID, gameevents.RejectionEntityNotFound, "Entity not found.")
	case errors.Is(err, stage.ErrNotInteractable):
		r.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, "Target is not interactable.")
	case errors.Is(err, stage.ErrOutOfRange):
		r.reject(sessionID, correlationID, gameevents.RejectionOutOfRange, "Target is out of range.")
	case errors.Is(err, stage.ErrInventoryFull):
		r.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, "Your inventory is full.")
	case errors.Is(err, stage.ErrNotEquippable), errors.Is(err, stage.ErrInvalidEquipmentSlot), errors.Is(err, stage.ErrEquipmentSlotEmpty):
		r.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, err.Error())
	case errors.Is(err, stage.ErrInvalidSlot), errors.Is(err, stage.ErrItemNotFound), errors.Is(err, stage.ErrInvalidQuantity), errors.Is(err, stage.ErrInsufficientQuantity):
		r.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, err.Error())
	case errors.Is(err, systems.ErrInsufficientGold):
		r.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, "Not enough gold.")
	case errors.Is(err, systems.ErrCannotSellCurrency):
		r.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, "Cannot sell currency.")
	case errors.Is(err, systems.ErrInsufficientStock):
		r.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, "Merchant is out of stock.")
	case errors.Is(err, systems.ErrOfferNotFound), errors.Is(err, systems.ErrNotMerchant):
		r.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, err.Error())
	case errors.Is(err, systems.ErrNotConsumable), errors.Is(err, systems.ErrActorDead):
		r.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, err.Error())
	case errors.Is(err, systems.ErrConsumableOnCooldown):
		r.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, "Consumable is on cooldown.")
	case errors.Is(err, systems.ErrResourceAlreadyFull):
		r.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, "Already at full health and stamina.")
	default:
		r.logger.Error("Unexpected error handling gameplay request", logger.String("action", action), logger.Err(err))
		r.reject(sessionID, correlationID, gameevents.RejectionInternal, "Request could not be processed.")
	}
}
