export const PROTOCOL_VERSION = '1.0';
export const MAX_MESSAGE_SIZE = 4 * 1024;
export const MAX_PLAYER_NAME_LENGTH = 32;
export const MAX_CHAT_TEXT_LENGTH = 256;

export type MessageType = 'request' | 'response' | 'event';

export const Action = {
	Handshake: 'session.handshake',
	StageLoad: 'stage.load',
	StageLoaded: 'stage.loaded',
	Snapshot: 'snapshot',
	PlayerMove: 'player.move',
	PlayerJoined: 'player.joined',
	PlayerLeft: 'player.left',
	PlayerRespawned: 'player.respawned',
	PlayerResources: 'player.resources',
	PlayerInventory: 'player.inventory',
	EntityDied: 'entity.died',
	ChatMessage: 'chat.message',
	DoorOpen: 'door.open',
	DoorClose: 'door.close',
	NPCTalk: 'npc.talk',
	TargetAttack: 'target.attack',
	ItemPickup: 'item.pickup',
	InventoryEquip: 'inventory.equip',
	InventoryUnequip: 'inventory.unequip',
	ContainerOpen: 'container.open',
	ContainerTake: 'container.take',
	MerchantOpen: 'merchant.open',
	MerchantBuy: 'merchant.buy',
	MerchantSell: 'merchant.sell',
	MerchantCatalog: 'merchant.catalog',
	AttackStarted: 'attack.started',
	AttackExecuted: 'attack.executed',
	AttackStopped: 'attack.stopped',
	ServerBroadcast: 'server.broadcast',
	Error: 'error'
} as const;

export type InteractAction =
	| typeof Action.DoorOpen
	| typeof Action.DoorClose
	| typeof Action.NPCTalk
	| typeof Action.TargetAttack
	| typeof Action.ItemPickup
	| typeof Action.ContainerOpen;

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

export interface Vec3Payload {
	x: number;
	y: number;
	z: number;
}

export interface QuatPayload {
	x: number;
	y: number;
	z: number;
	w: number;
}

export interface InteractableSnapshot {
	action: string;
	label: string;
	range: number;
}

export interface DoorSnapshot {
	is_open: boolean;
}

export interface HealthSnapshot {
	current: number;
	maximum: number;
}

export interface ResourceSnapshot {
	current: number;
	maximum: number;
}

export interface EntitySnapshot {
	id: string;
	kind: string;
	archetype_id?: string;
	item_id?: string;
	quantity?: number;
	name?: string;
	position: Vec3Payload;
	rotation: QuatPayload;
	health?: HealthSnapshot;
	interactable?: InteractableSnapshot;
	door?: DoorSnapshot;
}

// --- Client -> Server request payloads ---

export interface HandshakeRequestPayload {
	protocol_version: string;
	client_version: string;
	token: string;
	character_id: string;
}

export interface MoveResponsePayload {
	success: boolean;
}

export interface StageLoadedPayload {
	stage_id: string;
}

export interface MoveRequestPayload {
	x: number;
	z: number;
}

export interface ChatSendPayload {
	text: string;
}

export interface InteractRequestPayload {
	target_id: string;
}

export interface InteractResponsePayload {
	target_id: string;
	success: boolean;
	message?: string;
}

// --- Server -> Client response & event payloads ---

export interface HandshakeResponsePayload {
	success: boolean;
	protocol_version: string;
	tick_rate_hz: number;
}

export interface LoadStagePayload {
	stage_id: string;
	stage_name: string;
}

export interface StageSnapshotPayload {
	stage_id: string;
	tick: number;
	entities: EntitySnapshot[];
	/** The recipient's ephemeral ECS entity ID (distinct from character_id); present on the initial stage-entry snapshot only. */
	local_entity_id?: string;
}

export interface PlayerJoinedPayload {
	stage_id: string;
	character_id: string;
	player_name: string;
	entity: EntitySnapshot;
}

export interface PlayerLeftPayload {
	stage_id: string;
	character_id: string;
	entity_id: string;
}

export interface EntityDiedPayload {
	stage_id: string;
	entity_id: string;
	killer_id?: string;
}

export interface PlayerRespawnedPayload {
	stage_id: string;
	character_id: string;
	entity_id: string;
	position: Vec3Payload;
	rotation: QuatPayload;
}

export interface PlayerResourcesPayload {
	stage_id: string;
	entity_id: string;
	stamina?: ResourceSnapshot;
}

export interface AttackStartedPayload {
	stage_id: string;
	attacker_id: string;
	target_id: string;
}

export interface AttackExecutedPayload {
	stage_id: string;
	attacker_id: string;
	target_id: string;
	damage: number;
}

export interface AttackStoppedPayload {
	stage_id: string;
	attacker_id: string;
	target_id: string;
}

export interface ChatEventPayload {
	stage_id: string;
	character_id: string;
	player_name: string;
	text: string;
}

export interface ErrorPayload {
	code: number;
	message: string;
}

export interface ItemSummarySnapshot {
	definition_id: string;
	instance_id?: string;
	name: string;
	category?: string;
	type: string;
	slot: string;
	weight: number;
	max_stack: number;
	value: number;
	quantity: number;
	description?: string;
	base_damage?: number;
	mitigation?: number;
}

export interface InventorySlotSnapshot {
	slot: number;
	item: ItemSummarySnapshot;
}

export interface PlayerInventoryPayload {
	stage_id: string;
	entity_id: string;
	gold: number;
	capacity: number;
	slots: InventorySlotSnapshot[];
	equipment: Record<string, ItemSummarySnapshot>;
}

export interface InventoryEquipPayload {
	slot: number;
}

export interface InventoryUnequipPayload {
	slot: string;
}

export interface ContainerTakePayload {
	target_id: string;
	slot: number;
}

export interface ContainerResponsePayload {
	target_id: string;
	name: string;
	items: InventorySlotSnapshot[];
}

export interface MerchantBuyPayload {
	target_id: string;
	item_id: string;
	quantity: number;
}

export interface MerchantSellPayload {
	target_id: string;
	slot: number;
	quantity: number;
}

export interface MerchantOfferSnapshot {
	item: ItemSummarySnapshot;
	price: number;
	stock: number;
}

export interface MerchantCatalogPayload {
	target_id: string;
	name: string;
	offers: MerchantOfferSnapshot[];
}

// --- Discriminated envelopes ---

export type ClientRequest =
	| {
			type: 'request';
			action: typeof Action.Handshake;
			request_id?: string;
			payload: HandshakeRequestPayload;
	  }
	| {
			type: 'request';
			action: typeof Action.StageLoaded;
			request_id?: string;
			payload: StageLoadedPayload;
	  }
	| {
			type: 'request';
			action: typeof Action.PlayerMove;
			request_id?: string;
			payload: MoveRequestPayload;
	  }
	| {
			type: 'request';
			action: typeof Action.ChatMessage;
			request_id?: string;
			payload: ChatSendPayload;
	  }
	| {
			type: 'request';
			action: InteractAction;
			request_id?: string;
			payload: InteractRequestPayload;
	  }
	| {
			type: 'request';
			action: typeof Action.InventoryEquip;
			request_id?: string;
			payload: InventoryEquipPayload;
	  }
	| {
			type: 'request';
			action: typeof Action.InventoryUnequip;
			request_id?: string;
			payload: InventoryUnequipPayload;
	  }
	| {
			type: 'request';
			action: typeof Action.ContainerTake;
			request_id?: string;
			payload: ContainerTakePayload;
	  }
	| {
			type: 'request';
			action: typeof Action.MerchantOpen;
			request_id?: string;
			payload: InteractRequestPayload;
	  }
	| {
			type: 'request';
			action: typeof Action.MerchantBuy;
			request_id?: string;
			payload: MerchantBuyPayload;
	  }
	| {
			type: 'request';
			action: typeof Action.MerchantSell;
			request_id?: string;
			payload: MerchantSellPayload;
	  };

export type ServerMessage =
	| {
			type: 'response';
			action: typeof Action.Handshake;
			request_id?: string;
			payload: HandshakeResponsePayload;
	  }
	| {
			type: 'response';
			action: typeof Action.PlayerMove;
			request_id?: string;
			payload: MoveResponsePayload;
	  }
	| {
			type: 'event';
			action: typeof Action.StageLoad;
			request_id?: string;
			payload: LoadStagePayload;
	  }
	| {
			type: 'event';
			action: typeof Action.Snapshot;
			request_id?: string;
			payload: StageSnapshotPayload;
	  }
	| {
			type: 'event';
			action: typeof Action.PlayerJoined;
			request_id?: string;
			payload: PlayerJoinedPayload;
	  }
	| {
			type: 'event';
			action: typeof Action.PlayerLeft;
			request_id?: string;
			payload: PlayerLeftPayload;
	  }
	| {
			type: 'event';
			action: typeof Action.EntityDied;
			request_id?: string;
			payload: EntityDiedPayload;
	  }
	| {
			type: 'event';
			action: typeof Action.PlayerRespawned;
			request_id?: string;
			payload: PlayerRespawnedPayload;
	  }
	| {
			type: 'event';
			action: typeof Action.PlayerResources;
			request_id?: string;
			payload: PlayerResourcesPayload;
	  }
	| {
			type: 'event';
			action: typeof Action.PlayerInventory;
			request_id?: string;
			payload: PlayerInventoryPayload;
	  }
	| {
			type: 'response';
			action: typeof Action.ContainerOpen | typeof Action.ContainerTake;
			request_id?: string;
			payload: ContainerResponsePayload;
	  }
	| {
			type: 'event';
			action: typeof Action.MerchantCatalog;
			request_id?: string;
			payload: MerchantCatalogPayload;
	  }
	| {
			type: 'event';
			action: typeof Action.AttackStarted;
			request_id?: string;
			payload: AttackStartedPayload;
	  }
	| {
			type: 'event';
			action: typeof Action.AttackExecuted;
			request_id?: string;
			payload: AttackExecutedPayload;
	  }
	| {
			type: 'event';
			action: typeof Action.AttackStopped;
			request_id?: string;
			payload: AttackStoppedPayload;
	  }
	| {
			type: 'event';
			action: typeof Action.ChatMessage;
			request_id?: string;
			payload: ChatEventPayload;
	  }
	| {
			type: 'response';
			action: Exclude<InteractAction, typeof Action.ContainerOpen>;
			request_id?: string;
			payload: InteractResponsePayload;
	  }
	| {
			type: 'response' | 'event';
			action: typeof Action.Error;
			request_id?: string;
			payload: ErrorPayload;
	  };

export function encodeClientRequest(msg: ClientRequest): string {
	return JSON.stringify(msg);
}

function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function isFiniteNumber(value: unknown): value is number {
	return typeof value === 'number' && Number.isFinite(value);
}

function isNonEmptyString(value: unknown): value is string {
	return typeof value === 'string' && value.trim().length > 0;
}

function isVec3(value: unknown): value is Vec3Payload {
	if (!isRecord(value)) return false;
	return isFiniteNumber(value.x) && isFiniteNumber(value.y) && isFiniteNumber(value.z);
}

function isQuat(value: unknown): value is QuatPayload {
	if (!isRecord(value)) return false;
	return (
		isFiniteNumber(value.x) &&
		isFiniteNumber(value.y) &&
		isFiniteNumber(value.z) &&
		isFiniteNumber(value.w)
	);
}

function isInteractableSnapshot(value: unknown): value is InteractableSnapshot {
	if (!isRecord(value)) return false;
	return (
		isNonEmptyString(value.action) &&
		isNonEmptyString(value.label) &&
		isFiniteNumber(value.range) &&
		value.range > 0
	);
}

function isDoorSnapshot(value: unknown): value is DoorSnapshot {
	if (!isRecord(value)) return false;
	return typeof value.is_open === 'boolean';
}

function isHealthSnapshot(value: unknown): value is HealthSnapshot {
	if (!isRecord(value)) return false;
	return (
		isFiniteNumber(value.current) &&
		isFiniteNumber(value.maximum) &&
		value.current >= 0 &&
		value.maximum >= 0
	);
}

function isResourceSnapshot(value: unknown): value is ResourceSnapshot {
	if (!isRecord(value)) return false;
	return (
		isFiniteNumber(value.current) &&
		isFiniteNumber(value.maximum) &&
		value.current >= 0 &&
		value.maximum >= 0
	);
}

function isItemSummarySnapshot(value: unknown): value is ItemSummarySnapshot {
	if (!isRecord(value)) return false;
	return (
		isNonEmptyString(value.definition_id) &&
		(value.instance_id === undefined || typeof value.instance_id === 'string') &&
		typeof value.name === 'string' &&
		(value.category === undefined || typeof value.category === 'string') &&
		typeof value.type === 'string' &&
		typeof value.slot === 'string' &&
		isFiniteNumber(value.weight) &&
		value.weight >= 0 &&
		isFiniteNumber(value.max_stack) &&
		value.max_stack >= 1 &&
		isFiniteNumber(value.value) &&
		value.value >= 0 &&
		isFiniteNumber(value.quantity) &&
		value.quantity >= 1 &&
		(value.description === undefined || typeof value.description === 'string') &&
		(value.base_damage === undefined || isFiniteNumber(value.base_damage)) &&
		(value.mitigation === undefined || isFiniteNumber(value.mitigation))
	);
}

function isInventorySlotSnapshot(value: unknown): value is InventorySlotSnapshot {
	if (!isRecord(value)) return false;
	return (
		typeof value.slot === 'number' &&
		Number.isInteger(value.slot) &&
		value.slot >= 0 &&
		isItemSummarySnapshot(value.item)
	);
}

function isMerchantOfferSnapshot(value: unknown): value is MerchantOfferSnapshot {
	if (!isRecord(value)) return false;
	return (
		isItemSummarySnapshot(value.item) &&
		isFiniteNumber(value.price) &&
		value.price >= 0 &&
		typeof value.stock === 'number' &&
		Number.isInteger(value.stock) &&
		value.stock >= -1
	);
}

function isEntitySnapshot(value: unknown): value is EntitySnapshot {
	if (!isRecord(value)) return false;
	return (
		typeof value.id === 'string' &&
		typeof value.kind === 'string' &&
		(value.archetype_id === undefined || typeof value.archetype_id === 'string') &&
		(value.item_id === undefined || typeof value.item_id === 'string') &&
		(value.quantity === undefined ||
			(typeof value.quantity === 'number' &&
				Number.isInteger(value.quantity) &&
				value.quantity > 0)) &&
		(value.name === undefined || typeof value.name === 'string') &&
		isVec3(value.position) &&
		isQuat(value.rotation) &&
		(value.health === undefined || isHealthSnapshot(value.health)) &&
		(value.interactable === undefined || isInteractableSnapshot(value.interactable)) &&
		(value.door === undefined || isDoorSnapshot(value.door))
	);
}

/**
 * Parses and validates a raw JSON string received from the server.
 * Returns null if the message is malformed or does not match a known server
 * response/event shape.
 */
export function parseServerMessage(raw: string): ServerMessage | null {
	let parsed: unknown;
	try {
		parsed = JSON.parse(raw);
	} catch {
		return null;
	}

	if (
		!isRecord(parsed) ||
		(parsed.type !== 'response' && parsed.type !== 'event') ||
		typeof parsed.action !== 'string' ||
		!isRecord(parsed.payload)
	) {
		return null;
	}
	if (parsed.request_id !== undefined && typeof parsed.request_id !== 'string') {
		return null;
	}

	const reqId = parsed.request_id;
	const p = parsed.payload;

	switch (parsed.action) {
		case Action.Handshake:
			if (
				parsed.type !== 'response' ||
				typeof p.success !== 'boolean' ||
				typeof p.protocol_version !== 'string' ||
				!isFiniteNumber(p.tick_rate_hz)
			) {
				return null;
			}
			return {
				type: 'response',
				action: Action.Handshake,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: {
					success: p.success,
					protocol_version: p.protocol_version,
					tick_rate_hz: p.tick_rate_hz
				}
			};

		case Action.StageLoad:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				typeof p.stage_name !== 'string'
			) {
				return null;
			}
			return {
				type: 'event',
				action: Action.StageLoad,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: { stage_id: p.stage_id, stage_name: p.stage_name }
			};

		case Action.Snapshot:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				!isFiniteNumber(p.tick) ||
				!Array.isArray(p.entities) ||
				!p.entities.every(isEntitySnapshot) ||
				(p.local_entity_id !== undefined && !isNonEmptyString(p.local_entity_id))
			) {
				return null;
			}
			return {
				type: 'event',
				action: Action.Snapshot,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: {
					stage_id: p.stage_id,
					tick: p.tick,
					entities: p.entities,
					...(p.local_entity_id !== undefined ? { local_entity_id: p.local_entity_id } : {})
				}
			};

		case Action.PlayerJoined:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				typeof p.character_id !== 'string' ||
				typeof p.player_name !== 'string' ||
				!isEntitySnapshot(p.entity)
			) {
				return null;
			}
			return {
				type: 'event',
				action: Action.PlayerJoined,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: {
					stage_id: p.stage_id,
					character_id: p.character_id,
					player_name: p.player_name,
					entity: p.entity
				}
			};

		case Action.PlayerLeft:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				typeof p.character_id !== 'string' ||
				typeof p.entity_id !== 'string'
			) {
				return null;
			}
			return {
				type: 'event',
				action: Action.PlayerLeft,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: {
					stage_id: p.stage_id,
					character_id: p.character_id,
					entity_id: p.entity_id
				}
			};

		case Action.EntityDied:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				!isNonEmptyString(p.entity_id) ||
				(p.killer_id !== undefined && !isNonEmptyString(p.killer_id))
			) {
				return null;
			}
			return {
				type: 'event',
				action: Action.EntityDied,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: {
					stage_id: p.stage_id,
					entity_id: p.entity_id,
					...(p.killer_id !== undefined ? { killer_id: p.killer_id } : {})
				}
			};

		case Action.PlayerRespawned:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				!isNonEmptyString(p.character_id) ||
				!isNonEmptyString(p.entity_id) ||
				!isVec3(p.position) ||
				!isQuat(p.rotation)
			) {
				return null;
			}
			return {
				type: 'event',
				action: Action.PlayerRespawned,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: {
					stage_id: p.stage_id,
					character_id: p.character_id,
					entity_id: p.entity_id,
					position: p.position,
					rotation: p.rotation
				}
			};

		case Action.PlayerResources:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				!isNonEmptyString(p.entity_id) ||
				(p.stamina !== undefined && !isResourceSnapshot(p.stamina))
			) {
				return null;
			}
			return {
				type: 'event',
				action: Action.PlayerResources,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: {
					stage_id: p.stage_id,
					entity_id: p.entity_id,
					...(p.stamina !== undefined ? { stamina: p.stamina } : {})
				}
			};

		case Action.PlayerInventory:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				!isNonEmptyString(p.entity_id) ||
				!isFiniteNumber(p.gold) ||
				p.gold < 0 ||
				typeof p.capacity !== 'number' ||
				!Number.isInteger(p.capacity) ||
				p.capacity < 0 ||
				!Array.isArray(p.slots) ||
				!p.slots.every(isInventorySlotSnapshot) ||
				!isRecord(p.equipment) ||
				!Object.values(p.equipment).every(isItemSummarySnapshot)
			) {
				return null;
			}
			return {
				type: 'event',
				action: Action.PlayerInventory,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: {
					stage_id: p.stage_id,
					entity_id: p.entity_id,
					gold: p.gold,
					capacity: p.capacity,
					slots: p.slots,
					equipment: p.equipment as Record<string, ItemSummarySnapshot>
				}
			};

		case Action.ContainerOpen:
		case Action.ContainerTake:
			if (
				parsed.type !== 'response' ||
				!isNonEmptyString(p.target_id) ||
				typeof p.name !== 'string' ||
				!Array.isArray(p.items) ||
				!p.items.every(isInventorySlotSnapshot)
			) {
				return null;
			}
			return {
				type: 'response',
				action: parsed.action,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: {
					target_id: p.target_id,
					name: p.name,
					items: p.items
				}
			};

		case Action.MerchantCatalog:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.target_id) ||
				typeof p.name !== 'string' ||
				!Array.isArray(p.offers) ||
				!p.offers.every(isMerchantOfferSnapshot)
			) {
				return null;
			}
			return {
				type: 'event',
				action: Action.MerchantCatalog,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: {
					target_id: p.target_id,
					name: p.name,
					offers: p.offers
				}
			};

		case Action.AttackStarted:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				!isNonEmptyString(p.attacker_id) ||
				!isNonEmptyString(p.target_id)
			) {
				return null;
			}
			return {
				type: 'event',
				action: Action.AttackStarted,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: {
					stage_id: p.stage_id,
					attacker_id: p.attacker_id,
					target_id: p.target_id
				}
			};

		case Action.AttackExecuted:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				!isNonEmptyString(p.attacker_id) ||
				!isNonEmptyString(p.target_id) ||
				!isFiniteNumber(p.damage) ||
				p.damage < 0
			) {
				return null;
			}
			return {
				type: 'event',
				action: Action.AttackExecuted,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: {
					stage_id: p.stage_id,
					attacker_id: p.attacker_id,
					target_id: p.target_id,
					damage: p.damage
				}
			};

		case Action.AttackStopped:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				!isNonEmptyString(p.attacker_id) ||
				!isNonEmptyString(p.target_id)
			) {
				return null;
			}
			return {
				type: 'event',
				action: Action.AttackStopped,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: {
					stage_id: p.stage_id,
					attacker_id: p.attacker_id,
					target_id: p.target_id
				}
			};

		case Action.ChatMessage:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				typeof p.character_id !== 'string' ||
				typeof p.player_name !== 'string' ||
				typeof p.text !== 'string'
			) {
				return null;
			}
			return {
				type: 'event',
				action: Action.ChatMessage,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: {
					stage_id: p.stage_id,
					character_id: p.character_id,
					player_name: p.player_name,
					text: p.text
				}
			};

		case Action.PlayerMove:
			if (parsed.type !== 'response' || typeof p.success !== 'boolean') {
				return null;
			}
			return {
				type: 'response',
				action: Action.PlayerMove,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: { success: p.success }
			};

		case Action.DoorOpen:
		case Action.DoorClose:
		case Action.NPCTalk:
		case Action.TargetAttack:
		case Action.ItemPickup:
			if (
				parsed.type !== 'response' ||
				!isNonEmptyString(p.target_id) ||
				typeof p.success !== 'boolean' ||
				(p.message !== undefined && typeof p.message !== 'string')
			) {
				return null;
			}
			return {
				type: 'response',
				action: parsed.action,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: {
					target_id: p.target_id,
					success: p.success,
					...(p.message !== undefined ? { message: p.message } : {})
				}
			};

		case Action.Error:
			if (!isFiniteNumber(p.code) || typeof p.message !== 'string') {
				return null;
			}
			return {
				type: parsed.type,
				action: Action.Error,
				...(reqId !== undefined ? { request_id: reqId } : {}),
				payload: { code: p.code, message: p.message }
			};

		default:
			return null;
	}
}
