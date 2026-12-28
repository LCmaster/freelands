package network

import (
	"errors"

	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
	ws "github.com/coder/websocket"
	"github.com/google/uuid"
)

type gameAdapter struct {
	hub    *hub
	bus    *events.Bus
	logger *logger.Logger
}

func newGameAdapter(h *hub, bus *events.Bus, log *logger.Logger) *gameAdapter {
	if log == nil {
		log = logger.Nop()
	}
	return &gameAdapter{
		hub:    h,
		bus:    bus,
		logger: log,
	}
}

func (a *gameAdapter) sendEvent(sessionID netevents.SessionID, action protocol.Action, payload any, reliable bool) {
	msg, err := protocol.NewEvent(action, payload)
	if err != nil {
		a.logger.Error("Failed to encode outbound event", logger.String("action", action.String()), logger.Err(err))
		return
	}
	if reliable {
		a.hub.Send(sessionID, msg)
	} else {
		a.hub.SendSnapshot(sessionID, msg)
	}
}

func (a *gameAdapter) broadcastEvent(recipients []netevents.SessionID, action protocol.Action, payload any, reliable bool) {
	if len(recipients) == 0 {
		return
	}
	msg, err := protocol.NewEvent(action, payload)
	if err != nil {
		a.logger.Error("Failed to encode broadcast event", logger.String("action", action.String()), logger.Err(err))
		return
	}
	for _, sid := range recipients {
		if reliable {
			a.hub.Send(sid, msg)
		} else {
			a.hub.SendSnapshot(sid, msg)
		}
	}
}

func (a *gameAdapter) sendResponse(sessionID netevents.SessionID, reqID string, action protocol.Action, payload any) {
	msg, err := protocol.NewResponse(action, reqID, payload)
	if err != nil {
		a.logger.Error("Failed to encode response", logger.String("action", action.String()), logger.Err(err))
		return
	}
	a.hub.Send(sessionID, msg)
}

func (a *gameAdapter) parseUUIDField(sessionID netevents.SessionID, reqID, raw, field string) (uuid.UUID, bool) {
	id, err := uuid.Parse(raw)
	if err != nil {
		a.hub.Send(sessionID, protocol.NewError(reqID, protocol.ErrInvalidPayload, field+" must be a valid UUID."))
		return uuid.Nil, false
	}
	return id, true
}

func (a *gameAdapter) subscribe() []func() {
	if a.bus == nil {
		return nil
	}
	return []func(){
		events.On(a.bus, func(evt gameevents.StageLoadAssigned) {
			payload := protocol.LoadStagePayload{
				StageID:     evt.StageID.String(),
				StageName:   evt.StageName,
				StageSlug:   evt.StageSlug,
				VisualAsset: evt.VisualAsset,
			}
			if evt.Bounds != nil {
				payload.Bounds = &protocol.StageBoundsPayload{
					MinX: evt.Bounds.MinX,
					MaxX: evt.Bounds.MaxX,
					MinZ: evt.Bounds.MinZ,
					MaxZ: evt.Bounds.MaxZ,
				}
			}
			a.sendEvent(evt.SessionID, protocol.ActionStageLoad, payload, true)
		}),
		events.On(a.bus, func(evt gameevents.StageSnapshotUpdated) {
			payload := protocol.StageSnapshotPayload{
				StageID:  evt.StageID.String(),
				Tick:     evt.Tick,
				Entities: a.encodeEntityViews(evt.Entities),
			}
			if evt.LocalEntityID != uuid.Nil {
				payload.LocalEntityID = evt.LocalEntityID.String()
			}
			a.broadcastEvent(evt.Recipients, protocol.ActionSnapshot, payload, evt.Initial)
		}),
		events.On(a.bus, func(evt gameevents.PlayerResourcesUpdated) {
			payload := protocol.PlayerResourcesPayload{
				StageID:  evt.StageID.String(),
				EntityID: evt.EntityID.String(),
			}
			if evt.Stamina != nil {
				payload.Stamina = &protocol.ResourceSnapshot{
					Current: evt.Stamina.Current,
					Maximum: evt.Stamina.Maximum,
				}
			}
			if evt.Focus != nil {
				payload.Focus = &protocol.ResourceSnapshot{
					Current: evt.Focus.Current,
					Maximum: evt.Focus.Maximum,
				}
			}
			a.sendEvent(evt.SessionID, protocol.ActionPlayerResources, payload, evt.Reliable)
		}),
		events.On(a.bus, func(evt gameevents.PlayerJoinedStage) {
			a.broadcastEvent(evt.Recipients, protocol.ActionPlayerJoined, protocol.PlayerJoinedPayload{
				StageID:     evt.StageID.String(),
				CharacterID: evt.CharacterID.String(),
				PlayerName:  evt.PlayerName,
				Entity:      a.encodeEntityView(evt.Entity),
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.PlayerLeftStage) {
			var entityIDStr string
			if evt.EntityID != uuid.Nil {
				entityIDStr = evt.EntityID.String()
			}
			a.broadcastEvent(evt.Recipients, protocol.ActionPlayerLeft, protocol.PlayerLeftPayload{
				StageID:     evt.StageID.String(),
				CharacterID: evt.CharacterID.String(),
				EntityID:    entityIDStr,
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.ChatMessageBroadcast) {
			a.broadcastEvent(evt.Recipients, protocol.ActionChatMessage, protocol.ChatEventPayload{
				StageID:     evt.StageID.String(),
				CharacterID: evt.CharacterID.String(),
				PlayerName:  evt.PlayerName,
				Text:        evt.Text,
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.MoveResolved) {
			a.sendResponse(evt.SessionID, evt.CorrelationID, protocol.ActionPlayerMove, protocol.MoveResponsePayload{
				Success: evt.Success,
			})
		}),
		events.On(a.bus, func(evt gameevents.InteractionResolved) {
			action, ok := mapInteractionAction(evt.Action)
			if !ok {
				a.logger.Error("Unsupported interaction action in InteractionResolved",
					logger.Int("action_code", int(evt.Action)),
					logger.String("session_id", evt.SessionID.String()),
					logger.String("correlation_id", evt.CorrelationID),
				)
				if evt.CorrelationID != "" {
					a.hub.Send(evt.SessionID, protocol.NewError(evt.CorrelationID, protocol.ErrInternal, "Interaction response could not be encoded."))
				}
				return
			}
			a.sendResponse(evt.SessionID, evt.CorrelationID, action, protocol.InteractResponsePayload{
				TargetID: evt.TargetID.String(),
				Success:  evt.Success,
				Message:  evt.Message,
			})
		}),
		events.On(a.bus, func(evt gameevents.DialogueStateUpdated) {
			responses := make([]protocol.DialogueResponseOptionSnapshot, len(evt.Responses))
			for i, r := range evt.Responses {
				responses[i] = protocol.DialogueResponseOptionSnapshot{
					ID:   r.ID,
					Text: r.Text,
				}
			}
			a.sendEvent(evt.SessionID, protocol.ActionDialogueState, protocol.DialogueStatePayload{
				SessionID:  evt.DialogueSessionID,
				NPCID:      evt.NPCID.String(),
				NPCName:    evt.NPCName,
				NodeID:     evt.NodeID,
				Text:       evt.Text,
				Responses:  responses,
				IsTerminal: evt.IsTerminal,
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.DialogueEnded) {
			a.sendEvent(evt.SessionID, protocol.ActionDialogueEnded, protocol.DialogueEndedPayload{
				SessionID: evt.DialogueSessionID,
				Reason:    evt.Reason,
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.QuestStateUpdated) {
			entries := make([]protocol.QuestEntrySnapshot, 0, len(evt.Quests))
			for _, q := range evt.Quests {
				entries = append(entries, encodeQuestEntry(q))
			}
			a.sendEvent(evt.SessionID, protocol.ActionQuestState, protocol.QuestStatePayload{
				Quests: entries,
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.QuestUpdated) {
			a.sendEvent(evt.SessionID, protocol.ActionQuestUpdated, protocol.QuestUpdatedPayload{
				Quest: encodeQuestEntry(evt.Quest),
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.QuestCompleted) {
			a.sendEvent(evt.SessionID, protocol.ActionQuestCompleted, protocol.QuestCompletedPayload{
				Quest: encodeQuestEntry(evt.Quest),
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.QuestAbandoned) {
			a.sendEvent(evt.SessionID, protocol.ActionQuestAbandoned, protocol.QuestAbandonedPayload{
				QuestID: evt.QuestID,
				Quest:   encodeQuestEntry(evt.Quest),
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.ActionRejected) {
			a.hub.Send(evt.SessionID, protocol.NewError(evt.CorrelationID, mapRejectionCode(evt.Code), evt.Message))
		}),
		events.On(a.bus, func(evt gameevents.SessionRejected) {
			a.hub.RejectSession(
				evt.SessionID,
				ws.StatusInternalError,
				evt.Message,
				protocol.NewError("", mapRejectionCode(evt.Code), evt.Message),
			)
		}),
		events.On(a.bus, func(evt gameevents.EntityDied) {
			payload := protocol.EntityDiedPayload{
				StageID:  evt.StageID.String(),
				EntityID: evt.EntityID.String(),
			}
			if evt.KillerID != uuid.Nil {
				payload.KillerID = evt.KillerID.String()
			}
			a.broadcastEvent(evt.Recipients, protocol.ActionEntityDied, payload, true)
		}),
		events.On(a.bus, func(evt gameevents.PlayerRespawned) {
			a.broadcastEvent(evt.Recipients, protocol.ActionPlayerRespawned, protocol.PlayerRespawnedPayload{
				StageID:     evt.StageID.String(),
				CharacterID: evt.CharacterID.String(),
				EntityID:    evt.EntityID.String(),
				Position: protocol.Vec3Payload{
					X: evt.Position.X,
					Y: evt.Position.Y,
					Z: evt.Position.Z,
				},
				Rotation: protocol.QuatPayload{
					X: evt.Rotation.X,
					Y: evt.Rotation.Y,
					Z: evt.Rotation.Z,
					W: evt.Rotation.W,
				},
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.AttackStarted) {
			a.broadcastEvent(evt.Recipients, protocol.ActionAttackStarted, protocol.AttackStartedPayload{
				StageID:    evt.StageID.String(),
				AttackerID: evt.AttackerID.String(),
				TargetID:   evt.TargetID.String(),
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.AttackExecuted) {
			a.broadcastEvent(evt.Recipients, protocol.ActionAttackExecuted, protocol.AttackExecutedPayload{
				StageID:    evt.StageID.String(),
				AttackerID: evt.AttackerID.String(),
				TargetID:   evt.TargetID.String(),
				Damage:     evt.Damage,
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.AttackStopped) {
			a.broadcastEvent(evt.Recipients, protocol.ActionAttackStopped, protocol.AttackStoppedPayload{
				StageID:    evt.StageID.String(),
				AttackerID: evt.AttackerID.String(),
				TargetID:   evt.TargetID.String(),
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.PlayerInventoryUpdated) {
			slots := make([]protocol.InventorySlotSnapshot, 0, len(evt.Slots))
			for _, s := range evt.Slots {
				slots = append(slots, protocol.InventorySlotSnapshot{
					Slot: s.Slot,
					Item: encodeItemSummary(s.Item),
				})
			}
			eq := make(map[string]protocol.ItemSummarySnapshot, len(evt.Equipment))
			for slot, it := range evt.Equipment {
				eq[slot] = encodeItemSummary(it)
			}
			a.sendEvent(evt.SessionID, protocol.ActionPlayerInventory, protocol.PlayerInventoryPayload{
				StageID:   evt.StageID.String(),
				EntityID:  evt.EntityID.String(),
				Capacity:  evt.Capacity,
				Slots:     slots,
				Equipment: eq,
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.ContainerResolved) {
			action, ok := mapContainerAction(evt.Action)
			if !ok {
				a.logger.Warn("Ignoring unsupported container action",
					logger.String("action", evt.Action.String()),
					logger.String("correlation_id", evt.CorrelationID),
				)
				if evt.CorrelationID != "" {
					a.hub.Send(evt.SessionID, protocol.NewError(evt.CorrelationID, protocol.ErrInternal, "Container response could not be encoded."))
				}
				return
			}
			items := make([]protocol.InventorySlotSnapshot, 0, len(evt.Items))
			for _, it := range evt.Items {
				items = append(items, protocol.InventorySlotSnapshot{
					Slot: it.Slot,
					Item: encodeItemSummary(it.Item),
				})
			}
			a.sendResponse(evt.SessionID, evt.CorrelationID, action, protocol.ContainerResponsePayload{
				TargetID: evt.TargetID.String(),
				Name:     evt.Name,
				Items:    items,
			})
		}),
		events.On(a.bus, func(evt gameevents.InventoryUseResolved) {
			a.sendResponse(evt.SessionID, evt.CorrelationID, protocol.ActionInventoryUse, protocol.InventoryUseResponsePayload{
				Slot:            evt.Slot,
				ItemID:          evt.ItemID,
				HealthRestored:  evt.HealthRestored,
				StaminaRestored: evt.StaminaRestored,
				CooldownMs:      evt.CooldownMs,
			})
		}),
		events.On(a.bus, func(evt gameevents.TechniqueDiscoverResolved) {
			a.sendResponse(evt.SessionID, evt.CorrelationID, protocol.ActionTechniqueDiscover, protocol.TechniqueDiscoverResponsePayload{
				TechniqueID: evt.TechniqueID,
				Success:     evt.Success,
			})
		}),
		events.On(a.bus, func(evt gameevents.LoadoutUpdateResolved) {
			a.sendResponse(evt.SessionID, evt.CorrelationID, protocol.ActionLoadoutUpdate, protocol.LoadoutUpdateResponsePayload{
				Success: evt.Success,
				Loadout: evt.Loadout,
			})
		}),
		events.On(a.bus, func(evt gameevents.TechniqueToggleResolved) {
			a.sendResponse(evt.SessionID, evt.CorrelationID, protocol.ActionTechniqueToggle, protocol.TechniqueToggleResponsePayload{
				TechniqueID: evt.TechniqueID,
				Active:      evt.Active,
			})
		}),
		events.On(a.bus, func(evt gameevents.TechniqueUseResolved) {
			a.sendResponse(evt.SessionID, evt.CorrelationID, protocol.ActionTechniqueUse, protocol.TechniqueUseResponsePayload{
				TechniqueID:    evt.TechniqueID,
				Queued:         evt.Queued,
				Active:         evt.Active,
				CooldownMs:     evt.CooldownMs,
				RestoredHealth: evt.RestoredHealth,
			})
		}),
		events.On(a.bus, func(evt gameevents.PlayerProgressionUpdated) {
			masteries := make([]protocol.DisciplineMasterySnapshot, 0, len(evt.Masteries))
			for _, m := range evt.Masteries {
				masteries = append(masteries, protocol.DisciplineMasterySnapshot{
					DisciplineID: m.DisciplineID,
					Primary: protocol.MasteryEffectSnapshot{
						Label:            m.Primary.Label,
						Qualitative:      m.Primary.Qualitative,
						EndpointsPending: m.Primary.EndpointsPending,
						CurrentPercent:   m.Primary.CurrentPercent,
						MaxPercent:       m.Primary.MaxPercent,
					},
					Secondary: protocol.MasteryEffectSnapshot{
						Label:            m.Secondary.Label,
						Qualitative:      m.Secondary.Qualitative,
						EndpointsPending: m.Secondary.EndpointsPending,
						CurrentPercent:   m.Secondary.CurrentPercent,
						MaxPercent:       m.Secondary.MaxPercent,
					},
				})
			}
			eqStatus := make([]protocol.EquippedTechniqueStatusSnapshot, 0, len(evt.EquippedStatus))
			for _, es := range evt.EquippedStatus {
				eqStatus = append(eqStatus, protocol.EquippedTechniqueStatusSnapshot{
					TechniqueID:       es.TechniqueID,
					Usable:            es.Usable,
					UnavailableReason: es.UnavailableReason,
					SustainedActive:   es.SustainedActive,
				})
			}
			var catSnap *protocol.ProgressionCatalogSnapshot
			if evt.Catalog != nil {
				catSnap = encodeProgressionCatalog(evt.Catalog)
			}
			a.sendEvent(evt.SessionID, protocol.ActionPlayerProgression, protocol.PlayerProgressionPayload{
				StageID:                evt.StageID.String(),
				EntityID:               evt.EntityID.String(),
				Proficiencies:          evt.Proficiencies,
				HighestStratum:         evt.HighestStratum,
				GlobalCapacity:         evt.GlobalCapacity,
				Masteries:              masteries,
				DiscoveredTechniques:   evt.DiscoveredTechniques,
				Loadout:                evt.Loadout,
				EquippedStatus:         eqStatus,
				AtPlaceOfContemplation: evt.AtPlaceOfContemplation,
				QueuedTechniqueID:      evt.QueuedTechniqueID,
				CooldownsMs:            evt.CooldownsMs,
				Catalog:                catSnap,
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.InventoryDropResolved) {
			a.sendResponse(evt.SessionID, evt.CorrelationID, protocol.ActionInventoryDrop, protocol.InventoryDropResponsePayload{
				Slot:     evt.Slot,
				ItemID:   evt.ItemID,
				Quantity: evt.Quantity,
				BagID:    evt.BagID.String(),
			})
		}),
		events.On(a.bus, func(evt gameevents.MerchantResolved) {
			action, ok := mapMerchantAction(evt.Action)
			if !ok {
				a.logger.Warn("Ignoring unsupported merchant action",
					logger.String("action", evt.Action.String()),
					logger.String("correlation_id", evt.CorrelationID),
				)
				if evt.CorrelationID != "" {
					a.hub.Send(evt.SessionID, protocol.NewError(evt.CorrelationID, protocol.ErrInternal, "Merchant response could not be encoded."))
				}
				return
			}
			offers := make([]protocol.MerchantOfferSnapshot, 0, len(evt.Offers))
			for _, o := range evt.Offers {
				offers = append(offers, protocol.MerchantOfferSnapshot{
					Item:  encodeItemSummary(o.Item),
					Price: o.Price,
					Stock: o.Stock,
				})
			}
			a.sendResponse(evt.SessionID, evt.CorrelationID, action, protocol.MerchantResponsePayload{
				TargetID: evt.TargetID.String(),
				Name:     evt.Name,
				Greeting: evt.Greeting,
				Offers:   offers,
			})
		}),
	}
}

func (a *gameAdapter) handleInbound(sessionID netevents.SessionID, msg protocol.Message) {
	if msg.Type != protocol.MsgRequest {
		a.hub.Send(sessionID, protocol.NewError(msg.RequestID, protocol.ErrInvalidMessage, "Expected a request message."))
		return
	}

	switch msg.Action {
	case protocol.ActionHandshake:
		a.hub.Send(sessionID, protocol.NewError(msg.RequestID, protocol.ErrAlreadyHandshaked, "Handshake already completed."))

	case protocol.ActionStageLoaded:
		req, err := protocol.DecodePayload[protocol.StageLoadedPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		stageID, ok := a.parseUUIDField(sessionID, msg.RequestID, req.StageID, "stage_id")
		if !ok {
			return
		}
		a.bus.Publish(gameevents.StageLoadedRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			StageID:       stageID,
		})

	case protocol.ActionPlayerMove:
		req, err := protocol.DecodePayload[protocol.MoveRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		a.bus.Publish(gameevents.MoveRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			X:             *req.X,
			Z:             *req.Z,
			Y:             req.Y,
		})

	case protocol.ActionChatMessage:
		req, err := protocol.DecodePayload[protocol.ChatSendPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		a.bus.Publish(gameevents.ChatRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			Text:          req.Text,
		})

	case protocol.ActionDoorOpen, protocol.ActionDoorClose, protocol.ActionNPCTalk, protocol.ActionTargetAttack, protocol.ActionItemPickup, protocol.ActionContainerOpen, protocol.ActionMerchantOpen, protocol.ActionContemplationOpen:
		req, err := protocol.DecodePayload[protocol.InteractRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		targetID, ok := a.parseUUIDField(sessionID, msg.RequestID, req.TargetID, "target_id")
		if !ok {
			return
		}
		switch msg.Action {
		case protocol.ActionDoorOpen:
			a.bus.Publish(gameevents.DoorOpenRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		case protocol.ActionDoorClose:
			a.bus.Publish(gameevents.DoorCloseRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		case protocol.ActionNPCTalk:
			a.bus.Publish(gameevents.NPCTalkRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		case protocol.ActionTargetAttack:
			a.bus.Publish(gameevents.TargetAttackRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		case protocol.ActionItemPickup:
			a.bus.Publish(gameevents.ItemPickupRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		case protocol.ActionContainerOpen:
			a.bus.Publish(gameevents.ContainerOpenRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		case protocol.ActionMerchantOpen:
			a.bus.Publish(gameevents.MerchantOpenRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		case protocol.ActionContemplationOpen:
			a.bus.Publish(gameevents.ContemplationOpenRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		}

	case protocol.ActionDialogueChoose:
		req, err := protocol.DecodePayload[protocol.DialogueChooseRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		npcID, ok := a.parseUUIDField(sessionID, msg.RequestID, req.NPCID, "npc_id")
		if !ok {
			return
		}
		a.bus.Publish(gameevents.DialogueChooseRequested{
			SessionID:         sessionID,
			CorrelationID:     msg.RequestID,
			DialogueSessionID: req.SessionID,
			NPCID:             npcID,
			NodeID:            req.NodeID,
			ResponseID:        req.ResponseID,
		})

	case protocol.ActionDialogueClose:
		req, err := protocol.DecodePayload[protocol.DialogueCloseRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		a.bus.Publish(gameevents.DialogueCloseRequested{
			SessionID:         sessionID,
			CorrelationID:     msg.RequestID,
			DialogueSessionID: req.SessionID,
		})

	case protocol.ActionInventoryEquip:
		req, err := protocol.DecodePayload[protocol.InventoryEquipPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		a.bus.Publish(gameevents.InventoryEquipRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			Slot:          *req.Slot,
		})

	case protocol.ActionInventoryUnequip:
		req, err := protocol.DecodePayload[protocol.InventoryUnequipPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		a.bus.Publish(gameevents.InventoryUnequipRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			Slot:          req.Slot,
		})

	case protocol.ActionInventoryUse:
		req, err := protocol.DecodePayload[protocol.InventoryUsePayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		a.bus.Publish(gameevents.InventoryUseRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			Slot:          *req.Slot,
		})

	case protocol.ActionInventoryDrop:
		req, err := protocol.DecodePayload[protocol.InventoryDropPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		var qty int32
		if req.Quantity != nil {
			qty = *req.Quantity
		}
		a.bus.Publish(gameevents.InventoryDropRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			Slot:          *req.Slot,
			Quantity:      qty,
		})

	case protocol.ActionContainerTake:
		req, err := protocol.DecodePayload[protocol.ContainerTakePayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		targetID, ok := a.parseUUIDField(sessionID, msg.RequestID, req.TargetID, "target_id")
		if !ok {
			return
		}
		var qty int32
		if req.Quantity != nil {
			qty = *req.Quantity
		}
		a.bus.Publish(gameevents.ContainerTakeRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			TargetID:      targetID,
			Slot:          *req.Slot,
			Quantity:      qty,
		})

	case protocol.ActionMerchantBuy:
		req, err := protocol.DecodePayload[protocol.MerchantBuyPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		targetID, ok := a.parseUUIDField(sessionID, msg.RequestID, req.TargetID, "target_id")
		if !ok {
			return
		}
		a.bus.Publish(gameevents.MerchantBuyRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			TargetID:      targetID,
			ItemID:        req.ItemID,
			Quantity:      *req.Quantity,
		})

	case protocol.ActionMerchantSell:
		req, err := protocol.DecodePayload[protocol.MerchantSellPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		targetID, ok := a.parseUUIDField(sessionID, msg.RequestID, req.TargetID, "target_id")
		if !ok {
			return
		}
		a.bus.Publish(gameevents.MerchantSellRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			TargetID:      targetID,
			Slot:          *req.Slot,
			Quantity:      *req.Quantity,
		})

	case protocol.ActionTechniqueDiscover:
		req, err := protocol.DecodePayload[protocol.TechniqueDiscoverRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		a.bus.Publish(gameevents.TechniqueDiscoverRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			TechniqueID:   req.TechniqueID,
		})

	case protocol.ActionLoadoutUpdate:
		req, err := protocol.DecodePayload[protocol.LoadoutUpdateRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		a.bus.Publish(gameevents.LoadoutUpdateRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			TechniqueIDs:  req.TechniqueIDs,
		})

	case protocol.ActionTechniqueToggle:
		req, err := protocol.DecodePayload[protocol.TechniqueToggleRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		a.bus.Publish(gameevents.TechniqueToggleRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			TechniqueID:   req.TechniqueID,
			Active:        *req.Active,
		})

	case protocol.ActionTechniqueUse:
		req, err := protocol.DecodePayload[protocol.TechniqueUseRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		a.bus.Publish(gameevents.TechniqueUseRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			TechniqueID:   req.TechniqueID,
		})

	case protocol.ActionQuestAccept:
		req, err := protocol.DecodePayload[protocol.QuestActionRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		a.bus.Publish(gameevents.QuestAcceptRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			QuestID:       req.QuestID,
		})

	case protocol.ActionQuestAbandon:
		req, err := protocol.DecodePayload[protocol.QuestActionRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		a.bus.Publish(gameevents.QuestAbandonRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			QuestID:       req.QuestID,
		})

	case protocol.ActionQuestComplete:
		req, err := protocol.DecodePayload[protocol.QuestActionRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		a.bus.Publish(gameevents.QuestCompleteRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			QuestID:       req.QuestID,
		})

	default:
		a.hub.Send(sessionID, protocol.NewError(msg.RequestID, protocol.ErrUnknownAction, "Unsupported action."))
	}
}

func encodeQuestEntry(q gameevents.QuestEntryView) protocol.QuestEntrySnapshot {
	objs := make([]protocol.QuestObjectiveSnapshot, 0, len(q.Objectives))
	for _, o := range q.Objectives {
		objs = append(objs, protocol.QuestObjectiveSnapshot{
			ID:          o.ID,
			Type:        o.Type,
			Description: o.Description,
			Current:     o.Current,
			Required:    o.Required,
			Completed:   o.Completed,
		})
	}
	rewards := make([]protocol.QuestRewardSnapshot, 0, len(q.Rewards))
	for _, r := range q.Rewards {
		rewards = append(rewards, protocol.QuestRewardSnapshot{
			ItemDefID: r.ItemDefID,
			Name:      r.Name,
			Quantity:  r.Quantity,
		})
	}
	return protocol.QuestEntrySnapshot{
		QuestID:       q.QuestID,
		Title:         q.Title,
		Description:   q.Description,
		Status:        q.Status,
		Repeatable:    q.Repeatable,
		RewardGranted: q.RewardGranted,
		CanComplete:   q.CanComplete,
		Objectives:    objs,
		Rewards:       rewards,
	}
}

func (a *gameAdapter) sendDecodeError(sessionID netevents.SessionID, requestID string, err error) {
	var perr *protocol.ProtocolError
	if errors.As(err, &perr) {
		a.hub.Send(sessionID, perr.ToMessage(requestID))
		return
	}
	a.hub.Send(sessionID, protocol.NewError(requestID, protocol.ErrInvalidPayload, "Invalid request payload."))
}

func (a *gameAdapter) encodeEntityViews(views []gameevents.EntityView) []protocol.EntitySnapshot {
	out := make([]protocol.EntitySnapshot, len(views))
	for i, v := range views {
		out[i] = a.encodeEntityView(v)
	}
	return out
}

func (a *gameAdapter) encodeEntityView(v gameevents.EntityView) protocol.EntitySnapshot {
	snap := protocol.EntitySnapshot{
		ID:          v.ID.String(),
		Kind:        v.Kind,
		ArchetypeID: v.ArchetypeID,
		ItemID:      v.ItemID,
		Quantity:    v.Quantity,
		Name:        v.Name,
		Position: protocol.Vec3Payload{
			X: v.Position.X,
			Y: v.Position.Y,
			Z: v.Position.Z,
		},
		Rotation: protocol.QuatPayload{
			X: v.Rotation.X,
			Y: v.Rotation.Y,
			Z: v.Rotation.Z,
			W: v.Rotation.W,
		},
	}
	if v.Interactable != nil {
		if action, ok := mapInteractionAction(v.Interactable.Action); ok {
			snap.Interactable = &protocol.InteractableSnapshot{
				Action: action,
				Label:  v.Interactable.Label,
				Range:  v.Interactable.Range,
			}
		} else {
			a.logger.Error("Unsupported interaction action in InteractableView",
				logger.Int("action_code", int(v.Interactable.Action)),
				logger.String("entity_id", v.ID.String()),
			)
		}
	}
	if v.Door != nil {
		snap.Door = &protocol.DoorSnapshot{
			IsOpen: v.Door.IsOpen,
		}
	}
	if v.Health != nil {
		snap.Health = &protocol.HealthSnapshot{
			Current: v.Health.Current,
			Maximum: v.Health.Maximum,
		}
	}
	return snap
}

func mapInteractionAction(action gameevents.InteractionAction) (protocol.Action, bool) {
	switch action {
	case gameevents.InteractionDoorOpen:
		return protocol.ActionDoorOpen, true
	case gameevents.InteractionDoorClose:
		return protocol.ActionDoorClose, true
	case gameevents.InteractionNPCTalk:
		return protocol.ActionNPCTalk, true
	case gameevents.InteractionTargetAttack:
		return protocol.ActionTargetAttack, true
	case gameevents.InteractionItemPickup:
		return protocol.ActionItemPickup, true
	case gameevents.InteractionContainerOpen:
		return protocol.ActionContainerOpen, true
	case gameevents.InteractionMerchantOpen:
		return protocol.ActionMerchantOpen, true
	case gameevents.InteractionContemplationOpen:
		return protocol.ActionContemplationOpen, true
	default:
		return "", false
	}
}

func mapContainerAction(action gameevents.ContainerAction) (protocol.Action, bool) {
	switch action {
	case gameevents.ContainerActionOpen:
		return protocol.ActionContainerOpen, true
	case gameevents.ContainerActionTake:
		return protocol.ActionContainerTake, true
	default:
		return "", false
	}
}

func mapMerchantAction(action gameevents.MerchantAction) (protocol.Action, bool) {
	switch action {
	case gameevents.MerchantActionOpen:
		return protocol.ActionMerchantOpen, true
	case gameevents.MerchantActionBuy:
		return protocol.ActionMerchantBuy, true
	default:
		return "", false
	}
}

func mapRejectionCode(code gameevents.RejectionCode) protocol.ErrorCode {
	switch code {
	case gameevents.RejectionInvalidStageState:
		return protocol.ErrInvalidStageState
	case gameevents.RejectionStageNotFound:
		return protocol.ErrStageNotFound
	case gameevents.RejectionEntityNotFound:
		return protocol.ErrEntityNotFound
	case gameevents.RejectionCannotMove:
		return protocol.ErrCannotMove
	case gameevents.RejectionNotInteractable:
		return protocol.ErrNotInteractable
	case gameevents.RejectionOutOfRange:
		return protocol.ErrOutOfRange
	case gameevents.RejectionRateLimited:
		return protocol.ErrRateLimited
	case gameevents.RejectionServerBusy:
		return protocol.ErrServerBusy
	default:
		return protocol.ErrInternal
	}
}

func encodeItemSummary(v gameevents.ItemSummaryView) protocol.ItemSummarySnapshot {
	return protocol.ItemSummarySnapshot{
		DefinitionID:     v.DefinitionID,
		InstanceID:       v.InstanceID,
		Name:             v.Name,
		Category:         v.Category,
		Type:             v.Type,
		Slot:             v.Slot,
		Weight:           v.Weight,
		MaxStack:         v.MaxStack,
		Value:            v.Value,
		Quantity:         v.Quantity,
		Description:      v.Description,
		BaseDamage:       v.BaseDamage,
		MightScaling:     v.MightScaling,
		AttackIntervalMs: v.AttackIntervalMs,
		Range:            v.Range,
		Mitigation:       v.Mitigation,
		RestoreHealth:    v.RestoreHealth,
		RestoreStamina:   v.RestoreStamina,
		CooldownMs:       v.CooldownMs,
	}
}

func encodeProgressionCatalog(cat *gameevents.ProgressionCatalogView) *protocol.ProgressionCatalogSnapshot {
	discs := make([]protocol.DisciplineMetaSnapshot, len(cat.Disciplines))
	for i, d := range cat.Disciplines {
		discs[i] = protocol.DisciplineMetaSnapshot{
			ID:          d.ID,
			Name:        d.Name,
			Description: d.Description,
			LeftID:      d.LeftID,
			RightID:     d.RightID,
		}
	}
	seams := make([]protocol.SeamDefSnapshot, len(cat.Seams))
	for i, sm := range cat.Seams {
		seams[i] = protocol.SeamDefSnapshot{
			ID:            sm.ID,
			LeftID:        sm.LeftID,
			RightID:       sm.RightID,
			ArchetypeName: sm.ArchetypeName,
			Theme:         sm.Theme,
		}
	}
	techs := make([]protocol.TechniqueDefSnapshot, len(cat.Techniques))
	for i, t := range cat.Techniques {
		reqs := make([]protocol.DisciplineRequirementSnapshot, len(t.Requirements))
		for j, r := range t.Requirements {
			reqs[j] = protocol.DisciplineRequirementSnapshot{
				DisciplineID:   r.DisciplineID,
				MinProficiency: r.MinProficiency,
			}
		}
		allocs := make([]protocol.DisciplineAllocationSnapshot, len(t.Allocations))
		for j, a := range t.Allocations {
			allocs[j] = protocol.DisciplineAllocationSnapshot{
				DisciplineID: a.DisciplineID,
				Amount:       a.Amount,
			}
		}
		techs[i] = protocol.TechniqueDefSnapshot{
			ID:                        t.ID,
			Name:                      t.Name,
			ShortSummary:              t.ShortSummary,
			Description:               t.Description,
			Stratum:                   t.Stratum,
			SeamID:                    t.SeamID,
			DisciplineIDs:             t.DisciplineIDs,
			Requirements:              reqs,
			PrerequisiteTechniqueIDs:  t.PrerequisiteTechniqueIDs,
			RelatedTechniqueIDs:       t.RelatedTechniqueIDs,
			Lifecycle:                 t.Lifecycle,
			Resource:                  t.Resource,
			ResourceCost:              t.ResourceCost,
			CooldownMs:                t.CooldownMs,
			GlobalCost:                t.GlobalCost,
			Allocations:               allocs,
			RequiredWeaponDisciplines: t.RequiredWeaponDisciplines,
			EffectKind:                t.EffectKind,
			EffectSummary:             t.EffectSummary,
			EffectDefined:             t.EffectDefined,
		}
	}
	return &protocol.ProgressionCatalogSnapshot{
		Disciplines: discs,
		Seams:       seams,
		Techniques:  techs,
	}
}
