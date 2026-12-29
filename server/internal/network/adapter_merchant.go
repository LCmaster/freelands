package network

import (
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
)

func (a *gameAdapter) subscribeMerchant() []func() {
	return []func(){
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

func (a *gameAdapter) handleMerchantInbound(sessionID netevents.SessionID, msg protocol.Message) bool {
	switch msg.Action {
	case protocol.ActionMerchantBuy:
		req, err := protocol.DecodePayload[protocol.MerchantBuyPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return true
		}
		targetID, ok := a.parseUUIDField(sessionID, msg.RequestID, req.TargetID, "target_id")
		if !ok {
			return true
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
			return true
		}
		targetID, ok := a.parseUUIDField(sessionID, msg.RequestID, req.TargetID, "target_id")
		if !ok {
			return true
		}
		a.bus.Publish(gameevents.MerchantSellRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			TargetID:      targetID,
			Slot:          *req.Slot,
			Quantity:      *req.Quantity,
		})
	default:
		return false
	}
	return true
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
