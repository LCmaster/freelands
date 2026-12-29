package network

import (
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
)

func (a *gameAdapter) subscribeQuest() []func() {
	return []func(){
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
	}
}

func (a *gameAdapter) handleQuestInbound(sessionID netevents.SessionID, msg protocol.Message) bool {
	switch msg.Action {
	case protocol.ActionQuestAccept:
		req, err := protocol.DecodePayload[protocol.QuestActionRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return true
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
			return true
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
			return true
		}
		a.bus.Publish(gameevents.QuestCompleteRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			QuestID:       req.QuestID,
		})
	default:
		return false
	}
	return true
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
