import { Action } from '#lib/protocol/index.ts';
import type { EntitySnapshot } from './types';

export type CreatureVariant = 'rat' | 'wolf' | 'default';

export type ClickColliderSpec =
	| { shape: 'cylinder'; radius: number; height: number; yOffset: number }
	| { shape: 'box'; width: number; height: number; depth: number; yOffset: number };

export interface EntityVisualMeta {
	isEntityDead: boolean;
	isAttackable: boolean;
	isMerchant: boolean;
	isScholar: boolean;
	isOutfitter: boolean;
	isContemplationHall: boolean;
	isLootBag: boolean;
	isDoor: boolean;
	isFountain: boolean;
	isAstrolabeTable: boolean;
	isBookshelf: boolean;
	isStudyLectern: boolean;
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
	clickCollider: ClickColliderSpec;
}

export function getEntityVisualMeta(
	entity: EntitySnapshot,
	isLocalPlayer: boolean
): EntityVisualMeta {
	const isOutfitter = entity.archetype_id === '/structures/buildings/outfitter/outfitter_building';
	const isContemplationHall =
		entity.archetype_id === '/structures/buildings/contemplation_hall/contemplation_hall_building';
	const isLootBag = entity.archetype_id === '/objects/containers/loot_bag';
	const isMerchant =
		entity.interactable?.action === Action.MerchantOpen ||
		entity.archetype_id === '/characters/humanoids/townsfolk/market_merchant';
	const isScholar =
		entity.archetype_id === '/characters/humanoids/scholars/archive_keeper' ||
		entity.archetype_id === '/characters/humanoids/townsfolk/town_scholar';
	const isGuard = entity.archetype_id === '/characters/humanoids/guards/town_guard';
	const isCraftsman = entity.archetype_id === '/characters/humanoids/townsfolk/town_craftsman';
	const isTraveler = entity.archetype_id === '/characters/humanoids/townsfolk/town_traveler';
	const isCivilian = entity.archetype_id === '/characters/humanoids/townsfolk/town_civilian';
	const isEntityDead = Boolean(entity.health && entity.health.current <= 0);
	const isAttackable = entity.interactable?.action === Action.TargetAttack;
	const isDoor = Boolean(
		entity.door ||
		entity.archetype_id === 'inn_door' ||
		entity.archetype_id === '/structures/doors/wooden/inn_door'
	);
	const isGatePortal = isDoor && /gate|forest entrance/i.test(entity.name ?? '');
	const isFountain =
		entity.archetype_id === 'fountain' || entity.archetype_id === '/props/town/fountain';
	const isAstrolabeTable = entity.archetype_id === '/objects/furniture/astrolabe_table';
	const isBookshelf = entity.archetype_id === '/objects/furniture/bookshelf';
	const isStudyLectern = entity.archetype_id === '/objects/furniture/study_lectern';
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
			: isGuard
				? '#1d4ed8'
				: isMerchant
					? '#0f766e'
					: isScholar
						? '#312e81'
						: isCraftsman
							? '#9a3412'
							: isTraveler
								? '#15803d'
								: isCivilian
									? '#b45309'
									: '#d97706';

	const headColor =
		entity.kind === 'player'
			? isLocalPlayer
				? '#818cf8'
				: '#34d399'
			: isGuard
				? '#93c5fd'
				: isMerchant
					? '#5eead4'
					: isScholar
						? '#e0c078'
						: isCraftsman
							? '#fdba74'
							: isTraveler
								? '#86efac'
								: isCivilian
									? '#fde68a'
									: '#fbbf24';

	const showBaseNameplate =
		entity.kind === 'player' ||
		entity.kind === 'npc' ||
		entity.kind === 'creature' ||
		isLootBag ||
		isAstrolabeTable ||
		(entity.kind === 'item' && Boolean(entity.interactable)) ||
		Boolean(entity.health && entity.interactable?.action === Action.TargetAttack);

	const nameplateY = isLootBag
		? 1.35
		: isAstrolabeTable
			? 2.45
			: entity.kind === 'item'
				? 1.15
				: creatureVariant === 'rat'
					? 1.45
					: creatureVariant === 'wolf'
						? 2.1
						: entity.kind === 'creature'
							? 1.85
							: 2.35;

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

	const clickCollider: ClickColliderSpec = isLootBag
		? { shape: 'cylinder', radius: 0.75, height: 1.0, yOffset: 0.5 }
		: entity.kind === 'item'
			? { shape: 'cylinder', radius: 0.7, height: 0.8, yOffset: 0.4 }
			: creatureVariant === 'rat'
				? { shape: 'cylinder', radius: 0.75, height: 0.85, yOffset: 0.425 }
				: creatureVariant === 'wolf'
					? { shape: 'cylinder', radius: 0.95, height: 1.35, yOffset: 0.675 }
					: entity.kind === 'creature'
						? { shape: 'cylinder', radius: 0.8, height: 1.1, yOffset: 0.55 }
						: isGatePortal
							? { shape: 'box', width: 7.0, height: 4.6, depth: 2.2, yOffset: 2.3 }
							: isDoor
								? { shape: 'box', width: 1.8, height: 2.5, depth: 1.0, yOffset: 1.25 }
							: isAstrolabeTable
								? { shape: 'cylinder', radius: 1.35, height: 2.2, yOffset: 1.1 }
								: isWoodenCrate || isProvisionBarrel || isGrainSack
									? { shape: 'cylinder', radius: 0.8, height: 1.25, yOffset: 0.625 }
									: entity.kind === 'location'
										? { shape: 'box', width: 6.4, height: 4.4, depth: 6.4, yOffset: 2.2 }
										: { shape: 'cylinder', radius: 0.85, height: 2.1, yOffset: 1.05 };

	return {
		isEntityDead,
		isAttackable,
		isMerchant,
		isScholar,
		isOutfitter,
		isContemplationHall,
		isLootBag,
		isDoor,
		isFountain,
		isAstrolabeTable,
		isBookshelf,
		isStudyLectern,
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
		sinkDepth,
		clickCollider
	};
}

/**
 * Suppresses procedural box/door placeholder geometry when the stage supplies
 * authored 3D geometry in its visual GLB, while keeping click colliders, nameplates,
 * dynamic actors, creatures, items, and unmapped props intact.
 */
export function shouldHideProceduralShell(
	entity: EntitySnapshot,
	meta: EntityVisualMeta,
	hideAuthoredShells: boolean
): boolean {
	return hideAuthoredShells && (entity.kind === 'location' || meta.isDoor || meta.isWoodenCrate);
}
