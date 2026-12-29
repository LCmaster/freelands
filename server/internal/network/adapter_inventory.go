package network

import (
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
)

func (a *gameAdapter) subscribeInventory() []func() {
	return []func(){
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
		events.On(a.bus, func(evt gameevents.InventoryDropResolved) {
			a.sendResponse(evt.SessionID, evt.CorrelationID, protocol.ActionInventoryDrop, protocol.InventoryDropResponsePayload{
				Slot:     evt.Slot,
				ItemID:   evt.ItemID,
				Quantity: evt.Quantity,
				BagID:    evt.BagID.String(),
			})
		}),
	}
}

func (a *gameAdapter) handleInventoryInbound(sessionID netevents.SessionID, msg protocol.Message) bool {
	switch msg.Action {
	case protocol.ActionInventoryEquip:
		req, err := protocol.DecodePayload[protocol.InventoryEquipPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return true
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
			return true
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
			return true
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
			return true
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
			return true
		}
		targetID, ok := a.parseUUIDField(sessionID, msg.RequestID, req.TargetID, "target_id")
		if !ok {
			return true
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
	default:
		return false
	}
	return true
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
