import { resolveVisualAssetUrl } from './stage-registry';
import type { EntitySnapshot } from './types';

export const CHARACTER_ANIMATIONS_ASSET = '/api/assets/characters/animations.glb';

export interface CharacterModelSpec {
	slug: string;
	assetUrl: string;
	animationsUrl: string;
	defaultIdleClip: string;
	useSwordCombat: boolean;
}

const ARCHETYPE_PRESETS: Record<
	string,
	{ slug: string; defaultIdleClip: string; useSwordCombat: boolean }
> = {
	'/characters/humanoids/guards/town_guard': {
		slug: 'town_guard',
		defaultIdleClip: 'Sword_Idle',
		useSwordCombat: true
	},
	'/characters/humanoids/informant/town_informant': {
		slug: 'town_informant',
		defaultIdleClip: 'Idle_Loop',
		useSwordCombat: false
	},
	'/characters/humanoids/inn/innkeeper': {
		slug: 'innkeeper',
		defaultIdleClip: 'Idle_Talking_Loop',
		useSwordCombat: false
	},
	'/characters/humanoids/merchants/shopkeeper': {
		slug: 'shopkeeper',
		defaultIdleClip: 'Idle_Talking_Loop',
		useSwordCombat: false
	},
	'/characters/humanoids/scholars/archive_keeper': {
		slug: 'archive_keeper',
		defaultIdleClip: 'Idle_Loop',
		useSwordCombat: false
	},
	'/characters/humanoids/townsfolk/town_traveler': {
		slug: 'town_traveler',
		defaultIdleClip: 'Idle_Loop',
		useSwordCombat: false
	},
	'/characters/humanoids/townsfolk/town_craftsman': {
		slug: 'town_craftsman',
		defaultIdleClip: 'Idle_Loop',
		useSwordCombat: true
	},
	'/characters/humanoids/townsfolk/market_merchant': {
		slug: 'market_merchant',
		defaultIdleClip: 'Idle_Talking_Loop',
		useSwordCombat: false
	},
	'/characters/humanoids/townsfolk/town_scholar': {
		slug: 'town_scholar',
		defaultIdleClip: 'Idle_Loop',
		useSwordCombat: false
	}
};

function hashString(input: string): number {
	let h = 2166136261;
	for (let i = 0; i < input.length; i++) {
		h ^= input.charCodeAt(i);
		h = Math.imul(h, 16777619);
	}
	return h >>> 0;
}

export function resolveCharacterModel(
	entity: EntitySnapshot,
	isLocalPlayer: boolean,
	apiBaseUrl?: string
): CharacterModelSpec | null {
	if (entity.kind !== 'player' && entity.kind !== 'npc') {
		return null;
	}

	let slug = 'town_civilian_m';
	let defaultIdleClip = 'Idle_Loop';
	let useSwordCombat = false;

	if (entity.kind === 'player') {
		slug = isLocalPlayer ? 'player_hero' : 'player_adventurer';
		defaultIdleClip = 'Sword_Idle';
		useSwordCombat = true;
	} else if (entity.archetype_id === '/characters/humanoids/townsfolk/town_civilian') {
		slug = hashString(entity.id) % 2 === 0 ? 'town_civilian_m' : 'town_civilian_f';
		defaultIdleClip = 'Idle_Loop';
		useSwordCombat = false;
	} else if (entity.archetype_id && entity.archetype_id in ARCHETYPE_PRESETS) {
		const preset = ARCHETYPE_PRESETS[entity.archetype_id];
		slug = preset.slug;
		defaultIdleClip = preset.defaultIdleClip;
		useSwordCombat = preset.useSwordCombat;
	}

	const rawAsset = `/api/assets/characters/${slug}.glb`;
	const assetUrl = resolveVisualAssetUrl(rawAsset, apiBaseUrl) ?? rawAsset;
	const animationsUrl =
		resolveVisualAssetUrl(CHARACTER_ANIMATIONS_ASSET, apiBaseUrl) ?? CHARACTER_ANIMATIONS_ASSET;

	return {
		slug,
		assetUrl,
		animationsUrl,
		defaultIdleClip,
		useSwordCombat
	};
}
