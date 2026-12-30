import type {
	CharacterAppearanceSnapshot,
	DialogueResponseOptionSnapshot,
	DisciplineMasterySnapshot,
	DoorSnapshot,
	EntitySnapshot,
	EquippedTechniqueStatusSnapshot,
	HealthSnapshot,
	InteractableSnapshot,
	InventorySlotSnapshot,
	ItemSummarySnapshot,
	MasteryEffectSnapshot,
	MerchantOfferSnapshot,
	QuatPayload,
	QuestEntrySnapshot,
	QuestObjectiveSnapshot,
	QuestRewardSnapshot,
	ResourceSnapshot,
	StageAtmospherePayload,
	StageBloomPayload,
	StageBoundsPayload,
	StageCameraPayload,
	StageFogPayload,
	StageLightingPayload,
	StagePointLightPayload,
	StagePresentationPayload,
	Vec3Payload
} from './types';

export function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export function isFiniteNumber(value: unknown): value is number {
	return typeof value === 'number' && Number.isFinite(value);
}

export function isNonNegativeInt(value: unknown): value is number {
	return typeof value === 'number' && Number.isInteger(value) && value >= 0;
}

export function isPositiveInt(value: unknown): value is number {
	return typeof value === 'number' && Number.isInteger(value) && value > 0;
}

export function isNonEmptyString(value: unknown): value is string {
	return typeof value === 'string' && value.trim().length > 0;
}

export function isVec3(value: unknown): value is Vec3Payload {
	return (
		isRecord(value) && isFiniteNumber(value.x) && isFiniteNumber(value.y) && isFiniteNumber(value.z)
	);
}

export function isStageBounds(value: unknown): value is StageBoundsPayload {
	return (
		isRecord(value) &&
		isFiniteNumber(value.min_x) &&
		isFiniteNumber(value.max_x) &&
		isFiniteNumber(value.min_z) &&
		isFiniteNumber(value.max_z) &&
		value.min_x < value.max_x &&
		value.min_z < value.max_z
	);
}

export function isQuat(value: unknown): value is QuatPayload {
	return (
		isRecord(value) &&
		isFiniteNumber(value.x) &&
		isFiniteNumber(value.y) &&
		isFiniteNumber(value.z) &&
		isFiniteNumber(value.w)
	);
}

export function isInteractableSnapshot(value: unknown): value is InteractableSnapshot {
	return (
		isRecord(value) &&
		isNonEmptyString(value.action) &&
		isNonEmptyString(value.label) &&
		isFiniteNumber(value.range) &&
		value.range > 0
	);
}

export function isDoorSnapshot(value: unknown): value is DoorSnapshot {
	return isRecord(value) && typeof value.is_open === 'boolean';
}

export function isHealthSnapshot(value: unknown): value is HealthSnapshot {
	return (
		isRecord(value) &&
		isFiniteNumber(value.current) &&
		isFiniteNumber(value.maximum) &&
		value.current >= 0 &&
		value.maximum >= 0
	);
}

export function isResourceSnapshot(value: unknown): value is ResourceSnapshot {
	return (
		isRecord(value) &&
		isFiniteNumber(value.current) &&
		isFiniteNumber(value.maximum) &&
		value.current >= 0 &&
		value.maximum >= 0
	);
}

export function isItemSummarySnapshot(value: unknown): value is ItemSummarySnapshot {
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
		(value.might_scaling === undefined || isFiniteNumber(value.might_scaling)) &&
		(value.attack_interval_ms === undefined || isFiniteNumber(value.attack_interval_ms)) &&
		(value.range === undefined || isFiniteNumber(value.range)) &&
		(value.mitigation === undefined || isFiniteNumber(value.mitigation)) &&
		(value.restore_health === undefined || isFiniteNumber(value.restore_health)) &&
		(value.restore_stamina === undefined || isFiniteNumber(value.restore_stamina)) &&
		(value.cooldown_ms === undefined || isFiniteNumber(value.cooldown_ms))
	);
}

export function isInventorySlotSnapshot(value: unknown): value is InventorySlotSnapshot {
	return isRecord(value) && isNonNegativeInt(value.slot) && isItemSummarySnapshot(value.item);
}

export function isMerchantOfferSnapshot(value: unknown): value is MerchantOfferSnapshot {
	return (
		isRecord(value) &&
		isItemSummarySnapshot(value.item) &&
		isFiniteNumber(value.price) &&
		value.price >= 0 &&
		typeof value.stock === 'number' &&
		Number.isInteger(value.stock) &&
		value.stock >= -1
	);
}

export function isCharacterAppearanceSnapshot(
	value: unknown
): value is CharacterAppearanceSnapshot {
	if (!isRecord(value)) return false;
	return (
		isNonEmptyString(value.body) &&
		isNonEmptyString(value.skin_color) &&
		isNonEmptyString(value.hair) &&
		isNonEmptyString(value.hair_color) &&
		typeof value.beard === 'boolean' &&
		isNonEmptyString(value.outfit) &&
		isNonEmptyString(value.outfit_color) &&
		isNonEmptyString(value.accent_color) &&
		typeof value.pauldron === 'boolean' &&
		typeof value.hood === 'boolean'
	);
}

export function isEntitySnapshot(value: unknown): value is EntitySnapshot {
	if (!isRecord(value)) return false;
	return (
		typeof value.id === 'string' &&
		typeof value.kind === 'string' &&
		(value.archetype_id === undefined || typeof value.archetype_id === 'string') &&
		(value.item_id === undefined || typeof value.item_id === 'string') &&
		(value.quantity === undefined || isPositiveInt(value.quantity)) &&
		(value.name === undefined || typeof value.name === 'string') &&
		isVec3(value.position) &&
		isQuat(value.rotation) &&
		(value.health === undefined || isHealthSnapshot(value.health)) &&
		(value.interactable === undefined || isInteractableSnapshot(value.interactable)) &&
		(value.door === undefined || isDoorSnapshot(value.door)) &&
		(value.appearance === undefined || isCharacterAppearanceSnapshot(value.appearance))
	);
}

export function isStringArray(value: unknown): value is string[] {
	return Array.isArray(value) && value.every((v) => typeof v === 'string');
}

export function isMasteryEffectSnapshot(value: unknown): value is MasteryEffectSnapshot {
	if (!isRecord(value)) return false;
	return (
		typeof value.label === 'string' &&
		(value.qualitative === undefined || typeof value.qualitative === 'boolean') &&
		(value.endpoints_pending === undefined || typeof value.endpoints_pending === 'boolean') &&
		(value.current_percent === undefined || isFiniteNumber(value.current_percent)) &&
		(value.max_percent === undefined || isFiniteNumber(value.max_percent))
	);
}

export function isDisciplineMasterySnapshot(value: unknown): value is DisciplineMasterySnapshot {
	return (
		isRecord(value) &&
		isNonEmptyString(value.discipline_id) &&
		isMasteryEffectSnapshot(value.primary) &&
		isMasteryEffectSnapshot(value.secondary)
	);
}

export function isDialogueResponseOptionSnapshot(
	value: unknown
): value is DialogueResponseOptionSnapshot {
	return isRecord(value) && isNonEmptyString(value.id) && typeof value.text === 'string';
}

export function isEquippedTechniqueStatusSnapshot(
	value: unknown
): value is EquippedTechniqueStatusSnapshot {
	return (
		isRecord(value) &&
		isNonEmptyString(value.technique_id) &&
		typeof value.usable === 'boolean' &&
		(value.unavailable_reason === undefined || typeof value.unavailable_reason === 'string') &&
		(value.sustained_active === undefined || typeof value.sustained_active === 'boolean')
	);
}

export function isQuestObjectiveSnapshot(value: unknown): value is QuestObjectiveSnapshot {
	return (
		isRecord(value) &&
		isNonEmptyString(value.id) &&
		isNonEmptyString(value.type) &&
		typeof value.description === 'string' &&
		isNonNegativeInt(value.current) &&
		isPositiveInt(value.required) &&
		typeof value.completed === 'boolean'
	);
}

export function isQuestRewardSnapshot(value: unknown): value is QuestRewardSnapshot {
	return (
		isRecord(value) &&
		isNonEmptyString(value.item_def_id) &&
		typeof value.name === 'string' &&
		isPositiveInt(value.quantity)
	);
}

function isVec3Tuple(value: unknown): value is [number, number, number] {
	return (
		Array.isArray(value) &&
		value.length === 3 &&
		isFiniteNumber(value[0]) &&
		isFiniteNumber(value[1]) &&
		isFiniteNumber(value[2])
	);
}

function isStageCameraPayload(value: unknown): value is StageCameraPayload {
	if (!isRecord(value)) return false;
	return (
		(value.offset === undefined || isVec3Tuple(value.offset)) &&
		(value.view_span === undefined || (isFiniteNumber(value.view_span) && value.view_span > 0)) &&
		(value.near === undefined || (isFiniteNumber(value.near) && value.near > 0)) &&
		(value.far === undefined || (isFiniteNumber(value.far) && value.far > 0)) &&
		(value.min_zoom === undefined || (isFiniteNumber(value.min_zoom) && value.min_zoom > 0)) &&
		(value.max_zoom === undefined || (isFiniteNumber(value.max_zoom) && value.max_zoom > 0)) &&
		(value.shadow_extent === undefined ||
			(isFiniteNumber(value.shadow_extent) && value.shadow_extent > 0))
	);
}

function isStagePointLightPayload(value: unknown): value is StagePointLightPayload {
	if (!isRecord(value)) return false;
	return (
		isVec3Tuple(value.position) &&
		isNonEmptyString(value.color) &&
		isFiniteNumber(value.intensity) &&
		value.intensity >= 0 &&
		(value.distance === undefined || (isFiniteNumber(value.distance) && value.distance >= 0)) &&
		(value.decay === undefined || (isFiniteNumber(value.decay) && value.decay >= 0))
	);
}

function isStageLightingPayload(value: unknown): value is StageLightingPayload {
	if (!isRecord(value)) return false;
	return (
		(value.hemisphere_sky === undefined || isNonEmptyString(value.hemisphere_sky)) &&
		(value.hemisphere_ground === undefined || isNonEmptyString(value.hemisphere_ground)) &&
		(value.hemisphere_intensity === undefined ||
			(isFiniteNumber(value.hemisphere_intensity) && value.hemisphere_intensity >= 0)) &&
		(value.directional_color === undefined || isNonEmptyString(value.directional_color)) &&
		(value.directional_intensity === undefined ||
			(isFiniteNumber(value.directional_intensity) && value.directional_intensity >= 0)) &&
		(value.directional_offset === undefined || isVec3Tuple(value.directional_offset)) &&
		(value.point_lights === undefined ||
			(Array.isArray(value.point_lights) && value.point_lights.every(isStagePointLightPayload)))
	);
}

function isStageBloomPayload(value: unknown): value is StageBloomPayload {
	if (!isRecord(value)) return false;
	return (
		typeof value.enabled === 'boolean' &&
		isFiniteNumber(value.threshold) &&
		isFiniteNumber(value.strength) &&
		isFiniteNumber(value.radius)
	);
}

function isStageFogPayload(value: unknown): value is StageFogPayload {
	if (!isRecord(value)) return false;
	return (
		isNonEmptyString(value.color) &&
		isFiniteNumber(value.near) &&
		isFiniteNumber(value.far) &&
		value.far > value.near
	);
}

function isStageAtmospherePayload(value: unknown): value is StageAtmospherePayload {
	if (!isRecord(value)) return false;
	return (
		(value.tone_mapping_exposure === undefined ||
			(isFiniteNumber(value.tone_mapping_exposure) && value.tone_mapping_exposure > 0)) &&
		(value.environment_intensity === undefined ||
			(isFiniteNumber(value.environment_intensity) && value.environment_intensity >= 0)) &&
		(value.fog === undefined || isStageFogPayload(value.fog)) &&
		(value.bloom === undefined || isStageBloomPayload(value.bloom))
	);
}

export function isStagePresentationPayload(value: unknown): value is StagePresentationPayload {
	if (!isRecord(value)) return false;
	return (
		(value.background_color === undefined || isNonEmptyString(value.background_color)) &&
		(value.hide_authored_shells === undefined || typeof value.hide_authored_shells === 'boolean') &&
		(value.camera === undefined || isStageCameraPayload(value.camera)) &&
		(value.lighting === undefined || isStageLightingPayload(value.lighting)) &&
		(value.atmosphere === undefined || isStageAtmospherePayload(value.atmosphere))
	);
}

export function isQuestEntrySnapshot(value: unknown): value is QuestEntrySnapshot {
	return (
		isRecord(value) &&
		isNonEmptyString(value.quest_id) &&
		isNonEmptyString(value.title) &&
		typeof value.description === 'string' &&
		(value.status === 'active' || value.status === 'completed' || value.status === 'abandoned') &&
		typeof value.repeatable === 'boolean' &&
		typeof value.reward_granted === 'boolean' &&
		typeof value.can_complete === 'boolean' &&
		Array.isArray(value.objectives) &&
		value.objectives.every(isQuestObjectiveSnapshot) &&
		Array.isArray(value.rewards) &&
		value.rewards.every(isQuestRewardSnapshot)
	);
}
