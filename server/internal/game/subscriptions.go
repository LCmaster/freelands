package game

import (
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/combat"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/google/uuid"
)

func (g *Game) subscribeStageEvents(gameEvents *stage.EventBus, damageSys *combat.Damage, aiSys *combat.AI) {
	stage.On(gameEvents, g.handleEntityDied)
	stage.On(gameEvents, g.handleStageTransition)
	stage.On(gameEvents, func(evt stage.DamageEvent) {
		s, ok := g.stages[evt.StageID]
		if !ok || s == nil {
			return
		}

		if damageSys.RespawnStageID.IsNil() {
			if !g.respawnStageID.IsNil() {
				damageSys.RespawnStageID = g.respawnStageID
			} else if inn := g.findStageBySlug("inn"); inn != nil {
				damageSys.RespawnStageID = inn.ID
			} else {
				damageSys.RespawnStageID = s.ID
			}
		}

		damageSys.Apply(s, evt)
	})
	stage.On(gameEvents, func(evt stage.EntityDamagedEvent) {
		s, ok := g.stages[evt.StageID]
		if !ok || s == nil {
			return
		}
		aiSys.OnDamaged(s, evt)
	})
	stage.On(gameEvents, g.handlePlayerRespawn)
	stage.On(gameEvents, func(evt stage.AttackStartedEvent) {
		s, ok := g.stages[evt.StageID]
		if !ok || s == nil {
			return
		}
		recipients := g.router.stageRecipients(s, character.CharacterID{})
		if len(recipients) == 0 {
			return
		}

		g.bus.Publish(gameevents.AttackStarted{
			Recipients: recipients,
			StageID:    uuid.UUID(evt.StageID),
			AttackerID: uuid.UUID(evt.SourceID),
			TargetID:   uuid.UUID(evt.TargetID),
		})
	})
	stage.On(gameEvents, func(evt stage.AttackExecutedEvent) {
		s, ok := g.stages[evt.StageID]
		if !ok || s == nil {
			return
		}
		if evt.Damage > 0 && evt.WeaponDiscipline != "" {
			if !(evt.Lethal && g.hasCreatureKillReward(s, evt.TargetID)) {
				g.awardPlayerAttackProficiency(s, evt.SourceID, evt.WeaponDiscipline, evt.Damage, evt.ActionID)
			}
		}
		recipients := g.router.stageRecipients(s, character.CharacterID{})
		if len(recipients) == 0 {
			return
		}

		g.bus.Publish(gameevents.AttackExecuted{
			Recipients: recipients,
			StageID:    uuid.UUID(evt.StageID),
			AttackerID: uuid.UUID(evt.SourceID),
			TargetID:   uuid.UUID(evt.TargetID),
			Damage:     evt.Damage,
		})
	})
	stage.On(gameEvents, func(evt stage.AttackStoppedEvent) {
		s, ok := g.stages[evt.StageID]
		if !ok || s == nil {
			return
		}
		recipients := g.router.stageRecipients(s, character.CharacterID{})
		if len(recipients) == 0 {
			return
		}

		g.bus.Publish(gameevents.AttackStopped{
			Recipients: recipients,
			StageID:    uuid.UUID(evt.StageID),
			AttackerID: uuid.UUID(evt.SourceID),
			TargetID:   uuid.UUID(evt.TargetID),
		})
	})

}

func onGameplay[T any](g *Game, name string, meta func(T) (uuid.UUID, string), fn func(T)) func() {
	return events.On(g.bus, func(evt T) {
		sid, corrID := meta(evt)
		g.enqueueGameplay(name, sid, corrID, func() {
			fn(evt)
		})
	})
}

func (g *Game) subscribeLocked() {
	if g.bus == nil {
		return
	}
	g.rt.unsubs = append(g.rt.unsubs,
		events.On(g.bus, func(evt netevents.SessionConnected) {
			g.enqueueLifecycle(inboxKindConnect, "session.connected", evt.SessionID, func() {
				g.handleConnect(evt)
			})
		}),
		events.On(g.bus, func(evt netevents.SessionDisconnected) {
			g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", evt.SessionID, func() {
				g.handleDisconnect(evt.SessionID)
			})
		}),
		onGameplay(g, "stage.loaded", func(e gameevents.StageLoadedRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleStageLoaded),
		onGameplay(g, "player.move", func(e gameevents.MoveRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleMove),
		onGameplay(g, "chat.message", func(e gameevents.ChatRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleChat),
		onGameplay(g, "door.open", func(e gameevents.DoorOpenRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleDoorOpen),
		onGameplay(g, "door.close", func(e gameevents.DoorCloseRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleDoorClose),
		onGameplay(g, "npc.talk", func(e gameevents.NPCTalkRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleNPCTalk),
		onGameplay(g, "dialogue.choose", func(e gameevents.DialogueChooseRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleDialogueChoose),
		onGameplay(g, "dialogue.close", func(e gameevents.DialogueCloseRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleDialogueClose),
		onGameplay(g, "target.attack", func(e gameevents.TargetAttackRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleTargetAttack),
		onGameplay(g, "item.pickup", func(e gameevents.ItemPickupRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleItemPickup),
		onGameplay(g, "inventory.equip", func(e gameevents.InventoryEquipRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleInventoryEquip),
		onGameplay(g, "inventory.unequip", func(e gameevents.InventoryUnequipRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleInventoryUnequip),
		onGameplay(g, "inventory.use", func(e gameevents.InventoryUseRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleInventoryUse),
		onGameplay(g, "inventory.drop", func(e gameevents.InventoryDropRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleInventoryDrop),
		onGameplay(g, "container.open", func(e gameevents.ContainerOpenRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleContainerOpen),
		onGameplay(g, "container.take", func(e gameevents.ContainerTakeRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleContainerTake),
		onGameplay(g, "merchant.open", func(e gameevents.MerchantOpenRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleMerchantOpen),
		onGameplay(g, "merchant.buy", func(e gameevents.MerchantBuyRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleMerchantBuy),
		onGameplay(g, "merchant.sell", func(e gameevents.MerchantSellRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleMerchantSell),
		onGameplay(g, "contemplation.open", func(e gameevents.ContemplationOpenRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleContemplationOpen),
		onGameplay(g, "technique.discover", func(e gameevents.TechniqueDiscoverRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleTechniqueDiscover),
		onGameplay(g, "loadout.update", func(e gameevents.LoadoutUpdateRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleLoadoutUpdate),
		onGameplay(g, "technique.toggle", func(e gameevents.TechniqueToggleRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleTechniqueToggle),
		onGameplay(g, "technique.use", func(e gameevents.TechniqueUseRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleTechniqueUse),
		onGameplay(g, "quest.accept", func(e gameevents.QuestAcceptRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleQuestAccept),
		onGameplay(g, "quest.abandon", func(e gameevents.QuestAbandonRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleQuestAbandon),
		onGameplay(g, "quest.complete", func(e gameevents.QuestCompleteRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleQuestComplete),
	)
}
