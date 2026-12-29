package protocol

// Action identifies the wire command or event name on a protocol Message.
type Action string

func (a Action) String() string { return string(a) }

const (
	// Session & Stage (C->S / S->C)
	ActionHandshake   Action = "session.handshake"
	ActionStageLoad   Action = "stage.load"
	ActionStageLoaded Action = "stage.loaded"
	ActionSnapshot    Action = "snapshot"

	// Player & World State (C->S / S->C)
	ActionPlayerMove      Action = "player.move"
	ActionPlayerJoined    Action = "player.joined"
	ActionPlayerLeft      Action = "player.left"
	ActionPlayerRespawned Action = "player.respawned"
	ActionPlayerResources Action = "player.resources"
	ActionPlayerInventory Action = "player.inventory"
	ActionEntityDied      Action = "entity.died"

	// Chat (C->S / S->C)
	ActionChatMessage Action = "chat.message"

	// World Interactions (C->S requests & responses)
	ActionDoorOpen       Action = "door.open"
	ActionDoorClose      Action = "door.close"
	ActionNPCTalk        Action = "npc.talk"
	ActionDialogueChoose Action = "dialogue.choose"
	ActionDialogueClose  Action = "dialogue.close"
	ActionDialogueState  Action = "dialogue.state"
	ActionDialogueEnded  Action = "dialogue.ended"
	ActionTargetAttack   Action = "target.attack"
	ActionItemPickup     Action = "item.pickup"

	// Inventory (C->S requests & responses)
	ActionInventoryEquip   Action = "inventory.equip"
	ActionInventoryUnequip Action = "inventory.unequip"
	ActionInventoryUse     Action = "inventory.use"
	ActionInventoryDrop    Action = "inventory.drop"

	// Containers & Loot Bags (C->S requests & responses)
	ActionContainerOpen Action = "container.open"
	ActionContainerTake Action = "container.take"

	// Merchants (C->S requests & responses)
	ActionMerchantOpen Action = "merchant.open"
	ActionMerchantBuy  Action = "merchant.buy"
	ActionMerchantSell Action = "merchant.sell"

	// Progression & Specialization (C->S / S->C)
	ActionPlayerProgression Action = "player.progression"
	ActionContemplationOpen Action = "contemplation.open"
	ActionTechniqueDiscover Action = "technique.discover"
	ActionLoadoutUpdate     Action = "loadout.update"
	ActionTechniqueToggle   Action = "technique.toggle"
	ActionTechniqueUse      Action = "technique.use"

	// Quests (C->S / S->C)
	ActionQuestAccept    Action = "quest.accept"
	ActionQuestAbandon   Action = "quest.abandon"
	ActionQuestComplete  Action = "quest.complete"
	ActionQuestState     Action = "quest.state"
	ActionQuestUpdated   Action = "quest.updated"
	ActionQuestCompleted Action = "quest.completed"
	ActionQuestAbandoned Action = "quest.abandoned"

	// Combat Events (S->C broadcasts)
	ActionAttackStarted  Action = "attack.started"
	ActionAttackExecuted Action = "attack.executed"
	ActionAttackStopped  Action = "attack.stopped"

	// System (S->C errors)
	ActionError Action = "error"
)
