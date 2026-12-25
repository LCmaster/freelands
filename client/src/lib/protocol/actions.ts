export const PROTOCOL_VERSION = '1.0';
export const MAX_MESSAGE_SIZE = 4 * 1024;
export const MAX_PLAYER_NAME_LENGTH = 32;
export const MAX_CHAT_TEXT_LENGTH = 256;

export type MessageType = 'request' | 'response' | 'event';

export const Action = {
	// Session & Stage (C->S / S->C)
	Handshake: 'session.handshake',
	StageLoad: 'stage.load',
	StageLoaded: 'stage.loaded',
	Snapshot: 'snapshot',

	// Player & World State (C->S / S->C)
	PlayerMove: 'player.move',
	PlayerJoined: 'player.joined',
	PlayerLeft: 'player.left',
	PlayerRespawned: 'player.respawned',
	PlayerResources: 'player.resources',
	PlayerInventory: 'player.inventory',
	EntityDied: 'entity.died',

	// Chat (C->S / S->C)
	ChatMessage: 'chat.message',

	// World Interactions (C->S requests & responses)
	DoorOpen: 'door.open',
	DoorClose: 'door.close',
	NPCTalk: 'npc.talk',
	DialogueChoose: 'dialogue.choose',
	DialogueClose: 'dialogue.close',
	DialogueState: 'dialogue.state',
	DialogueEnded: 'dialogue.ended',
	TargetAttack: 'target.attack',
	ItemPickup: 'item.pickup',

	// Inventory (C->S requests & responses)
	InventoryEquip: 'inventory.equip',
	InventoryUnequip: 'inventory.unequip',
	InventoryUse: 'inventory.use',
	InventoryDrop: 'inventory.drop',

	// Containers & Loot Bags (C->S requests & responses)
	ContainerOpen: 'container.open',
	ContainerTake: 'container.take',

	// Merchants (C->S requests & responses)
	MerchantOpen: 'merchant.open',
	MerchantBuy: 'merchant.buy',
	MerchantSell: 'merchant.sell',

	// Progression & Specialization (C->S / S->C)
	PlayerProgression: 'player.progression',
	ContemplationOpen: 'contemplation.open',
	TechniqueDiscover: 'technique.discover',
	LoadoutUpdate: 'loadout.update',
	TechniqueToggle: 'technique.toggle',
	TechniqueUse: 'technique.use',

	// Quests (C->S / S->C)
	QuestAccept: 'quest.accept',
	QuestAbandon: 'quest.abandon',
	QuestComplete: 'quest.complete',
	QuestState: 'quest.state',
	QuestUpdated: 'quest.updated',
	QuestCompleted: 'quest.completed',
	QuestAbandoned: 'quest.abandoned',

	// Combat Events (S->C broadcasts)
	AttackStarted: 'attack.started',
	AttackExecuted: 'attack.executed',
	AttackStopped: 'attack.stopped',

	// System (S->C errors)
	Error: 'error'
} as const;

export type InteractAction =
	| typeof Action.DoorOpen
	| typeof Action.DoorClose
	| typeof Action.NPCTalk
	| typeof Action.TargetAttack
	| typeof Action.ItemPickup
	| typeof Action.ContainerOpen
	| typeof Action.MerchantOpen
	| typeof Action.ContemplationOpen;

export const ErrorCategory = {
	Protocol: 1,
	Session: 2,
	Stage: 3,
	Gameplay: 4,
	Server: 5
} as const;

export const ErrorCode = {
	// 1xxx Protocol / Wire
	Protocol: 1000,
	InvalidMessage: 1001,
	InvalidPayload: 1002,
	UnsupportedVersion: 1101,
	UnknownAction: 1201,
	RateLimited: 1301,

	// 2xxx Session / Auth
	Session: 2000,
	HandshakeRequired: 2001,
	AlreadyHandshaked: 2002,
	Unauthorized: 2003,
	AuthTimeout: 2004,

	// 3xxx Stage / World
	Stage: 3000,
	InvalidStageState: 3001,
	StageNotFound: 3002,
	EntityNotFound: 3101,

	// 4xxx Gameplay / Actions
	Gameplay: 4000,
	CannotMove: 4101,
	NotInteractable: 4201,
	OutOfRange: 4202,

	// 5xxx Server / Internal
	Internal: 5000,
	ServerBusy: 5001
} as const;

export type ErrorCodeValue = (typeof ErrorCode)[keyof typeof ErrorCode];

export function errorCategory(code: number): number {
	return Math.trunc(code / 1000);
}

export function errorSubsystem(code: number): number {
	return Math.trunc(code / 100) % 10;
}

export function isServerError(code: number): boolean {
	return errorCategory(code) === ErrorCategory.Server;
}
