package game

import (
	"context"
	"errors"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/dialogue"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/combat"
	"github.com/LCmaster/freelands/server/internal/game/systems/items"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/LCmaster/freelands/server/internal/game/systems/world"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/quest"
	"github.com/google/uuid"
)

type router struct {
	bus                *events.Bus
	sessions           *sessionRegistry
	stages             map[stage.StageID]*stage.Stage
	tick               *uint64
	attack             *combat.Attack
	movement           *world.Movement
	npcRoutine         *npc.NPCRoutine
	door               *world.Door
	dialogue           *npc.Dialogue
	pickup             *items.Pickup
	loot               *items.Loot
	merchant           *npc.Merchant
	consumable         *items.Consumable
	technique          *combat.Technique
	progressionCatalog *progression.Catalog
	progressionStore   character.ProgressionStore
	quest              *npc.Quest
	questCatalog       *quest.Catalog
	questStore         character.QuestStore
	unarmedNoviceBase  float64
	unarmedEliteBase   float64
	persistPlayer      func(s *stage.Stage, p *stage.Player) error
	onHealAward        func(s *stage.Stage, p *stage.Player, restoredHealth int32)
	onPlayerRemoved    func(s *stage.Stage, departedID ecs.EntityID, recipients []uuid.UUID)
	logger             *logger.Logger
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
	publishPlayerProgression(r.bus, s, sess, r.progressionCatalog, false, r.unarmedNoviceBase, r.unarmedEliteBase)
	r.syncAndPersistInventoryQuests(s, sess, false)
	publishPlayerQuests(r.bus, s, sess, r.questCatalog, s.ItemCatalog)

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

	if err := r.movement.Move(s, sess.player.EntityID, evt.X, evt.Z, evt.Y); err != nil {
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

	r.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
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
	r.notifyInteractionResolved(s, sess, entityArchetypeID(s, evt.TargetID))
}

func (r *router) handleDoorClose(evt gameevents.DoorCloseRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	r.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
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
	r.notifyInteractionResolved(s, sess, entityArchetypeID(s, evt.TargetID))
}

func (r *router) releaseDialogueLock(sess *playerSession, npcEntityIDStr string) {
	if r.npcRoutine == nil || sess == nil || sess.player == nil || npcEntityIDStr == "" {
		return
	}
	npcID, err := uuid.Parse(npcEntityIDStr)
	if err != nil || npcID == uuid.Nil {
		return
	}
	if s, ok := r.stages[sess.stageID]; ok && s != nil {
		r.npcRoutine.ReleaseDialogueLock(s, npcID, sess.player.EntityID)
	}
}

func (r *router) closeActiveDialogue(sess *playerSession, reason string) {
	if sess == nil || sess.activeDialogue == nil {
		return
	}
	dlgSessID := sess.activeDialogue.SessionID
	npcIDStr := sess.activeDialogue.NPCEntityID
	sess.activeDialogue = nil
	r.releaseDialogueLock(sess, npcIDStr)
	if sess.disconnectedAt.IsZero() && r.bus != nil {
		r.bus.Publish(gameevents.DialogueEnded{
			SessionID:         sess.sessionID,
			DialogueSessionID: dlgSessID,
			Reason:            reason,
		})
	}
}

func (r *router) publishDialogueState(sess *playerSession, view npc.DialogueView) {
	if sess == nil || !sess.disconnectedAt.IsZero() || r.bus == nil {
		return
	}
	responses := make([]gameevents.DialogueResponseOptionView, len(view.Responses))
	for i, resp := range view.Responses {
		responses[i] = gameevents.DialogueResponseOptionView{
			ID:   resp.ID,
			Text: resp.Text,
		}
	}
	r.bus.Publish(gameevents.DialogueStateUpdated{
		SessionID:         sess.sessionID,
		DialogueSessionID: view.SessionID,
		NPCID:             uuid.UUID(view.NPCEntityID),
		NPCName:           view.NPCName,
		NodeID:            view.NodeID,
		Text:              view.Text,
		Responses:         responses,
		IsTerminal:        view.IsTerminal,
	})
}

func (r *router) handleNPCTalk(evt gameevents.NPCTalkRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	active, view, err := r.dialogue.Start(s, sess.player.EntityID, evt.TargetID)
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionNPCTalk, err)
		return
	}
	r.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
	sess.activeDialogue = active
	if r.npcRoutine != nil {
		if active != nil {
			r.npcRoutine.AcquireDialogueLock(s, evt.TargetID, sess.player.EntityID)
		} else if view.IsTerminal {
			r.npcRoutine.RefreshTimedLock(s, evt.TargetID, sess.player.EntityID, npc.TerminalDialoguePauseDuration)
		}
	}

	r.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionNPCTalk,
		TargetID:      evt.TargetID,
		Success:       true,
	})
	r.publishDialogueState(sess, view)
	if view.IsTerminal {
		r.bus.Publish(gameevents.DialogueEnded{
			SessionID:         sess.sessionID,
			DialogueSessionID: view.SessionID,
			Reason:            npc.DialogueEndCompleted,
		})
	}
	r.notifyInteractionResolved(s, sess, entityArchetypeID(s, evt.TargetID))
}

func (r *router) refreshActiveDialogue(s *stage.Stage, sess *playerSession) {
	if r.dialogue == nil || sess == nil || sess.activeDialogue == nil {
		return
	}
	view, ok := r.dialogue.RefreshView(s, sess.player.EntityID, sess.activeDialogue)
	if !ok {
		return
	}
	r.publishDialogueState(sess, view)
	if view.IsTerminal {
		dlgID := sess.activeDialogue.SessionID
		npcIDStr := sess.activeDialogue.NPCEntityID
		sess.activeDialogue = nil
		r.releaseDialogueLock(sess, npcIDStr)
		if sess.disconnectedAt.IsZero() && r.bus != nil {
			r.bus.Publish(gameevents.DialogueEnded{
				SessionID:         sess.sessionID,
				DialogueSessionID: dlgID,
				Reason:            npc.DialogueEndCompleted,
			})
		}
	}
}

func (r *router) handleDialogueChoose(evt gameevents.DialogueChooseRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if r.dialogue == nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Dialogue system unavailable.")
		return
	}
	resp, err := r.dialogue.ValidateChoice(
		s,
		sess.player.EntityID,
		sess.activeDialogue,
		evt.DialogueSessionID,
		evt.NPCID,
		evt.NodeID,
		evt.ResponseID,
	)
	if err != nil {
		if sess.activeDialogue != nil && sess.activeDialogue.SessionID == evt.DialogueSessionID {
			if errors.Is(err, stage.ErrOutOfRange) {
				r.closeActiveDialogue(sess, npc.DialogueEndOutOfRange)
			} else if errors.Is(err, stage.ErrEntityNotFound) || errors.Is(err, stage.ErrNotInteractable) {
				r.closeActiveDialogue(sess, npc.DialogueEndInvalidTarget)
			}
		}
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "dialogue.choose", err)
		if errors.Is(err, npc.ErrDialogueResponseUnavailable) {
			r.refreshActiveDialogue(s, sess)
		}
		return
	}

	switch resp.Action {
	case dialogue.ActionQuestAccept:
		if r.quest == nil {
			r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Quest system unavailable.")
			return
		}
		if err := r.acceptQuestForSession(s, sess, quest.QuestID(resp.QuestID)); err != nil {
			r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "dialogue.choose", err)
			if errors.Is(err, quest.ErrQuestAlreadyActive) || errors.Is(err, quest.ErrQuestAlreadyCompleted) {
				r.refreshActiveDialogue(s, sess)
			}
			return
		}
	case dialogue.ActionQuestTurnIn:
		if r.quest == nil {
			r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Quest system unavailable.")
			return
		}
		// Derive the NPC target archetype ID strictly server-side from the validated dialogue NPC entity.
		npcArchID := entityArchetypeID(s, evt.NPCID)
		if err := r.completeQuestForSession(s, sess, quest.QuestID(resp.QuestID), npc.TurnInContext{TargetArchetypeID: npcArchID}); err != nil {
			r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "dialogue.choose", err)
			if errors.Is(err, quest.ErrObjectivesIncomplete) ||
				errors.Is(err, quest.ErrInsufficientDeliveryItems) ||
				errors.Is(err, quest.ErrQuestNotActive) ||
				errors.Is(err, quest.ErrQuestAlreadyCompleted) ||
				errors.Is(err, quest.ErrRewardAlreadyGranted) {
				r.refreshActiveDialogue(s, sess)
			}
			return
		}
	}

	res, err := r.dialogue.AdvanceChoice(s, sess.player.EntityID, sess.activeDialogue, evt.NPCID, resp)
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "dialogue.choose", err)
		return
	}

	prevSessionID := evt.DialogueSessionID
	prevNPCID := ""
	if sess.activeDialogue != nil {
		prevNPCID = sess.activeDialogue.NPCEntityID
	}
	sess.activeDialogue = res.NextSession
	if res.View != nil {
		r.publishDialogueState(sess, *res.View)
	}
	if res.EndedReason != "" || res.NextSession == nil {
		r.releaseDialogueLock(sess, prevNPCID)
	}
	if res.EndedReason != "" {
		r.bus.Publish(gameevents.DialogueEnded{
			SessionID:         sess.sessionID,
			DialogueSessionID: prevSessionID,
			Reason:            res.EndedReason,
		})
	}
	if res.Action == dialogue.ActionOpenMerchant {
		r.openMerchantForSession(sess, s, evt.CorrelationID, evt.NPCID)
	}
}

func (r *router) handleDialogueClose(evt gameevents.DialogueCloseRequested) {
	sess, _, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if sess.activeDialogue == nil {
		return
	}
	if sess.activeDialogue.SessionID != evt.DialogueSessionID {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInvalidStageState, npc.ErrDialogueSessionMismatch.Error())
		return
	}
	r.closeActiveDialogue(sess, npc.DialogueEndClosed)
}

func (r *router) handleTargetAttack(evt gameevents.TargetAttackRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	r.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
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

	r.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
	targetArchID := entityArchetypeID(s, evt.TargetID)
	transferred, undo, err := r.pickup.Pickup(s, sess.player.EntityID, evt.TargetID)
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

	if persistErr := r.persistOrRollback(s, sess.player, undo); persistErr != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionItemPickup, persistErr)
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

	r.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionItemPickup,
		TargetID:      evt.TargetID,
		Success:       true,
		Message:       msg,
	})
	publishPlayerInventory(r.bus, s, sess)
	r.notifyInventoryChanged(s, sess)
	r.notifyInteractionResolved(s, sess, targetArchID)
}

func (r *router) handleInventoryEquip(evt gameevents.InventoryEquipRequested) {
	r.handleEquipmentChange(evt.SessionID, evt.CorrelationID, "inventory.equip", func(s *stage.Stage, inv *stage.InventoryComponent, eq *stage.EquipmentComponent) error {
		_, _, err := stage.EquipFromSlot(inv, eq, s.ItemCatalog, evt.Slot)
		return err
	})
}

func (r *router) handleInventoryUnequip(evt gameevents.InventoryUnequipRequested) {
	r.handleEquipmentChange(evt.SessionID, evt.CorrelationID, "inventory.unequip", func(s *stage.Stage, inv *stage.InventoryComponent, eq *stage.EquipmentComponent) error {
		_, _, err := stage.UnequipToInventory(inv, eq, s.ItemCatalog, item.EquipmentSlot(evt.Slot))
		return err
	})
}

func (r *router) handleEquipmentChange(
	sessionID uuid.UUID,
	correlationID, action string,
	mutate func(s *stage.Stage, inv *stage.InventoryComponent, eq *stage.EquipmentComponent) error,
) {
	sess, s, ok := r.requireActiveStage(sessionID, correlationID)
	if !ok {
		return
	}
	if ecs.Has[stage.DeathComponent](s.ECS, sess.player.EntityID) {
		r.reject(sess.sessionID, correlationID, gameevents.RejectionNotInteractable, "Cannot change equipment while dead.")
		return
	}
	inv, hasInv := ecs.Get[stage.InventoryComponent](s.ECS, sess.player.EntityID)
	eq, hasEq := ecs.Get[stage.EquipmentComponent](s.ECS, sess.player.EntityID)
	if !hasInv || !hasEq {
		r.reject(sess.sessionID, correlationID, gameevents.RejectionInternal, "Inventory or equipment unavailable.")
		return
	}

	prevInv := inv.Clone()
	prevEq := eq.Clone()
	if err := mutate(s, inv, eq); err != nil {
		r.rejectDomainErr(sess.sessionID, correlationID, action, err)
		return
	}

	undo := func() {
		*inv = prevInv
		*eq = prevEq
	}
	if persistErr := r.persistOrRollback(s, sess.player, undo); persistErr != nil {
		r.rejectDomainErr(sess.sessionID, correlationID, action, persistErr)
		return
	}

	if r.attack != nil {
		r.attack.RefreshActiveAttackStats(s, sess.player.EntityID)
	}
	if progCmp, ok := ecs.Get[stage.ProgressionComponent](s.ECS, sess.player.EntityID); ok {
		weaponDisc := resolveEquippedWeaponDiscipline(s, sess.player.EntityID)
		progCmp.State.OnEquipmentChanged(r.progressionCatalog, weaponDisc)
		sess.player.Progression = progCmp.State.Clone()
	}
	publishPlayerInventory(r.bus, s, sess)
	publishPlayerProgression(r.bus, s, sess, r.progressionCatalog, false, r.unarmedNoviceBase, r.unarmedEliteBase)
	r.notifyInventoryChanged(s, sess)
}

func (r *router) handleContemplationOpen(evt gameevents.ContemplationOpenRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if ecs.Has[stage.DeathComponent](s.ECS, sess.player.EntityID) {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionNotInteractable, "Cannot contemplate while dead.")
		return
	}
	r.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
	if err := s.ResolveInteractable(sess.player.EntityID, evt.TargetID, stage.ActionContemplationOpen); err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionContemplationOpen, err)
		return
	}
	if !ecs.Has[stage.ContemplationComponent](s.ECS, evt.TargetID) {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionNotInteractable, "Target is not a Place of Contemplation.")
		return
	}
	r.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionContemplationOpen,
		TargetID:      evt.TargetID,
		Success:       true,
	})
	publishPlayerProgression(r.bus, s, sess, r.progressionCatalog, false, r.unarmedNoviceBase, r.unarmedEliteBase)
	r.notifyInteractionResolved(s, sess, entityArchetypeID(s, evt.TargetID))
}

func (r *router) handleTechniqueDiscover(evt gameevents.TechniqueDiscoverRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	discCmp, hasDisc := ecs.Get[stage.DisciplinesComponent](s.ECS, sess.player.EntityID)
	progCmp, hasProg := ecs.Get[stage.ProgressionComponent](s.ECS, sess.player.EntityID)
	if !hasDisc || !hasProg {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Progression state unavailable.")
		return
	}
	techID := progression.TechniqueID(evt.TechniqueID)
	if err := progression.CanDiscoverTechnique(r.progressionCatalog, techID, discCmp.Disciplines, progCmp.State.DiscoveredTechniques); err != nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionNotInteractable, err.Error())
		return
	}
	if r.progressionStore != nil {
		if err := r.progressionStore.AddDiscoveredTechnique(context.Background(), sess.player.ID, techID); err != nil {
			r.logger.Error("Failed to persist discovered technique", logger.String("character_id", sess.player.ID.String()), logger.Err(err))
			r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Failed to persist technique discovery.")
			return
		}
	}
	progCmp.State.DiscoveredTechniques[techID] = true
	sess.player.Progression = progCmp.State.Clone()

	r.bus.Publish(gameevents.TechniqueDiscoverResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		TechniqueID:   string(techID),
		Success:       true,
	})
	publishPlayerProgression(r.bus, s, sess, r.progressionCatalog, false, r.unarmedNoviceBase, r.unarmedEliteBase)
}

func (r *router) handleLoadoutUpdate(evt gameevents.LoadoutUpdateRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	discCmp, hasDisc := ecs.Get[stage.DisciplinesComponent](s.ECS, sess.player.EntityID)
	progCmp, hasProg := ecs.Get[stage.ProgressionComponent](s.ECS, sess.player.EntityID)
	if !hasDisc || !hasProg {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Progression state unavailable.")
		return
	}
	proposed := make([]progression.TechniqueID, len(evt.TechniqueIDs))
	for i, raw := range evt.TechniqueIDs {
		proposed[i] = progression.TechniqueID(raw)
	}
	atSpot := stage.IsAtPlaceOfContemplation(s, sess.player.EntityID)
	if err := progression.ValidateLoadout(r.progressionCatalog, proposed, discCmp.Disciplines, progCmp.State.DiscoveredTechniques, atSpot); err != nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionNotInteractable, err.Error())
		return
	}
	if r.progressionStore != nil {
		if err := r.progressionStore.SaveLoadout(context.Background(), sess.player.ID, proposed); err != nil {
			r.logger.Error("Failed to persist loadout update", logger.String("character_id", sess.player.ID.String()), logger.Err(err))
			r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Failed to persist loadout.")
			return
		}
	}
	progCmp.State.ApplyLoadout(proposed)
	sess.player.Progression = progCmp.State.Clone()
	if r.attack != nil {
		r.attack.RefreshActiveAttackStats(s, sess.player.EntityID)
	}

	out := make([]string, len(proposed))
	for i, id := range proposed {
		out[i] = string(id)
	}
	r.bus.Publish(gameevents.LoadoutUpdateResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Success:       true,
		Loadout:       out,
	})
	publishPlayerProgression(r.bus, s, sess, r.progressionCatalog, false, r.unarmedNoviceBase, r.unarmedEliteBase)
}

func (r *router) handleTechniqueToggle(evt gameevents.TechniqueToggleRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if r.technique == nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Technique system unavailable.")
		return
	}
	techID := progression.TechniqueID(evt.TechniqueID)
	res, err := r.technique.SetSustained(s, sess.player, r.progressionCatalog, techID, evt.Active)
	if err != nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionNotInteractable, err.Error())
		return
	}

	r.bus.Publish(gameevents.TechniqueToggleResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		TechniqueID:   string(res.TechniqueID),
		Active:        res.Active,
	})
	publishPlayerResources(r.bus, s, sess, true, false)
	publishPlayerProgression(r.bus, s, sess, r.progressionCatalog, false, r.unarmedNoviceBase, r.unarmedEliteBase)
}

func (r *router) handleTechniqueUse(evt gameevents.TechniqueUseRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if r.technique == nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Technique system unavailable.")
		return
	}
	techID := progression.TechniqueID(evt.TechniqueID)
	res, err := r.technique.Use(s, sess.player, r.progressionCatalog, techID)
	if err != nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionNotInteractable, err.Error())
		return
	}
	if res.RestoredHealth > 0 && r.onHealAward != nil {
		r.onHealAward(s, sess.player, res.RestoredHealth)
	}
	r.bus.Publish(gameevents.TechniqueUseResolved{
		SessionID:      sess.sessionID,
		CorrelationID:  evt.CorrelationID,
		TechniqueID:    string(res.TechniqueID),
		Queued:         res.Queued,
		Active:         res.Active,
		CooldownMs:     res.CooldownMs,
		RestoredHealth: res.RestoredHealth,
	})
	publishPlayerResources(r.bus, s, sess, true, false)
	publishPlayerProgression(r.bus, s, sess, r.progressionCatalog, false, r.unarmedNoviceBase, r.unarmedEliteBase)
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
	res, undo, err := r.consumable.Use(s, sess.player, evt.Slot)
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "inventory.use", err)
		return
	}
	if persistErr := r.persistOrRollback(s, sess.player, undo); persistErr != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "inventory.use", persistErr)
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
	r.notifyInventoryChanged(s, sess)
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
	res, undo, err := r.loot.DropFromInventory(s, sess.player, evt.Slot, evt.Quantity)
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "inventory.drop", err)
		return
	}
	if persistErr := r.persistOrRollback(s, sess.player, undo); persistErr != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "inventory.drop", persistErr)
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
	r.notifyInventoryChanged(s, sess)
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
	r.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
	name, items, err := r.loot.Open(s, sess.player.EntityID, evt.TargetID)
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionContainerOpen, err)
		return
	}

	r.publishContainerResolved(sess.sessionID, evt.CorrelationID, gameevents.ContainerActionOpen, s, evt.TargetID, name, items)
	r.notifyInteractionResolved(s, sess, entityArchetypeID(s, evt.TargetID))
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

	containerName := "Loot Bag"
	if lc, hasLC := ecs.Get[stage.LootContainerComponent](s.ECS, evt.TargetID); hasLC && lc.Name != "" {
		containerName = lc.Name
	}

	_, remaining, undo, err := r.loot.Take(s, sess.player.EntityID, evt.TargetID, evt.Slot, evt.Quantity)
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "container.take", err)
		return
	}
	if persistErr := r.persistOrRollback(s, sess.player, undo); persistErr != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "container.take", persistErr)
		return
	}

	publishPlayerInventory(r.bus, s, sess)
	r.notifyInventoryChanged(s, sess)
	r.publishContainerResolved(sess.sessionID, evt.CorrelationID, gameevents.ContainerActionTake, s, evt.TargetID, containerName, remaining)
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

func (r *router) openMerchantForSession(sess *playerSession, s *stage.Stage, correlationID string, targetID ecs.EntityID) {
	if r.merchant == nil {
		r.reject(sess.sessionID, correlationID, gameevents.RejectionInternal, "Merchant system unavailable.")
		return
	}
	name, greeting, offers, err := r.merchant.Open(s, sess.player.EntityID, targetID)
	if err != nil {
		r.rejectDomainErr(sess.sessionID, correlationID, "merchant.open", err)
		return
	}
	if r.npcRoutine != nil {
		r.npcRoutine.RefreshTimedLock(s, targetID, sess.player.EntityID, npc.MerchantPauseDuration)
	}
	r.publishMerchantResolved(sess.sessionID, correlationID, gameevents.MerchantActionOpen, targetID, name, greeting, offers)
	r.notifyInteractionResolved(s, sess, entityArchetypeID(s, targetID))
}

func (r *router) handleMerchantOpen(evt gameevents.MerchantOpenRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	r.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
	r.openMerchantForSession(sess, s, evt.CorrelationID, evt.TargetID)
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

	_, undo, err := r.merchant.Buy(s, sess.player, evt.TargetID, item.ItemDefinitionID(evt.ItemID), evt.Quantity)
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "merchant.buy", err)
		return
	}
	if persistErr := r.persistOrRollback(s, sess.player, undo); persistErr != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "merchant.buy", persistErr)
		return
	}

	publishPlayerInventory(r.bus, s, sess)
	r.notifyInventoryChanged(s, sess)
	if r.npcRoutine != nil {
		r.npcRoutine.RefreshTimedLock(s, evt.TargetID, sess.player.EntityID, npc.MerchantPauseDuration)
	}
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

	_, undo, err := r.merchant.Sell(s, sess.player, evt.TargetID, evt.Slot, evt.Quantity)
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "merchant.sell", err)
		return
	}
	if persistErr := r.persistOrRollback(s, sess.player, undo); persistErr != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "merchant.sell", persistErr)
		return
	}

	publishPlayerInventory(r.bus, s, sess)
	r.notifyInventoryChanged(s, sess)
	if r.npcRoutine != nil {
		r.npcRoutine.RefreshTimedLock(s, evt.TargetID, sess.player.EntityID, npc.MerchantPauseDuration)
	}
}

func entityArchetypeID(s *stage.Stage, entityID ecs.EntityID) string {
	if s == nil || s.ECS == nil || entityID == (ecs.EntityID{}) {
		return ""
	}
	if ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, entityID); ok {
		return ident.ArchetypeID
	}
	return ""
}

func (r *router) syncAndPersistInventoryQuests(s *stage.Stage, sess *playerSession, publish bool) {
	if r.quest == nil || sess == nil || sess.player == nil {
		return
	}
	updated := r.quest.SyncInventoryObjectives(s, sess.player, time.Now().UTC())
	if len(updated) == 0 {
		return
	}
	for _, nextProg := range updated {
		if r.questStore != nil {
			if err := r.questStore.SaveCharacterQuest(context.Background(), sess.player.ID, toQuestRecord(nextProg)); err != nil {
				r.logger.Error("Failed to persist quest inventory progress",
					logger.String("character_id", sess.player.ID.String()),
					logger.String("quest_id", string(nextProg.QuestID)),
					logger.Err(err),
				)
				continue
			}
		}
		r.quest.CommitProgress(s, sess.player, nextProg)
		if publish {
			publishQuestUpdated(r.bus, s, sess, r.questCatalog, s.ItemCatalog, nextProg.QuestID)
		}
	}
}

// notifyInventoryChanged is the typed internal notification invoked after every
// successful carried-inventory mutation so collect/deliver objectives stay in sync.
func (r *router) notifyInventoryChanged(s *stage.Stage, sess *playerSession) {
	r.syncAndPersistInventoryQuests(s, sess, true)
}

// notifyInteractionResolved is the typed internal notification invoked after every
// successful authoritative world interaction so interact objectives advance cleanly.
func (r *router) notifyInteractionResolved(s *stage.Stage, sess *playerSession, targetArchetypeID string) {
	if r.quest == nil || sess == nil || sess.player == nil || targetArchetypeID == "" {
		return
	}
	updated := r.quest.OnEntityInteracted(s, sess.player, targetArchetypeID, time.Now().UTC())
	if len(updated) == 0 {
		return
	}
	for _, nextProg := range updated {
		if r.questStore != nil {
			if err := r.questStore.SaveCharacterQuest(context.Background(), sess.player.ID, toQuestRecord(nextProg)); err != nil {
				r.logger.Error("Failed to persist quest interaction progress",
					logger.String("character_id", sess.player.ID.String()),
					logger.String("quest_id", string(nextProg.QuestID)),
					logger.Err(err),
				)
				continue
			}
		}
		r.quest.CommitProgress(s, sess.player, nextProg)
		publishQuestUpdated(r.bus, s, sess, r.questCatalog, s.ItemCatalog, nextProg.QuestID)
	}
}

func (r *router) acceptQuestForSession(s *stage.Stage, sess *playerSession, qid quest.QuestID) error {
	prog, err := r.quest.Accept(s, sess.player, qid, time.Now().UTC())
	if err != nil {
		return err
	}
	if r.questStore != nil {
		if err := r.questStore.SaveCharacterQuest(context.Background(), sess.player.ID, toQuestRecord(prog)); err != nil {
			return err
		}
	}
	r.quest.CommitProgress(s, sess.player, prog)
	publishQuestUpdated(r.bus, s, sess, r.questCatalog, s.ItemCatalog, qid)
	return nil
}

func (r *router) completeQuestForSession(s *stage.Stage, sess *playerSession, qid quest.QuestID, turnInCtx npc.TurnInContext) error {
	plan, err := r.quest.PrepareTurnIn(s, sess.player, qid, turnInCtx, time.Now().UTC())
	if err != nil {
		return err
	}
	if r.questStore != nil {
		itemRecords := encodePlayerItemRecords(plan.NextInventory, plan.Equipment)
		if err := r.questStore.CompleteQuestTurnIn(context.Background(), sess.player.ID, toQuestRecord(plan.NextProgress), itemRecords); err != nil {
			return err
		}
	}
	r.quest.ApplyTurnIn(s, sess.player, plan)
	publishPlayerInventory(r.bus, s, sess)
	if def, ok := r.questCatalog.Get(qid); ok {
		r.bus.Publish(gameevents.QuestCompleted{
			SessionID: sess.sessionID,
			Quest:     buildQuestEntryView(def, plan.NextProgress, s.ItemCatalog, plan.NextInventory),
		})
	}
	r.notifyInventoryChanged(s, sess)
	return nil
}

func (r *router) handleQuestAccept(evt gameevents.QuestAcceptRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if r.quest == nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Quest system unavailable.")
		return
	}
	if err := r.acceptQuestForSession(s, sess, quest.QuestID(evt.QuestID)); err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "quest.accept", err)
	}
}

func (r *router) handleQuestAbandon(evt gameevents.QuestAbandonRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if r.quest == nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Quest system unavailable.")
		return
	}
	qid := quest.QuestID(evt.QuestID)
	prog, err := r.quest.Abandon(s, sess.player, qid, time.Now().UTC())
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "quest.abandon", err)
		return
	}
	if r.questStore != nil {
		if err := r.questStore.SaveCharacterQuest(context.Background(), sess.player.ID, toQuestRecord(prog)); err != nil {
			r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "quest.abandon", err)
			return
		}
	}
	r.quest.CommitProgress(s, sess.player, prog)
	if def, ok := r.questCatalog.Get(qid); ok {
		inv := currentPlayerInventory(s, sess.player)
		r.bus.Publish(gameevents.QuestAbandoned{
			SessionID: sess.sessionID,
			QuestID:   string(qid),
			Quest:     buildQuestEntryView(def, prog, s.ItemCatalog, inv),
		})
	}
}

func (r *router) handleQuestComplete(evt gameevents.QuestCompleteRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if r.quest == nil {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Quest system unavailable.")
		return
	}
	if err := r.completeQuestForSession(s, sess, quest.QuestID(evt.QuestID), npc.TurnInContext{}); err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "quest.complete", err)
	}
}

func (r *router) persistOrRollback(s *stage.Stage, p *stage.Player, undo func()) error {
	if r.persistPlayer == nil {
		return nil
	}
	if err := r.persistPlayer(s, p); err != nil {
		if undo != nil {
			undo()
		}
		syncPlayerStateFromECS(s, p)
		return err
	}
	return nil
}

func (r *router) publishMerchantResolved(sessionID uuid.UUID, correlationID string, action gameevents.MerchantAction, targetID uuid.UUID, name, greeting string, offers []npc.MerchantOfferState) {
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
	case errors.Is(err, npc.ErrInsufficientGold):
		r.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, "Not enough gold.")
	case errors.Is(err, npc.ErrCannotSellCurrency):
		r.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, "Cannot sell currency.")
	case errors.Is(err, npc.ErrInsufficientStock):
		r.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, "Merchant is out of stock.")
	case errors.Is(err, npc.ErrOfferNotFound), errors.Is(err, npc.ErrNotMerchant):
		r.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, err.Error())
	case errors.Is(err, items.ErrNotConsumable), errors.Is(err, items.ErrActorDead):
		r.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, err.Error())
	case errors.Is(err, items.ErrConsumableOnCooldown):
		r.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, "Consumable is on cooldown.")
	case errors.Is(err, items.ErrResourceAlreadyFull):
		r.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, "Already at full health and stamina.")
	case errors.Is(err, npc.ErrNoActiveDialogue), errors.Is(err, npc.ErrDialogueSessionMismatch):
		r.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, err.Error())
	case errors.Is(err, npc.ErrDialogueResponseUnavailable):
		r.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, err.Error())
	case errors.Is(err, quest.ErrQuestNotFound):
		r.reject(sessionID, correlationID, gameevents.RejectionEntityNotFound, err.Error())
	case errors.Is(err, quest.ErrQuestAlreadyActive),
		errors.Is(err, quest.ErrQuestAlreadyCompleted),
		errors.Is(err, quest.ErrQuestNotActive),
		errors.Is(err, quest.ErrObjectivesIncomplete),
		errors.Is(err, quest.ErrRewardAlreadyGranted),
		errors.Is(err, quest.ErrInsufficientDeliveryItems),
		errors.Is(err, quest.ErrInsufficientInventorySpace),
		errors.Is(err, quest.ErrTurnInTargetRequired):
		r.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, err.Error())
	default:
		r.logger.Error("Unexpected error handling gameplay request", logger.String("action", action), logger.Err(err))
		r.reject(sessionID, correlationID, gameevents.RejectionInternal, "Request could not be processed.")
	}
}
