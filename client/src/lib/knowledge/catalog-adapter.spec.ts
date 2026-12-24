import { describe, expect, it } from 'vitest';
import type { ProgressionCatalogSnapshot } from '#lib/protocol/index.ts';
import { catalogSnapshotToDataset } from './catalog-adapter';
import { CANONICAL_DISCIPLINES, CANONICAL_SEAMS } from './mock-data';
import { computeRadialLayout } from './radial-layout';

function makeSparseCatalogSnapshot(): ProgressionCatalogSnapshot {
	return {
		disciplines: CANONICAL_DISCIPLINES.map((d) => ({
			id: d.id,
			name: d.name,
			description: d.description,
			left_id: d.leftId,
			right_id: d.rightId
		})),
		seams: CANONICAL_SEAMS.map((s) => ({
			id: s.id,
			left_id: s.leftDisciplineId,
			right_id: s.rightDisciplineId,
			archetype_name: s.archetypeName,
			theme: s.theme
		})),
		techniques: [
			{
				id: '/blades/edge_alignment',
				name: 'Edge Alignment',
				short_summary: 'Passive blade refinement.',
				description: 'Passively sharpens blade strikes.',
				stratum: 'novice',
				discipline_ids: ['blades'],
				discipline_requirements: [{ discipline_id: 'blades', min_proficiency: 10 }],
				prerequisite_technique_ids: ['/blades/quick_slash'],
				related_technique_ids: [],
				lifecycle: 'passive',
				resource: 'none',
				resource_cost: 0,
				cooldown_ms: 0,
				global_cost: 12,
				discipline_allocations: [{ discipline_id: 'blades', amount: 5 }],
				required_weapon_disciplines: ['blades'],
				effect_kind: 'passive_weapon_damage',
				effect_summary: '+10% blade damage.',
				effect_defined: true
			},
			{
				id: '/blades/quick_slash',
				name: 'Quick Slash',
				short_summary: 'Foundational blade strike.',
				description: 'Amplifies next blade swing.',
				stratum: 'novice',
				discipline_ids: ['blades'],
				discipline_requirements: [{ discipline_id: 'blades', min_proficiency: 2 }],
				prerequisite_technique_ids: [],
				related_technique_ids: [],
				lifecycle: 'one_time',
				resource: 'stamina',
				resource_cost: 15,
				cooldown_ms: 4000,
				global_cost: 10,
				discipline_allocations: [],
				required_weapon_disciplines: ['blades'],
				effect_kind: 'weapon_strike',
				effect_summary: '135% blade damage.',
				effect_defined: true
			},
			{
				id: '/heavy_arms/overhead_smash',
				name: 'Overhead Smash',
				short_summary: 'Crushing blow.',
				description: 'Heavy downward strike.',
				stratum: 'novice',
				discipline_ids: ['heavy_arms'],
				discipline_requirements: [{ discipline_id: 'heavy_arms', min_proficiency: 2 }],
				prerequisite_technique_ids: [],
				related_technique_ids: [],
				lifecycle: 'one_time',
				resource: 'stamina',
				resource_cost: 22,
				cooldown_ms: 6000,
				global_cost: 12,
				discipline_allocations: [],
				required_weapon_disciplines: ['heavy_arms'],
				effect_kind: 'weapon_strike',
				effect_summary: '150% damage + 15% armor pen.',
				effect_defined: true
			},
			{
				id: '/restoration/mend',
				name: 'Mend',
				short_summary: 'Self-heal.',
				description: 'Restores health using focus.',
				stratum: 'novice',
				discipline_ids: ['restoration'],
				discipline_requirements: [{ discipline_id: 'restoration', min_proficiency: 0 }],
				prerequisite_technique_ids: [],
				related_technique_ids: [],
				lifecycle: 'one_time',
				resource: 'focus',
				resource_cost: 20,
				cooldown_ms: 8000,
				global_cost: 10,
				discipline_allocations: [],
				required_weapon_disciplines: [],
				effect_kind: 'self_heal',
				effect_summary: 'Restores 25 base health.',
				effect_defined: true
			},
			{
				id: '/unarmed/palm_strike',
				name: 'Palm Strike',
				short_summary: 'Open-hand blow.',
				description: 'Amplifies next unarmed strike.',
				stratum: 'novice',
				discipline_ids: ['unarmed'],
				discipline_requirements: [{ discipline_id: 'unarmed', min_proficiency: 2 }],
				prerequisite_technique_ids: [],
				related_technique_ids: [],
				lifecycle: 'one_time',
				resource: 'stamina',
				resource_cost: 14,
				cooldown_ms: 5000,
				global_cost: 10,
				discipline_allocations: [],
				required_weapon_disciplines: ['unarmed'],
				effect_kind: 'weapon_strike',
				effect_summary: '140% unarmed damage.',
				effect_defined: true
			},
			{
				id: '/unarmed/steadfast_breath',
				name: 'Steadfast Breath',
				short_summary: 'Controlled breathing.',
				description: 'Trades focus upkeep for stamina regen.',
				stratum: 'novice',
				discipline_ids: ['unarmed'],
				discipline_requirements: [{ discipline_id: 'unarmed', min_proficiency: 5 }],
				prerequisite_technique_ids: ['/unarmed/palm_strike'],
				related_technique_ids: [],
				lifecycle: 'sustained',
				resource: 'focus',
				resource_cost: 0,
				cooldown_ms: 2000,
				global_cost: 10,
				discipline_allocations: [{ discipline_id: 'unarmed', amount: 5 }],
				required_weapon_disciplines: [],
				effect_kind: 'sustained_stamina_regen',
				effect_summary: '+35% stamina regen.',
				effect_defined: true
			}
		]
	};
}

describe('catalogSnapshotToDataset sparse server catalog', () => {
	it('preserves canonical ring order and produces zero synthetic nodes for empty disciplines or seams', () => {
		const dataset = catalogSnapshotToDataset(makeSparseCatalogSnapshot());
		const layout = computeRadialLayout(dataset);

		expect(dataset.isMockData).toBe(false);
		expect(layout.sectors.map((s) => s.disciplineId)).toEqual([
			'heavy_arms',
			'blades',
			'stealth',
			'marksmanship',
			'wildcraft',
			'artifice',
			'arcana',
			'restoration',
			'unarmed'
		]);
		expect(dataset.nodes).toHaveLength(6);
		expect(layout.nodes).toHaveLength(6);

		const emptyDisciplines = ['stealth', 'marksmanship', 'wildcraft', 'artifice', 'arcana'];
		for (const dId of emptyDisciplines) {
			expect(dataset.nodes.filter((n) => n.disciplineIds.includes(dId))).toHaveLength(0);
		}
		expect(dataset.nodes.filter((n) => n.disciplineIds.length > 1)).toHaveLength(0);

		expect(dataset.connections).toEqual([
			{
				id: '/blades/quick_slash__/blades/edge_alignment',
				fromNodeId: '/blades/quick_slash',
				toNodeId: '/blades/edge_alignment',
				isPrerequisite: true
			},
			{
				id: '/unarmed/palm_strike__/unarmed/steadfast_breath',
				fromNodeId: '/unarmed/palm_strike',
				toNodeId: '/unarmed/steadfast_breath',
				isPrerequisite: true
			}
		]);
	});
});
