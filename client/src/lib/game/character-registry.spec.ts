import { describe, expect, it } from 'vitest';
import { resolveCharacterModel } from './character-registry';
import type { EntitySnapshot } from './types';

function makeEntity(overrides: Partial<EntitySnapshot> = {}): EntitySnapshot {
	return {
		id: 'ent-1',
		kind: 'npc',
		name: 'NPC',
		position: { x: 0, y: 0, z: 0 },
		rotation: { x: 0, y: 0, z: 0, w: 1 },
		...overrides
	};
}

describe('character-registry', () => {
	it('returns null for non-humanoid entities', () => {
		expect(resolveCharacterModel(makeEntity({ kind: 'creature' }), false)).toBeNull();
		expect(resolveCharacterModel(makeEntity({ kind: 'item' }), false)).toBeNull();
		expect(resolveCharacterModel(makeEntity({ kind: 'location' }), false)).toBeNull();
		expect(resolveCharacterModel(makeEntity({ kind: 'object' }), false)).toBeNull();
	});

	it('maps local and remote players to hero and adventurer presets with API origin resolution', () => {
		const player = makeEntity({ id: 'p-1', kind: 'player', name: 'Hero' });
		const local = resolveCharacterModel(player, true, 'http://localhost:4321/api');
		const remote = resolveCharacterModel(player, false, 'http://localhost:4321/api');

		expect(local).toEqual({
			slug: 'player_hero',
			assetUrl: 'http://localhost:4321/api/assets/characters/player_hero.glb',
			animationsUrl: 'http://localhost:4321/api/assets/characters/animations.glb',
			defaultIdleClip: 'Sword_Idle',
			useSwordCombat: true
		});
		expect(remote?.slug).toBe('player_adventurer');
		expect(remote?.useSwordCombat).toBe(true);
	});

	it('maps every humanoid NPC archetype accurately', () => {
		const cases: Array<[string, string, string, boolean]> = [
			['/characters/humanoids/guards/town_guard', 'town_guard', 'Sword_Idle', true],
			['/characters/humanoids/informant/town_informant', 'town_informant', 'Idle_Loop', false],
			['/characters/humanoids/inn/innkeeper', 'innkeeper', 'Idle_Talking_Loop', false],
			['/characters/humanoids/merchants/shopkeeper', 'shopkeeper', 'Idle_Talking_Loop', false],
			['/characters/humanoids/scholars/archive_keeper', 'archive_keeper', 'Idle_Loop', false],
			['/characters/humanoids/townsfolk/town_traveler', 'town_traveler', 'Idle_Loop', false],
			['/characters/humanoids/townsfolk/town_craftsman', 'town_craftsman', 'Idle_Loop', true],
			[
				'/characters/humanoids/townsfolk/market_merchant',
				'market_merchant',
				'Idle_Talking_Loop',
				false
			],
			['/characters/humanoids/townsfolk/town_scholar', 'town_scholar', 'Idle_Loop', false]
		];

		for (const [arch, slug, idle, sword] of cases) {
			const spec = resolveCharacterModel(makeEntity({ archetype_id: arch }), false);
			expect(spec?.slug).toBe(slug);
			expect(spec?.defaultIdleClip).toBe(idle);
			expect(spec?.useSwordCombat).toBe(sword);
			expect(spec?.assetUrl).toBe(`/api/assets/characters/${slug}.glb`);
		}
	});

	it('deterministically alternates male/female variants for town_civilian and falls back cleanly', () => {
		const seen = new Set<string>();
		for (let i = 0; i < 16; i++) {
			const e = makeEntity({
				id: `civ-${i}`,
				archetype_id: '/characters/humanoids/townsfolk/town_civilian'
			});
			const first = resolveCharacterModel(e, false);
			const second = resolveCharacterModel(e, false);
			expect(first?.slug).toBe(second?.slug);
			seen.add(first!.slug);
		}
		expect(seen).toEqual(new Set(['town_civilian_m', 'town_civilian_f']));

		const fallback = resolveCharacterModel(makeEntity({ archetype_id: '/unknown/npc' }), false);
		expect(fallback?.slug).toBe('town_civilian_m');
	});
});
