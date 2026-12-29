package network

import (
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
	"github.com/google/uuid"
)

func (a *gameAdapter) subscribeCombat() []func() {
	return []func(){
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
	}
}
