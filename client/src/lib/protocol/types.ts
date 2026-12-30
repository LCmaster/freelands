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

export interface CharacterAppearanceSnapshot {
	body: string;
	skin_color: string;
	hair: string;
	hair_color: string;
	beard: boolean;
	outfit: string;
	outfit_color: string;
	accent_color: string;
	pauldron: boolean;
	hood: boolean;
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
	appearance?: CharacterAppearanceSnapshot;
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
	y?: number;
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

export interface DialogueChooseRequestPayload {
	session_id: string;
	npc_id: string;
	node_id: string;
	response_id: string;
}

export interface DialogueCloseRequestPayload {
	session_id: string;
}

export interface DialogueResponseOptionSnapshot {
	id: string;
	text: string;
}

export interface DialogueStatePayload {
	session_id: string;
	npc_id: string;
	npc_name: string;
	node_id: string;
	text: string;
	responses: DialogueResponseOptionSnapshot[];
	is_terminal: boolean;
}

export interface DialogueEndedPayload {
	session_id: string;
	reason: string;
}

export interface QuestActionRequestPayload {
	quest_id: string;
}

export interface QuestObjectiveSnapshot {
	id: string;
	type: string;
	description: string;
	current: number;
	required: number;
	completed: boolean;
}

export interface QuestRewardSnapshot {
	item_def_id: string;
	name: string;
	quantity: number;
}

export interface QuestEntrySnapshot {
	quest_id: string;
	title: string;
	description: string;
	status: 'active' | 'completed' | 'abandoned';
	repeatable: boolean;
	reward_granted: boolean;
	can_complete: boolean;
	objectives: QuestObjectiveSnapshot[];
	rewards: QuestRewardSnapshot[];
}

export interface QuestStatePayload {
	quests: QuestEntrySnapshot[];
}

export interface QuestUpdatedPayload {
	quest: QuestEntrySnapshot;
}

export interface QuestCompletedPayload {
	quest: QuestEntrySnapshot;
}

export interface QuestAbandonedPayload {
	quest_id: string;
	quest: QuestEntrySnapshot;
}

// --- Server -> Client response & event payloads ---

export interface HandshakeResponsePayload {
	success: boolean;
	protocol_version: string;
	tick_rate_hz: number;
}

export interface StageBoundsPayload {
	min_x: number;
	max_x: number;
	min_z: number;
	max_z: number;
}

export interface StageCameraPayload {
	offset?: [number, number, number];
	view_span?: number;
	near?: number;
	far?: number;
	min_zoom?: number;
	max_zoom?: number;
	shadow_extent?: number;
}

export interface StagePointLightPayload {
	position: [number, number, number];
	color: string;
	intensity: number;
	distance?: number;
	decay?: number;
}

export interface StageLightingPayload {
	hemisphere_sky?: string;
	hemisphere_ground?: string;
	hemisphere_intensity?: number;
	directional_color?: string;
	directional_intensity?: number;
	directional_offset?: [number, number, number];
	point_lights?: StagePointLightPayload[];
}

export interface StageBloomPayload {
	enabled: boolean;
	threshold: number;
	strength: number;
	radius: number;
}

export interface StageFogPayload {
	color: string;
	near: number;
	far: number;
}

export interface StageAtmospherePayload {
	tone_mapping_exposure?: number;
	environment_intensity?: number;
	fog?: StageFogPayload;
	bloom?: StageBloomPayload;
}

export interface StagePresentationPayload {
	background_color?: string;
	hide_authored_shells?: boolean;
	camera?: StageCameraPayload;
	lighting?: StageLightingPayload;
	atmosphere?: StageAtmospherePayload;
}

export interface LoadStagePayload {
	stage_id: string;
	stage_name: string;
	stage_slug?: string;
	bounds?: StageBoundsPayload;
	visual_asset?: string;
	presentation?: StagePresentationPayload;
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
	focus?: ResourceSnapshot;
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

export interface TechniqueDiscoverRequestPayload {
	technique_id: string;
}

export interface TechniqueDiscoverResponsePayload {
	technique_id: string;
	success: boolean;
}

export interface LoadoutUpdateRequestPayload {
	technique_ids: string[];
}

export interface LoadoutUpdateResponsePayload {
	success: boolean;
	loadout: string[];
}

export interface TechniqueToggleRequestPayload {
	technique_id: string;
	active: boolean;
}

export interface TechniqueToggleResponsePayload {
	technique_id: string;
	active: boolean;
}

export interface TechniqueUseRequestPayload {
	technique_id: string;
}

export interface TechniqueUseResponsePayload {
	technique_id: string;
	queued?: boolean;
	active?: boolean;
	cooldown_ms?: number;
	restored_health?: number;
}

export interface MasteryEffectSnapshot {
	label: string;
	qualitative?: boolean;
	endpoints_pending?: boolean;
	current_percent?: number;
	max_percent?: number;
}

export interface DisciplineMasterySnapshot {
	discipline_id: string;
	primary: MasteryEffectSnapshot;
	secondary: MasteryEffectSnapshot;
}

export interface EquippedTechniqueStatusSnapshot {
	technique_id: string;
	usable: boolean;
	unavailable_reason?: string;
	sustained_active?: boolean;
}

export interface DisciplineMetaSnapshot {
	id: string;
	name: string;
	description: string;
	left_id: string;
	right_id: string;
}

export interface SeamDefSnapshot {
	id: string;
	left_id: string;
	right_id: string;
	archetype_name: string;
	theme: string;
}

export interface DisciplineRequirementSnapshot {
	discipline_id: string;
	min_proficiency: number;
}

export interface DisciplineAllocationSnapshot {
	discipline_id: string;
	amount: number;
}

export interface TechniqueDefSnapshot {
	id: string;
	name: string;
	short_summary?: string;
	description: string;
	stratum?: string;
	seam_id?: string;
	discipline_ids: string[];
	discipline_requirements: DisciplineRequirementSnapshot[];
	prerequisite_technique_ids: string[];
	related_technique_ids?: string[];
	lifecycle: string;
	resource: string;
	resource_cost?: number;
	cooldown_ms?: number;
	global_cost: number;
	discipline_allocations: DisciplineAllocationSnapshot[];
	required_weapon_disciplines?: string[];
	effect_kind?: string;
	effect_summary?: string;
	effect_defined: boolean;
}

export interface ProgressionCatalogSnapshot {
	disciplines: DisciplineMetaSnapshot[];
	seams: SeamDefSnapshot[];
	techniques: TechniqueDefSnapshot[];
}

export interface PlayerProgressionPayload {
	stage_id: string;
	entity_id: string;
	proficiencies: Record<string, number>;
	highest_stratum: string;
	global_capacity: number;
	masteries: DisciplineMasterySnapshot[];
	discovered_techniques: string[];
	loadout: string[];
	equipped_status: EquippedTechniqueStatusSnapshot[];
	at_place_of_contemplation: boolean;
	queued_technique_id?: string;
	cooldowns_ms?: Record<string, number>;
	catalog?: ProgressionCatalogSnapshot;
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
			action: typeof Action.DialogueChoose;
			request_id?: string;
			payload: DialogueChooseRequestPayload;
	  }
	| {
			type: 'request';
			action: typeof Action.DialogueClose;
			request_id?: string;
			payload: DialogueCloseRequestPayload;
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
	  }
	| {
			type: 'request';
			action: typeof Action.TechniqueDiscover;
			request_id?: string;
			payload: TechniqueDiscoverRequestPayload;
	  }
	| {
			type: 'request';
			action: typeof Action.LoadoutUpdate;
			request_id?: string;
			payload: LoadoutUpdateRequestPayload;
	  }
	| {
			type: 'request';
			action: typeof Action.TechniqueToggle;
			request_id?: string;
			payload: TechniqueToggleRequestPayload;
	  }
	| {
			type: 'request';
			action: typeof Action.TechniqueUse;
			request_id?: string;
			payload: TechniqueUseRequestPayload;
	  }
	| {
			type: 'request';
			action: typeof Action.QuestAccept | typeof Action.QuestAbandon | typeof Action.QuestComplete;
			request_id?: string;
			payload: QuestActionRequestPayload;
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
			type: 'event';
			action: typeof Action.PlayerProgression;
			request_id?: string;
			payload: PlayerProgressionPayload;
	  }
	| {
			type: 'response';
			action: typeof Action.TechniqueDiscover;
			request_id?: string;
			payload: TechniqueDiscoverResponsePayload;
	  }
	| {
			type: 'response';
			action: typeof Action.LoadoutUpdate;
			request_id?: string;
			payload: LoadoutUpdateResponsePayload;
	  }
	| {
			type: 'response';
			action: typeof Action.TechniqueToggle;
			request_id?: string;
			payload: TechniqueToggleResponsePayload;
	  }
	| {
			type: 'response';
			action: typeof Action.TechniqueUse;
			request_id?: string;
			payload: TechniqueUseResponsePayload;
	  }
	| {
			type: 'event';
			action: typeof Action.DialogueState;
			request_id?: string;
			payload: DialogueStatePayload;
	  }
	| {
			type: 'event';
			action: typeof Action.DialogueEnded;
			request_id?: string;
			payload: DialogueEndedPayload;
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
			type: 'event';
			action: typeof Action.QuestState;
			request_id?: string;
			payload: QuestStatePayload;
	  }
	| {
			type: 'event';
			action: typeof Action.QuestUpdated;
			request_id?: string;
			payload: QuestUpdatedPayload;
	  }
	| {
			type: 'event';
			action: typeof Action.QuestCompleted;
			request_id?: string;
			payload: QuestCompletedPayload;
	  }
	| {
			type: 'event';
			action: typeof Action.QuestAbandoned;
			request_id?: string;
			payload: QuestAbandonedPayload;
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
