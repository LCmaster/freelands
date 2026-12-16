import { Action, type InteractAction } from './actions';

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
	might_scaling?: number;
	attack_interval_ms?: number;
	range?: number;
	mitigation?: number;
	restore_health?: number;
	restore_stamina?: number;
	cooldown_ms?: number;
}

export interface InventorySlotSnapshot {
	slot: number;
	item: ItemSummarySnapshot;
}

export interface PlayerInventoryPayload {
	stage_id: string;
	entity_id: string;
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

export interface InventoryUsePayload {
	slot: number;
}

export interface InventoryUseResponsePayload {
	slot: number;
	item_id: string;
	health_restored?: number;
	stamina_restored?: number;
	cooldown_ms?: number;
}

export interface InventoryDropPayload {
	slot: number;
	quantity?: number;
}

export interface InventoryDropResponsePayload {
	slot: number;
	item_id: string;
	quantity: number;
	bag_id: string;
}

export interface ContainerTakePayload {
	target_id: string;
	slot: number;
	quantity?: number;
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

export interface MerchantResponsePayload {
	target_id: string;
	name: string;
	greeting?: string;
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
			action: typeof Action.InventoryUse;
			request_id?: string;
			payload: InventoryUsePayload;
	  }
	| {
			type: 'request';
			action: typeof Action.InventoryDrop;
			request_id?: string;
			payload: InventoryDropPayload;
	  }
	| {
			type: 'request';
			action: typeof Action.ContainerTake;
			request_id?: string;
			payload: ContainerTakePayload;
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
			type: 'response';
			action: typeof Action.InventoryUse;
			request_id?: string;
			payload: InventoryUseResponsePayload;
	  }
	| {
			type: 'response';
			action: typeof Action.InventoryDrop;
			request_id?: string;
			payload: InventoryDropResponsePayload;
	  }
	| {
			type: 'response';
			action: typeof Action.MerchantOpen | typeof Action.MerchantBuy;
			request_id?: string;
			payload: MerchantResponsePayload;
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
			action: Exclude<InteractAction, typeof Action.ContainerOpen | typeof Action.MerchantOpen>;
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
