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

func (a *gameAdapter) subscribe() []func() {
	if a.bus == nil {
		return nil
	}
	return []func(){
		events.On(a.bus, func(evt gameevents.StageLoadAssigned) {
			msg, err := protocol.NewEvent(protocol.ActionStageLoad, protocol.LoadStagePayload{
				StageID:   evt.StageID.String(),
				StageName: evt.StageName,
			})
			if err != nil {
				a.logger.Error("Failed to encode stage.load event", logger.Err(err))
				return
			}
			a.hub.Send(evt.SessionID, msg)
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
			msg, err := protocol.NewEvent(protocol.ActionSnapshot, payload)
			if err != nil {
				a.logger.Error("Failed to encode snapshot event", logger.Err(err))
				return
			}
			for _, sid := range evt.Recipients {
				if evt.Initial {
					a.hub.Send(sid, msg)
				} else {
					a.hub.SendSnapshot(sid, msg)
				}
			}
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
			msg, err := protocol.NewEvent(protocol.ActionPlayerResources, payload)
			if err != nil {
				a.logger.Error("Failed to encode player.resources event", logger.Err(err))
				return
			}
			if evt.Reliable {
				a.hub.Send(evt.SessionID, msg)
			} else {
				a.hub.SendSnapshot(evt.SessionID, msg)
			}
		}),
		events.On(a.bus, func(evt gameevents.PlayerJoinedStage) {
			msg, err := protocol.NewEvent(protocol.ActionPlayerJoined, protocol.PlayerJoinedPayload{
				StageID:     evt.StageID.String(),
				CharacterID: evt.CharacterID.String(),
				PlayerName:  evt.PlayerName,
				Entity:      a.encodeEntityView(evt.Entity),
			})
			if err != nil {
				a.logger.Error("Failed to encode player.joined event", logger.Err(err))
				return
			}
			for _, sid := range evt.Recipients {
				a.hub.Send(sid, msg)
			}
		}),
		events.On(a.bus, func(evt gameevents.PlayerLeftStage) {
			var entityIDStr string
			if evt.EntityID != uuid.Nil {
				entityIDStr = evt.EntityID.String()
			}
			msg, err := protocol.NewEvent(protocol.ActionPlayerLeft, protocol.PlayerLeftPayload{
				StageID:     evt.StageID.String(),
				CharacterID: evt.CharacterID.String(),
				EntityID:    entityIDStr,
			})
			if err != nil {
				a.logger.Error("Failed to encode player.left event", logger.Err(err))
				return
			}
			for _, sid := range evt.Recipients {
				a.hub.Send(sid, msg)
			}
		}),
		events.On(a.bus, func(evt gameevents.ChatMessageBroadcast) {
			msg, err := protocol.NewEvent(protocol.ActionChatMessage, protocol.ChatEventPayload{
				StageID:     evt.StageID.String(),
				CharacterID: evt.CharacterID.String(),
				PlayerName:  evt.PlayerName,
				Text:        evt.Text,
			})
			if err != nil {
				a.logger.Error("Failed to encode chat.message event", logger.Err(err))
				return
			}
			for _, sid := range evt.Recipients {
				a.hub.Send(sid, msg)
			}
		}),
		events.On(a.bus, func(evt gameevents.MoveResolved) {
			msg, err := protocol.NewResponse(protocol.ActionPlayerMove, evt.CorrelationID, protocol.MoveResponsePayload{
				Success: evt.Success,
			})
			if err != nil {
				a.logger.Error("Failed to encode move response", logger.Err(err))
				return
			}
			a.hub.Send(evt.SessionID, msg)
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
			msg, err := protocol.NewResponse(action, evt.CorrelationID, protocol.InteractResponsePayload{
				TargetID: evt.TargetID.String(),
				Success:  evt.Success,
				Message:  evt.Message,
			})
			if err != nil {
				a.logger.Error("Failed to encode interact response", logger.String("action", action.String()), logger.Err(err))
				return
			}
			a.hub.Send(evt.SessionID, msg)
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
			msg, err := protocol.NewEvent(protocol.ActionEntityDied, payload)
			if err != nil {
				a.logger.Error("Failed to encode entity.died event", logger.Err(err))
				return
			}
			for _, sid := range evt.Recipients {
				a.hub.Send(sid, msg)
			}
		}),
		events.On(a.bus, func(evt gameevents.PlayerRespawned) {
			payload := protocol.PlayerRespawnedPayload{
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
			}
			msg, err := protocol.NewEvent(protocol.ActionPlayerRespawned, payload)
			if err != nil {
				a.logger.Error("Failed to encode player.respawned event", logger.Err(err))
				return
			}
			for _, sid := range evt.Recipients {
				a.hub.Send(sid, msg)
			}
		}),
		events.On(a.bus, func(evt gameevents.AttackStarted) {
			msg, err := protocol.NewEvent(protocol.ActionAttackStarted, protocol.AttackStartedPayload{
				StageID:    evt.StageID.String(),
				AttackerID: evt.AttackerID.String(),
				TargetID:   evt.TargetID.String(),
			})
			if err != nil {
				a.logger.Error("Failed to encode attack.started event", logger.Err(err))
				return
			}
			for _, sid := range evt.Recipients {
				a.hub.Send(sid, msg)
			}
		}),
		events.On(a.bus, func(evt gameevents.AttackExecuted) {
			msg, err := protocol.NewEvent(protocol.ActionAttackExecuted, protocol.AttackExecutedPayload{
				StageID:    evt.StageID.String(),
				AttackerID: evt.AttackerID.String(),
				TargetID:   evt.TargetID.String(),
				Damage:     evt.Damage,
			})
			if err != nil {
				a.logger.Error("Failed to encode attack.executed event", logger.Err(err))
				return
			}
			for _, sid := range evt.Recipients {
				a.hub.Send(sid, msg)
			}
		}),
		events.On(a.bus, func(evt gameevents.AttackStopped) {
			msg, err := protocol.NewEvent(protocol.ActionAttackStopped, protocol.AttackStoppedPayload{
				StageID:    evt.StageID.String(),
				AttackerID: evt.AttackerID.String(),
				TargetID:   evt.TargetID.String(),
			})
			if err != nil {
				a.logger.Error("Failed to encode attack.stopped event", logger.Err(err))
				return
			}
			for _, sid := range evt.Recipients {
				a.hub.Send(sid, msg)
			}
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
			msg, err := protocol.NewEvent(protocol.ActionPlayerInventory, protocol.PlayerInventoryPayload{
				StageID:   evt.StageID.String(),
				EntityID:  evt.EntityID.String(),
				Capacity:  evt.Capacity,
				Slots:     slots,
				Equipment: eq,
			})
			if err != nil {
				a.logger.Error("Failed to encode player.inventory event", logger.Err(err))
				return
			}
			a.hub.Send(evt.SessionID, msg)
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
			msg, err := protocol.NewResponse(action, evt.CorrelationID, protocol.ContainerResponsePayload{
				TargetID: evt.TargetID.String(),
				Name:     evt.Name,
				Items:    items,
			})
			if err != nil {
				a.logger.Error("Failed to encode container response", logger.String("action", action.String()), logger.Err(err))
				return
			}
			a.hub.Send(evt.SessionID, msg)
		}),
		events.On(a.bus, func(evt gameevents.InventoryUseResolved) {
			msg, err := protocol.NewResponse(protocol.ActionInventoryUse, evt.CorrelationID, protocol.InventoryUseResponsePayload{
				Slot:            evt.Slot,
				ItemID:          evt.ItemID,
				HealthRestored:  evt.HealthRestored,
				StaminaRestored: evt.StaminaRestored,
				CooldownMs:      evt.CooldownMs,
			})
			if err != nil {
				a.logger.Error("Failed to encode inventory.use response", logger.Err(err))
				return
			}
			a.hub.Send(evt.SessionID, msg)
		}),
		events.On(a.bus, func(evt gameevents.InventoryDropResolved) {
			msg, err := protocol.NewResponse(protocol.ActionInventoryDrop, evt.CorrelationID, protocol.InventoryDropResponsePayload{
				Slot:     evt.Slot,
				ItemID:   evt.ItemID,
				Quantity: evt.Quantity,
				BagID:    evt.BagID.String(),
			})
			if err != nil {
				a.logger.Error("Failed to encode inventory.drop response", logger.Err(err))
				return
			}
			a.hub.Send(evt.SessionID, msg)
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
			msg, err := protocol.NewResponse(action, evt.CorrelationID, protocol.MerchantResponsePayload{
				TargetID: evt.TargetID.String(),
				Name:     evt.Name,
				Greeting: evt.Greeting,
				Offers:   offers,
			})
			if err != nil {
				a.logger.Error("Failed to encode merchant response", logger.String("action", action.String()), logger.Err(err))
				return
			}
			a.hub.Send(evt.SessionID, msg)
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
		stageID, err := uuid.Parse(req.StageID)
		if err != nil {
			a.hub.Send(sessionID, protocol.NewError(msg.RequestID, protocol.ErrInvalidPayload, "stage_id must be a valid UUID."))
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

	case protocol.ActionDoorOpen, protocol.ActionDoorClose, protocol.ActionNPCTalk, protocol.ActionTargetAttack, protocol.ActionItemPickup, protocol.ActionContainerOpen, protocol.ActionMerchantOpen:
		req, err := protocol.DecodePayload[protocol.InteractRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return
		}
		targetID, err := uuid.Parse(req.TargetID)
		if err != nil {
			a.hub.Send(sessionID, protocol.NewError(msg.RequestID, protocol.ErrInvalidPayload, "target_id must be a valid UUID."))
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
		}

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
		targetID, err := uuid.Parse(req.TargetID)
		if err != nil {
			a.hub.Send(sessionID, protocol.NewError(msg.RequestID, protocol.ErrInvalidPayload, "target_id must be a valid UUID."))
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
		targetID, err := uuid.Parse(req.TargetID)
		if err != nil {
			a.hub.Send(sessionID, protocol.NewError(msg.RequestID, protocol.ErrInvalidPayload, "target_id must be a valid UUID."))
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
		targetID, err := uuid.Parse(req.TargetID)
		if err != nil {
			a.hub.Send(sessionID, protocol.NewError(msg.RequestID, protocol.ErrInvalidPayload, "target_id must be a valid UUID."))
			return
		}
		a.bus.Publish(gameevents.MerchantSellRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			TargetID:      targetID,
			Slot:          *req.Slot,
			Quantity:      *req.Quantity,
		})

	default:
		a.hub.Send(sessionID, protocol.NewError(msg.RequestID, protocol.ErrUnknownAction, "Unsupported action."))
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
