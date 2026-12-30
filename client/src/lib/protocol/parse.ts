import { Action } from './actions';
import {
	isDialogueResponseOptionSnapshot,
	isDisciplineMasterySnapshot,
	isEntitySnapshot,
	isEquippedTechniqueStatusSnapshot,
	isFiniteNumber,
	isInventorySlotSnapshot,
	isItemSummarySnapshot,
	isMerchantOfferSnapshot,
	isNonEmptyString,
	isNonNegativeInt,
	isPositiveInt,
	isQuat,
	isQuestEntrySnapshot,
	isRecord,
	isResourceSnapshot,
	isStageBounds,
	isStagePresentationPayload,
	isStringArray,
	isVec3
} from './guards';
import type { ItemSummarySnapshot, ServerMessage } from './types';

function withReqId<T extends ServerMessage>(msg: T, reqId: string | undefined): T {
	return reqId !== undefined ? { ...msg, request_id: reqId } : msg;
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
			return withReqId(
				{
					type: 'response',
					action: Action.Handshake,
					payload: {
						success: p.success,
						protocol_version: p.protocol_version,
						tick_rate_hz: p.tick_rate_hz
					}
				},
				reqId
			);

		case Action.StageLoad:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				typeof p.stage_name !== 'string' ||
				(p.stage_slug !== undefined && !isNonEmptyString(p.stage_slug)) ||
				(p.bounds !== undefined && !isStageBounds(p.bounds)) ||
				(p.visual_asset !== undefined && !isNonEmptyString(p.visual_asset)) ||
				(p.presentation !== undefined && !isStagePresentationPayload(p.presentation))
			) {
				return null;
			}
			return withReqId(
				{
					type: 'event',
					action: Action.StageLoad,
					payload: {
						stage_id: p.stage_id,
						stage_name: p.stage_name,
						...(p.stage_slug !== undefined ? { stage_slug: p.stage_slug } : {}),
						...(p.bounds !== undefined ? { bounds: p.bounds } : {}),
						...(p.visual_asset !== undefined ? { visual_asset: p.visual_asset } : {}),
						...(p.presentation !== undefined ? { presentation: p.presentation } : {})
					}
				},
				reqId
			);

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
			return withReqId(
				{
					type: 'event',
					action: Action.Snapshot,
					payload: {
						stage_id: p.stage_id,
						tick: p.tick,
						entities: p.entities,
						...(p.local_entity_id !== undefined ? { local_entity_id: p.local_entity_id } : {})
					}
				},
				reqId
			);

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
			return withReqId(
				{
					type: 'event',
					action: Action.PlayerJoined,
					payload: {
						stage_id: p.stage_id,
						character_id: p.character_id,
						player_name: p.player_name,
						entity: p.entity
					}
				},
				reqId
			);

		case Action.PlayerLeft:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				typeof p.character_id !== 'string' ||
				typeof p.entity_id !== 'string'
			) {
				return null;
			}
			return withReqId(
				{
					type: 'event',
					action: Action.PlayerLeft,
					payload: {
						stage_id: p.stage_id,
						character_id: p.character_id,
						entity_id: p.entity_id
					}
				},
				reqId
			);

		case Action.EntityDied:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				!isNonEmptyString(p.entity_id) ||
				(p.killer_id !== undefined && !isNonEmptyString(p.killer_id))
			) {
				return null;
			}
			return withReqId(
				{
					type: 'event',
					action: Action.EntityDied,
					payload: {
						stage_id: p.stage_id,
						entity_id: p.entity_id,
						...(p.killer_id !== undefined ? { killer_id: p.killer_id } : {})
					}
				},
				reqId
			);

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
			return withReqId(
				{
					type: 'event',
					action: Action.PlayerRespawned,
					payload: {
						stage_id: p.stage_id,
						character_id: p.character_id,
						entity_id: p.entity_id,
						position: p.position,
						rotation: p.rotation
					}
				},
				reqId
			);

		case Action.PlayerResources:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				!isNonEmptyString(p.entity_id) ||
				(p.stamina !== undefined && !isResourceSnapshot(p.stamina)) ||
				(p.focus !== undefined && !isResourceSnapshot(p.focus))
			) {
				return null;
			}
			return withReqId(
				{
					type: 'event',
					action: Action.PlayerResources,
					payload: {
						stage_id: p.stage_id,
						entity_id: p.entity_id,
						...(p.stamina !== undefined ? { stamina: p.stamina } : {}),
						...(p.focus !== undefined ? { focus: p.focus } : {})
					}
				},
				reqId
			);

		case Action.PlayerInventory:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				!isNonEmptyString(p.entity_id) ||
				!isNonNegativeInt(p.capacity) ||
				!Array.isArray(p.slots) ||
				!p.slots.every(isInventorySlotSnapshot) ||
				!isRecord(p.equipment) ||
				!Object.values(p.equipment).every(isItemSummarySnapshot)
			) {
				return null;
			}
			return withReqId(
				{
					type: 'event',
					action: Action.PlayerInventory,
					payload: {
						stage_id: p.stage_id,
						entity_id: p.entity_id,
						capacity: p.capacity,
						slots: p.slots,
						equipment: p.equipment as Record<string, ItemSummarySnapshot>
					}
				},
				reqId
			);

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
			return withReqId(
				{
					type: 'response',
					action: parsed.action,
					payload: {
						target_id: p.target_id,
						name: p.name,
						items: p.items
					}
				},
				reqId
			);

		case Action.InventoryUse:
			if (
				parsed.type !== 'response' ||
				!isNonNegativeInt(p.slot) ||
				!isNonEmptyString(p.item_id) ||
				(p.health_restored !== undefined && !isFiniteNumber(p.health_restored)) ||
				(p.stamina_restored !== undefined && !isFiniteNumber(p.stamina_restored)) ||
				(p.cooldown_ms !== undefined && !isFiniteNumber(p.cooldown_ms))
			) {
				return null;
			}
			return withReqId(
				{
					type: 'response',
					action: Action.InventoryUse,
					payload: {
						slot: p.slot,
						item_id: p.item_id,
						...(p.health_restored !== undefined ? { health_restored: p.health_restored } : {}),
						...(p.stamina_restored !== undefined ? { stamina_restored: p.stamina_restored } : {}),
						...(p.cooldown_ms !== undefined ? { cooldown_ms: p.cooldown_ms } : {})
					}
				},
				reqId
			);

		case Action.InventoryDrop:
			if (
				parsed.type !== 'response' ||
				!isNonNegativeInt(p.slot) ||
				!isNonEmptyString(p.item_id) ||
				!isPositiveInt(p.quantity) ||
				!isNonEmptyString(p.bag_id)
			) {
				return null;
			}
			return withReqId(
				{
					type: 'response',
					action: Action.InventoryDrop,
					payload: {
						slot: p.slot,
						item_id: p.item_id,
						quantity: p.quantity,
						bag_id: p.bag_id
					}
				},
				reqId
			);

		case Action.MerchantOpen:
		case Action.MerchantBuy:
			if (
				parsed.type !== 'response' ||
				!isNonEmptyString(p.target_id) ||
				typeof p.name !== 'string' ||
				(p.greeting !== undefined && typeof p.greeting !== 'string') ||
				!Array.isArray(p.offers) ||
				!p.offers.every(isMerchantOfferSnapshot)
			) {
				return null;
			}
			return withReqId(
				{
					type: 'response',
					action: parsed.action,
					payload: {
						target_id: p.target_id,
						name: p.name,
						...(p.greeting !== undefined ? { greeting: p.greeting } : {}),
						offers: p.offers
					}
				},
				reqId
			);

		case Action.AttackStarted:
		case Action.AttackStopped:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				!isNonEmptyString(p.attacker_id) ||
				!isNonEmptyString(p.target_id)
			) {
				return null;
			}
			return withReqId(
				{
					type: 'event',
					action: parsed.action,
					payload: {
						stage_id: p.stage_id,
						attacker_id: p.attacker_id,
						target_id: p.target_id
					}
				},
				reqId
			);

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
			return withReqId(
				{
					type: 'event',
					action: Action.AttackExecuted,
					payload: {
						stage_id: p.stage_id,
						attacker_id: p.attacker_id,
						target_id: p.target_id,
						damage: p.damage
					}
				},
				reqId
			);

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
			return withReqId(
				{
					type: 'event',
					action: Action.ChatMessage,
					payload: {
						stage_id: p.stage_id,
						character_id: p.character_id,
						player_name: p.player_name,
						text: p.text
					}
				},
				reqId
			);

		case Action.PlayerMove:
			if (parsed.type !== 'response' || typeof p.success !== 'boolean') {
				return null;
			}
			return withReqId(
				{
					type: 'response',
					action: Action.PlayerMove,
					payload: { success: p.success }
				},
				reqId
			);

		case Action.DoorOpen:
		case Action.DoorClose:
		case Action.NPCTalk:
		case Action.TargetAttack:
		case Action.ItemPickup:
		case Action.ContemplationOpen:
			if (
				parsed.type !== 'response' ||
				!isNonEmptyString(p.target_id) ||
				typeof p.success !== 'boolean' ||
				(p.message !== undefined && typeof p.message !== 'string')
			) {
				return null;
			}
			return withReqId(
				{
					type: 'response',
					action: parsed.action,
					payload: {
						target_id: p.target_id,
						success: p.success,
						...(p.message !== undefined ? { message: p.message } : {})
					}
				},
				reqId
			);

		case Action.DialogueState:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.session_id) ||
				!isNonEmptyString(p.npc_id) ||
				typeof p.npc_name !== 'string' ||
				!isNonEmptyString(p.node_id) ||
				typeof p.text !== 'string' ||
				!Array.isArray(p.responses) ||
				!p.responses.every(isDialogueResponseOptionSnapshot) ||
				typeof p.is_terminal !== 'boolean'
			) {
				return null;
			}
			return withReqId(
				{
					type: 'event',
					action: Action.DialogueState,
					payload: {
						session_id: p.session_id,
						npc_id: p.npc_id,
						npc_name: p.npc_name,
						node_id: p.node_id,
						text: p.text,
						responses: p.responses,
						is_terminal: p.is_terminal
					}
				},
				reqId
			);

		case Action.DialogueEnded:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.session_id) ||
				!isNonEmptyString(p.reason)
			) {
				return null;
			}
			return withReqId(
				{
					type: 'event',
					action: Action.DialogueEnded,
					payload: {
						session_id: p.session_id,
						reason: p.reason
					}
				},
				reqId
			);

		case Action.PlayerProgression: {
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.stage_id) ||
				!isNonEmptyString(p.entity_id) ||
				!isRecord(p.proficiencies) ||
				!isNonEmptyString(p.highest_stratum) ||
				!isNonNegativeInt(p.global_capacity) ||
				!Array.isArray(p.masteries) ||
				!p.masteries.every(isDisciplineMasterySnapshot) ||
				!isStringArray(p.discovered_techniques) ||
				!isStringArray(p.loadout) ||
				!Array.isArray(p.equipped_status) ||
				!p.equipped_status.every(isEquippedTechniqueStatusSnapshot) ||
				typeof p.at_place_of_contemplation !== 'boolean'
			) {
				return null;
			}
			const profs: Record<string, number> = {};
			for (const [k, v] of Object.entries(p.proficiencies)) {
				if (!isNonNegativeInt(v)) return null;
				profs[k] = v;
			}
			let cooldownsMs: Record<string, number> | undefined;
			if (p.cooldowns_ms !== undefined) {
				if (!isRecord(p.cooldowns_ms)) return null;
				cooldownsMs = {};
				for (const [k, v] of Object.entries(p.cooldowns_ms)) {
					if (!isNonNegativeInt(v)) return null;
					cooldownsMs[k] = v;
				}
			}
			return withReqId(
				{
					type: 'event',
					action: Action.PlayerProgression,
					payload: {
						stage_id: p.stage_id,
						entity_id: p.entity_id,
						proficiencies: profs,
						highest_stratum: p.highest_stratum,
						global_capacity: p.global_capacity,
						masteries: p.masteries,
						discovered_techniques: p.discovered_techniques,
						loadout: p.loadout,
						equipped_status: p.equipped_status,
						at_place_of_contemplation: p.at_place_of_contemplation,
						...(typeof p.queued_technique_id === 'string' && p.queued_technique_id.length > 0
							? { queued_technique_id: p.queued_technique_id }
							: {}),
						...(cooldownsMs ? { cooldowns_ms: cooldownsMs } : {})
					}
				},
				reqId
			);
		}

		case Action.TechniqueDiscover:
			if (
				parsed.type !== 'response' ||
				!isNonEmptyString(p.technique_id) ||
				typeof p.success !== 'boolean'
			) {
				return null;
			}
			return withReqId(
				{
					type: 'response',
					action: Action.TechniqueDiscover,
					payload: { technique_id: p.technique_id, success: p.success }
				},
				reqId
			);

		case Action.LoadoutUpdate:
			if (
				parsed.type !== 'response' ||
				typeof p.success !== 'boolean' ||
				!isStringArray(p.loadout)
			) {
				return null;
			}
			return withReqId(
				{
					type: 'response',
					action: Action.LoadoutUpdate,
					payload: { success: p.success, loadout: p.loadout }
				},
				reqId
			);

		case Action.TechniqueToggle:
			if (
				parsed.type !== 'response' ||
				!isNonEmptyString(p.technique_id) ||
				typeof p.active !== 'boolean'
			) {
				return null;
			}
			return withReqId(
				{
					type: 'response',
					action: Action.TechniqueToggle,
					payload: { technique_id: p.technique_id, active: p.active }
				},
				reqId
			);

		case Action.TechniqueUse:
			if (parsed.type !== 'response' || !isNonEmptyString(p.technique_id)) {
				return null;
			}
			return withReqId(
				{
					type: 'response',
					action: Action.TechniqueUse,
					payload: {
						technique_id: p.technique_id,
						...(typeof p.queued === 'boolean' ? { queued: p.queued } : {}),
						...(typeof p.active === 'boolean' ? { active: p.active } : {}),
						...(isNonNegativeInt(p.cooldown_ms) ? { cooldown_ms: p.cooldown_ms } : {}),
						...(isNonNegativeInt(p.restored_health) ? { restored_health: p.restored_health } : {})
					}
				},
				reqId
			);

		case Action.QuestState:
			if (
				parsed.type !== 'event' ||
				!Array.isArray(p.quests) ||
				!p.quests.every(isQuestEntrySnapshot)
			) {
				return null;
			}
			return withReqId(
				{
					type: 'event',
					action: Action.QuestState,
					payload: { quests: p.quests }
				},
				reqId
			);

		case Action.QuestUpdated:
		case Action.QuestCompleted:
			if (parsed.type !== 'event' || !isQuestEntrySnapshot(p.quest)) {
				return null;
			}
			return withReqId(
				{
					type: 'event',
					action: parsed.action,
					payload: { quest: p.quest }
				},
				reqId
			);

		case Action.QuestAbandoned:
			if (
				parsed.type !== 'event' ||
				!isNonEmptyString(p.quest_id) ||
				!isQuestEntrySnapshot(p.quest)
			) {
				return null;
			}
			return withReqId(
				{
					type: 'event',
					action: Action.QuestAbandoned,
					payload: { quest_id: p.quest_id, quest: p.quest }
				},
				reqId
			);

		case Action.Error:
			if (!isFiniteNumber(p.code) || typeof p.message !== 'string') {
				return null;
			}
			return withReqId(
				{
					type: parsed.type,
					action: Action.Error,
					payload: { code: p.code, message: p.message }
				},
				reqId
			);

		default:
			return null;
	}
}
