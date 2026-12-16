import { Action } from '#lib/protocol/index.ts';
import type { EntitySnapshot } from './types';

export type CreatureVariant = 'rat' | 'wolf' | 'default';

export interface EntityVisualMeta {
	isEntityDead: boolean;
	isAttackable: boolean;
	isMerchant: boolean;
	isOutfitter: boolean;
	isLootBag: boolean;
	isDoor: boolean;
	isFountain: boolean;
	isWoodenCrate: boolean;
	isProvisionBarrel: boolean;
	isGrainSack: boolean;
	creatureVariant: CreatureVariant;
	bodyColor: string;
	headColor: string;
	showBaseNameplate: boolean;
	nameplateY: number;
	promptY: number;
	hitY: number;
	baseDeadY: number;
	sinkDepth: number;
}

export function getEntityVisualMeta(
	entity: EntitySnapshot,
	isLocalPlayer: boolean
): EntityVisualMeta {
	const isOutfitter = entity.archetype_id === '/structures/buildings/outfitter/outfitter_building';
	const isLootBag = entity.archetype_id === '/objects/containers/loot_bag';
	const isMerchant = entity.interactable?.action === Action.MerchantOpen;
	const isEntityDead = Boolean(entity.health && entity.health.current <= 0);
	const isAttackable = entity.interactable?.action === Action.TargetAttack;
	const isDoor = Boolean(entity.door || entity.archetype_id === 'inn_door');
	const isFountain = entity.archetype_id === 'fountain';
	const isWoodenCrate = entity.archetype_id === '/props/inn/wooden_crate';
	const isProvisionBarrel = entity.archetype_id === '/props/inn/provision_barrel';
	const isGrainSack = entity.archetype_id === '/props/inn/grain_sack';

	const creatureVariant: CreatureVariant =
		entity.archetype_id === '/creatures/wildlife/rat'
			? 'rat'
			: entity.archetype_id === '/creatures/wildlife/wolf'
				? 'wolf'
				: 'default';

	const bodyColor =
		entity.kind === 'player'
			? isLocalPlayer
				? '#4f46e5'
				: '#059669'
			: isMerchant
				? '#0f766e'
				: '#d97706';

	const headColor =
		entity.kind === 'player'
			? isLocalPlayer
				? '#818cf8'
				: '#34d399'
			: isMerchant
				? '#5eead4'
				: '#fbbf24';

	const showBaseNameplate =
		entity.kind === 'player' ||
		entity.kind === 'npc' ||
		entity.kind === 'creature' ||
		isLootBag ||
		(entity.kind === 'item' && Boolean(entity.interactable)) ||
		Boolean(entity.health && entity.interactable?.action === Action.TargetAttack);

	const nameplateY = isLootBag
		? 1.35
		: entity.kind === 'item'
			? 1.15
			: creatureVariant === 'rat'
				? 1.45
				: creatureVariant === 'wolf'
					? 2.1
					: entity.kind === 'creature'
						? 1.85
						: 2.9;

	const promptY = isLootBag
		? 0.95
		: entity.kind === 'item'
			? 0.75
			: creatureVariant === 'rat'
				? 0.85
				: creatureVariant === 'wolf'
					? 1.35
					: entity.kind === 'creature'
						? 1.05
						: showBaseNameplate
							? 1.7
							: 2.7;

	const hitY =
		creatureVariant === 'rat'
			? 1.15
			: creatureVariant === 'wolf'
				? 1.65
				: entity.kind === 'creature'
					? 1.4
					: 2.2;

	const baseDeadY = creatureVariant === 'rat' ? 0.14 : creatureVariant === 'wolf' ? 0.28 : 0.22;
	const sinkDepth = creatureVariant === 'rat' ? 0.55 : creatureVariant === 'wolf' ? 0.95 : 0.75;

	return {
		isEntityDead,
		isAttackable,
		isMerchant,
		isOutfitter,
		isLootBag,
		isDoor,
		isFountain,
		isWoodenCrate,
		isProvisionBarrel,
		isGrainSack,
		creatureVariant,
		bodyColor,
		headColor,
		showBaseNameplate,
		nameplateY,
		promptY,
		hitY,
		baseDeadY,
		sinkDepth
	};
}
