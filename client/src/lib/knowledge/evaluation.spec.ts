import { describe, expect, it } from 'vitest';
import {
	computeGraphBounds,
	evaluateDisciplineRequirements,
	evaluateKnowledgeGraph,
	evaluateKnowledgeNode,
	evaluateTechnique,
	formatProficiency,
	getConnectedNodeIds,
	getGlobalCapacityForStratum,
	getHighestStratum,
	getStratumForProficiency,
	getTechniqueSourceNodeIds
} from './evaluation';
import { CANONICAL_DISCIPLINES, CANONICAL_SEAMS, MOCK_KNOWLEDGE_DATASET } from './mock-data';
import type { CharacterKnowledgeState, KnowledgeGraphDataset } from './types';

function makeState(overrides: Partial<CharacterKnowledgeState> = {}): CharacterKnowledgeState {
	return {
		isMockData: false,
		proficiencies: {},
		discoveredNodeIds: [],
		discoveredTechniqueIds: [],
		...overrides
	};
}

function makeSyntheticDataset(): KnowledgeGraphDataset {
	const nodes = [
		{
			id: 'blades_feint',
			name: 'Feint',
			shortSummary: 'Test node',
			description: 'Synthetic prerequisite node',
			stratum: 'novice' as const,
			disciplineIds: ['blades'],
			disciplineRequirements: [{ disciplineId: 'blades', minProficiency: 92 }],
			prerequisiteNodeIds: [],
			techniqueIds: [],
			position: { x: 0, y: 0 }
		},
		{
			id: 'stealth_distract',
			name: 'Distract',
			shortSummary: 'Test node',
			description: 'Synthetic prerequisite node',
			stratum: 'novice' as const,
			disciplineIds: ['stealth'],
			disciplineRequirements: [{ disciplineId: 'stealth', minProficiency: 61 }],
			prerequisiteNodeIds: [],
			techniqueIds: [],
			position: { x: 0, y: 0 }
		},
		{
			id: 'blades_riposte',
			name: 'Riposte',
			shortSummary: 'Test node',
			description: 'Synthetic blade node',
			stratum: 'apprentice' as const,
			disciplineIds: ['blades'],
			disciplineRequirements: [{ disciplineId: 'blades', minProficiency: 263 }],
			prerequisiteNodeIds: ['blades_feint'],
			techniqueIds: ['test_tech_alpha'],
			position: { x: 0, y: 0 }
		},
		{
			id: 'blades_flowing_cut',
			name: 'Flowing Cut',
			shortSummary: 'Test node',
			description: 'Synthetic secondary unlock node',
			stratum: 'adept' as const,
			disciplineIds: ['blades'],
			disciplineRequirements: [{ disciplineId: 'blades', minProficiency: 456 }],
			prerequisiteNodeIds: ['blades_riposte'],
			techniqueIds: ['test_tech_alpha'],
			position: { x: 0, y: 0 }
		},
		{
			id: 'seam_blades__stealth_hamstring',
			name: 'Hamstring',
			shortSummary: 'Test seam node',
			description: 'Synthetic seam node',
			stratum: 'apprentice' as const,
			disciplineIds: ['blades', 'stealth'],
			disciplineRequirements: [
				{ disciplineId: 'blades', minProficiency: 256 },
				{ disciplineId: 'stealth', minProficiency: 256 }
			],
			prerequisiteNodeIds: ['blades_feint', 'stealth_distract'],
			techniqueIds: [],
			position: { x: 0, y: 0 }
		},
		{
			id: 'seam_blades__stealth_throat_cut',
			name: 'Throat Cut',
			shortSummary: 'Test seam node',
			description: 'Synthetic follow-up seam node',
			stratum: 'apprentice' as const,
			disciplineIds: ['blades', 'stealth'],
			disciplineRequirements: [
				{ disciplineId: 'blades', minProficiency: 349 },
				{ disciplineId: 'stealth', minProficiency: 349 }
			],
			prerequisiteNodeIds: ['seam_blades__stealth_hamstring'],
			techniqueIds: [],
			position: { x: 0, y: 0 }
		},
		{
			id: 'unarmed_pending_1',
			name: 'Unarmed Node 1 (Pending)',
			shortSummary: 'Pending node',
			description: 'Synthetic pending node',
			stratum: 'novice' as const,
			pendingDesign: true,
			disciplineIds: ['unarmed'],
			disciplineRequirements: [],
			prerequisiteNodeIds: [],
			techniqueIds: [],
			position: { x: 0, y: 0 }
		}
	];

	return {
		...MOCK_KNOWLEDGE_DATASET,
		nodes,
		connections: nodes.flatMap((node) =>
			node.prerequisiteNodeIds.map((fromNodeId) => ({
				id: `${fromNodeId}__${node.id}`,
				fromNodeId,
				toNodeId: node.id,
				isPrerequisite: true
			}))
		),
		techniques: {
			test_tech_alpha: {
				id: 'test_tech_alpha',
				name: 'Test Tech Alpha',
				description: 'Synthetic technique for evaluation unit tests.',
				disciplineIds: ['blades'],
				proficiencyRequirements: [{ disciplineId: 'blades', minProficiency: 263 }],
				slotKind: 'reactive',
				resource: 'stamina',
				globalCost: 30,
				disciplineAllocations: [{ disciplineId: 'blades', amount: 20 }]
			}
		}
	};
}

describe('proficiency formatting and strata', () => {
	it('formats stored 0-999 integer tenths as 0.0-99.9 and clamps bounds', () => {
		expect(formatProficiency(0)).toBe('0.0');
		expect(formatProficiency(15)).toBe('1.5');
		expect(formatProficiency(78)).toBe('7.8');
		expect(formatProficiency(250)).toBe('25.0');
		expect(formatProficiency(800)).toBe('80.0');
		expect(formatProficiency(999)).toBe('99.9');
		expect(formatProficiency(-25)).toBe('0.0');
		expect(formatProficiency(1500)).toBe('99.9');
		expect(formatProficiency(Number.NaN)).toBe('0.0');
	});

	it('derives strata strictly from proficiency boundaries', () => {
		expect(getStratumForProficiency(0)).toBe('novice');
		expect(getStratumForProficiency(199)).toBe('novice');
		expect(getStratumForProficiency(200)).toBe('apprentice');
		expect(getStratumForProficiency(399)).toBe('apprentice');
		expect(getStratumForProficiency(400)).toBe('adept');
		expect(getStratumForProficiency(599)).toBe('adept');
		expect(getStratumForProficiency(600)).toBe('veteran');
		expect(getStratumForProficiency(799)).toBe('veteran');
		expect(getStratumForProficiency(800)).toBe('elite');
		expect(getStratumForProficiency(999)).toBe('elite');
	});

	it('maps highest stratum to global specialization capacity', () => {
		expect(getGlobalCapacityForStratum('novice')).toBe(30);
		expect(getGlobalCapacityForStratum('apprentice')).toBe(55);
		expect(getGlobalCapacityForStratum('adept')).toBe(75);
		expect(getGlobalCapacityForStratum('veteran')).toBe(90);
		expect(getGlobalCapacityForStratum('elite')).toBe(100);

		expect(getHighestStratum({ blades: 150, unarmed: 610, heavy_arms: 20 })).toBe('veteran');
		expect(getHighestStratum({ blades: 999 })).toBe('elite');
	});
});

describe('client knowledge map dataset reset', () => {
	it('keeps the 9 canonical disciplines and 9 seams with zero nodes, connections, or techniques', () => {
		expect(CANONICAL_DISCIPLINES).toHaveLength(9);
		expect(CANONICAL_SEAMS).toHaveLength(9);
		expect(CANONICAL_DISCIPLINES.some((d) => d.id === 'defense')).toBe(false);
		expect(CANONICAL_DISCIPLINES.some((d) => d.id === 'unarmed')).toBe(true);

		expect(MOCK_KNOWLEDGE_DATASET.nodes).toHaveLength(0);
		expect(MOCK_KNOWLEDGE_DATASET.connections).toHaveLength(0);
		expect(Object.keys(MOCK_KNOWLEDGE_DATASET.techniques)).toHaveLength(0);
	});

	it('marks pending-design nodes as pending and non-discoverable', () => {
		const dataset = makeSyntheticDataset();
		const unarmedPending = dataset.nodes.find((n) => n.id === 'unarmed_pending_1')!;
		const evaluated = evaluateKnowledgeNode(
			unarmedPending,
			dataset,
			makeState({ proficiencies: { unarmed: 999 } })
		);
		expect(evaluated.state).toBe('pending');
		expect(evaluated.canDiscover).toBe(false);
	});

	it('enforces independent both-discipline seam checks on Blades + Stealth Hamstring', () => {
		const dataset = makeSyntheticDataset();
		const hamstring = dataset.nodes.find((n) => n.id === 'seam_blades__stealth_hamstring')!;

		const onlySum = evaluateKnowledgeNode(
			hamstring,
			dataset,
			makeState({
				proficiencies: { blades: 600, stealth: 100 },
				discoveredNodeIds: hamstring.prerequisiteNodeIds
			})
		);
		expect(onlySum.state).toBe('locked');
		expect(onlySum.missingDisciplineRequirements.map((r) => r.disciplineId)).toEqual(['stealth']);

		const metBoth = evaluateKnowledgeNode(
			hamstring,
			dataset,
			makeState({
				proficiencies: { blades: 256, stealth: 256 },
				discoveredNodeIds: hamstring.prerequisiteNodeIds
			})
		);
		expect(metBoth.state).toBe('available');
		expect(metBoth.stratum).toBe('apprentice');
	});
});

describe('requirement evaluation and technique independence', () => {
	it('evaluates single-discipline and multi-discipline requirements with missing deltas', () => {
		const single = evaluateDisciplineRequirements(
			[{ disciplineId: 'blades', minProficiency: 263 }],
			{ blades: 200 },
			{ blades: 'Blades' }
		);
		expect(single[0]).toMatchObject({
			disciplineName: 'Blades',
			currentProficiency: 200,
			requiredProficiency: 263,
			missingTenths: 63,
			met: false
		});

		const multi = evaluateDisciplineRequirements(
			[
				{ disciplineId: 'blades', minProficiency: 200 },
				{ disciplineId: 'stealth', minProficiency: 256 }
			],
			{ blades: 250, stealth: 150 },
			{ blades: 'Blades', stealth: 'Stealth' }
		);
		expect(multi[0].met).toBe(true);
		expect(multi[1].met).toBe(false);
		expect(multi[1].missingTenths).toBe(106);
	});

	it('tracks multiple unlock sources and evaluates techniques independently', () => {
		const syntheticDataset = makeSyntheticDataset();

		expect(getTechniqueSourceNodeIds('test_tech_alpha', syntheticDataset).sort()).toEqual([
			'blades_flowing_cut',
			'blades_riposte'
		]);

		const evaluated = evaluateKnowledgeGraph(
			syntheticDataset,
			makeState({
				proficiencies: { blades: 200 },
				discoveredNodeIds: ['blades_riposte'],
				discoveredTechniqueIds: []
			})
		);
		expect(evaluated['blades_riposte'].state).toBe('discovered');

		const testTech = syntheticDataset.techniques['test_tech_alpha'];
		const evalTech = evaluateTechnique(
			testTech,
			syntheticDataset,
			makeState({
				proficiencies: { blades: 200 },
				discoveredNodeIds: ['blades_riposte'],
				discoveredTechniqueIds: []
			})
		);
		expect(evalTech.unlockedByAnyDiscoveredNode).toBe(true);
		expect(evalTech.allProficiencyRequirementsMet).toBe(false);
		expect(evalTech.disciplineRequirements[0].missingTenths).toBe(63);

		const neighbors = getConnectedNodeIds('seam_blades__stealth_hamstring', syntheticDataset);
		expect(neighbors.has('blades_feint')).toBe(true);
		expect(neighbors.has('stealth_distract')).toBe(true);
		expect(neighbors.has('seam_blades__stealth_throat_cut')).toBe(true);

		const bounds = computeGraphBounds(syntheticDataset.nodes, 100);
		expect(bounds.width).toBeGreaterThan(0);
	});
});
