package game

import (
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/combat"
	"github.com/LCmaster/freelands/server/internal/game/systems/items"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/LCmaster/freelands/server/internal/game/systems/world"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/quest"
	"github.com/google/uuid"
)

type router struct {
	ctx                *routerContext
	stages             *stageHandler
	combat             *combatHandler
	dialogue           *dialogueHandler
	inventory          *inventoryHandler
	merchant           *merchantHandler
	progression        *progressionHandler
	quests             *questHandler
	questCatalog       *quest.Catalog
	progressionCatalog *progression.Catalog
}

type routerConfig struct {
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
	appearanceCatalog  *character.AppearanceCatalog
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

func newRouter(cfg routerConfig) *router {
	ctx := &routerContext{
		bus:                cfg.bus,
		sessions:           cfg.sessions,
		stages:             cfg.stages,
		tick:               cfg.tick,
		progressionCatalog: cfg.progressionCatalog,
		appearanceCatalog:  cfg.appearanceCatalog,
		unarmedNoviceBase:  cfg.unarmedNoviceBase,
		unarmedEliteBase:   cfg.unarmedEliteBase,
		persistPlayer:      cfg.persistPlayer,
		onPlayerRemoved:    cfg.onPlayerRemoved,
		logger:             cfg.logger,
	}
	qh := &questHandler{
		ctx:          ctx,
		quest:        cfg.quest,
		questCatalog: cfg.questCatalog,
		questStore:   cfg.questStore,
	}
	mh := &merchantHandler{
		ctx:        ctx,
		merchant:   cfg.merchant,
		npcRoutine: cfg.npcRoutine,
		quests:     qh,
	}
	dh := &dialogueHandler{
		ctx:        ctx,
		dialogue:   cfg.dialogue,
		npcRoutine: cfg.npcRoutine,
		quests:     qh,
		merchant:   mh,
	}
	mh.closeActiveDialogue = dh.closeActiveDialogue
	return &router{
		ctx: ctx,
		stages: &stageHandler{
			ctx:                 ctx,
			movement:            cfg.movement,
			door:                cfg.door,
			attack:              cfg.attack,
			quests:              qh,
			closeActiveDialogue: dh.closeActiveDialogue,
		},
		combat: &combatHandler{
			ctx:                 ctx,
			attack:              cfg.attack,
			closeActiveDialogue: dh.closeActiveDialogue,
		},
		dialogue: dh,
		inventory: &inventoryHandler{
			ctx:                 ctx,
			pickup:              cfg.pickup,
			loot:                cfg.loot,
			consumable:          cfg.consumable,
			attack:              cfg.attack,
			onHealAward:         cfg.onHealAward,
			quests:              qh,
			closeActiveDialogue: dh.closeActiveDialogue,
		},
		merchant: mh,
		progression: &progressionHandler{
			ctx:                 ctx,
			technique:           cfg.technique,
			attack:              cfg.attack,
			quests:              qh,
			progressionStore:    cfg.progressionStore,
			onHealAward:         cfg.onHealAward,
			closeActiveDialogue: dh.closeActiveDialogue,
		},
		quests:             qh,
		questCatalog:       cfg.questCatalog,
		progressionCatalog: cfg.progressionCatalog,
	}
}

func (r *router) setCatalogSystems(q *npc.Quest, qCat *quest.Catalog, d *npc.Dialogue, m *npc.Merchant) {
	r.quests.quest = q
	r.quests.questCatalog = qCat
	r.questCatalog = qCat
	r.dialogue.dialogue = d
	r.merchant.merchant = m
}

func (r *router) setPersistPlayer(fn func(s *stage.Stage, p *stage.Player) error) {
	r.ctx.persistPlayer = fn
}

func (r *router) stageRecipients(s *stage.Stage, exclude character.CharacterID) []uuid.UUID {
	return r.ctx.stageRecipients(s, exclude)
}

func (r *router) reject(sessionID uuid.UUID, correlationID string, code gameevents.RejectionCode, message string) {
	r.ctx.reject(sessionID, correlationID, code, message)
}

func (r *router) closeActiveDialogue(sess *playerSession, reason string) {
	r.dialogue.closeActiveDialogue(sess, reason)
}

func (r *router) notifyInventoryChanged(s *stage.Stage, sess *playerSession) {
	r.quests.notifyInventoryChanged(s, sess)
}

func (r *router) notifyInteractionResolved(s *stage.Stage, sess *playerSession, targetArchetypeID string) {
	r.quests.notifyInteractionResolved(s, sess, targetArchetypeID)
}

func (r *router) handleStageLoaded(evt gameevents.StageLoadedRequested) {
	r.stages.handleStageLoaded(evt)
}
func (r *router) handleChat(evt gameevents.ChatRequested)           { r.stages.handleChat(evt) }
func (r *router) handleMove(evt gameevents.MoveRequested)           { r.stages.handleMove(evt) }
func (r *router) handleDoorOpen(evt gameevents.DoorOpenRequested)   { r.stages.handleDoorOpen(evt) }
func (r *router) handleDoorClose(evt gameevents.DoorCloseRequested) { r.stages.handleDoorClose(evt) }

func (r *router) handleTargetAttack(evt gameevents.TargetAttackRequested) {
	r.combat.handleTargetAttack(evt)
}

func (r *router) handleNPCTalk(evt gameevents.NPCTalkRequested) { r.dialogue.handleNPCTalk(evt) }
func (r *router) handleDialogueChoose(evt gameevents.DialogueChooseRequested) {
	r.dialogue.handleDialogueChoose(evt)
}
func (r *router) handleDialogueClose(evt gameevents.DialogueCloseRequested) {
	r.dialogue.handleDialogueClose(evt)
}

func (r *router) handleItemPickup(evt gameevents.ItemPickupRequested) {
	r.inventory.handleItemPickup(evt)
}
func (r *router) handleInventoryEquip(evt gameevents.InventoryEquipRequested) {
	r.inventory.handleInventoryEquip(evt)
}
func (r *router) handleInventoryUnequip(evt gameevents.InventoryUnequipRequested) {
	r.inventory.handleInventoryUnequip(evt)
}
func (r *router) handleInventoryUse(evt gameevents.InventoryUseRequested) {
	r.inventory.handleInventoryUse(evt)
}
func (r *router) handleInventoryDrop(evt gameevents.InventoryDropRequested) {
	r.inventory.handleInventoryDrop(evt)
}
func (r *router) handleContainerOpen(evt gameevents.ContainerOpenRequested) {
	r.inventory.handleContainerOpen(evt)
}
func (r *router) handleContainerTake(evt gameevents.ContainerTakeRequested) {
	r.inventory.handleContainerTake(evt)
}

func (r *router) handleMerchantOpen(evt gameevents.MerchantOpenRequested) {
	r.merchant.handleMerchantOpen(evt)
}
func (r *router) handleMerchantBuy(evt gameevents.MerchantBuyRequested) {
	r.merchant.handleMerchantBuy(evt)
}
func (r *router) handleMerchantSell(evt gameevents.MerchantSellRequested) {
	r.merchant.handleMerchantSell(evt)
}

func (r *router) handleContemplationOpen(evt gameevents.ContemplationOpenRequested) {
	r.progression.handleContemplationOpen(evt)
}
func (r *router) handleTechniqueDiscover(evt gameevents.TechniqueDiscoverRequested) {
	r.progression.handleTechniqueDiscover(evt)
}
func (r *router) handleLoadoutUpdate(evt gameevents.LoadoutUpdateRequested) {
	r.progression.handleLoadoutUpdate(evt)
}
func (r *router) handleTechniqueToggle(evt gameevents.TechniqueToggleRequested) {
	r.progression.handleTechniqueToggle(evt)
}
func (r *router) handleTechniqueUse(evt gameevents.TechniqueUseRequested) {
	r.progression.handleTechniqueUse(evt)
}

func (r *router) handleQuestAccept(evt gameevents.QuestAcceptRequested) {
	r.quests.handleQuestAccept(evt)
}
func (r *router) handleQuestAbandon(evt gameevents.QuestAbandonRequested) {
	r.quests.handleQuestAbandon(evt)
}
func (r *router) handleQuestComplete(evt gameevents.QuestCompleteRequested) {
	r.quests.handleQuestComplete(evt)
}
