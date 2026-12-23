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
import type { CharacterKnowledgeState } from './types';

function makeState(overrides: Partial<CharacterKnowledgeState> = {}): CharacterKnowledgeState {
	return {
		isMockData: false,
		proficiencies: {},
		discoveredNodeIds: [],
		discoveredTechniqueIds: [],
		...overrides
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

describe('117-node canonical Unarmed graph structure', () => {
	it('contains 81 pure and 36 seam nodes with zero Defense references and 21 pending-design slots', () => {
		const pureNodes = MOCK_KNOWLEDGE_DATASET.nodes.filter((n) => n.disciplineIds.length === 1);
		const seamNodes = MOCK_KNOWLEDGE_DATASET.nodes.filter((n) => n.disciplineIds.length === 2);
		const pendingNodes = MOCK_KNOWLEDGE_DATASET.nodes.filter((n) => n.pendingDesign);

		expect(pureNodes).toHaveLength(81);
		expect(seamNodes).toHaveLength(36);
		expect(MOCK_KNOWLEDGE_DATASET.nodes).toHaveLength(117);
		expect(pendingNodes).toHaveLength(21);

		expect(CANONICAL_DISCIPLINES.some((d) => d.id === 'defense')).toBe(false);
		expect(CANONICAL_DISCIPLINES.some((d) => d.id === 'unarmed')).toBe(true);

		for (const discipline of CANONICAL_DISCIPLINES) {
			const nodes = pureNodes.filter((n) => n.disciplineIds[0] === discipline.id);
			expect(nodes).toHaveLength(9);
			if (!nodes[0].pendingDesign) {
				expect(nodes[0].disciplineRequirements[0].minProficiency).toBe(0);
				for (let i = 1; i < nodes.length; i++) {
					expect(nodes[i].disciplineRequirements[0].minProficiency).toBeGreaterThan(
						nodes[i - 1].disciplineRequirements[0].minProficiency
					);
				}
			}
		}

		for (const seam of CANONICAL_SEAMS) {
			const nodes = seamNodes.filter(
				(n) =>
					n.disciplineIds[0] === seam.leftDisciplineId &&
					n.disciplineIds[1] === seam.rightDisciplineId
			);
			expect(nodes).toHaveLength(4);
			if (!nodes[0].pendingDesign) {
				for (let i = 0; i < nodes.length; i++) {
					const [leftReq, rightReq] = nodes[i].disciplineRequirements;
					expect(leftReq.minProficiency).toBeGreaterThanOrEqual(200);
					expect(rightReq.minProficiency).toBe(leftReq.minProficiency);
					if (i > 0) {
						expect(leftReq.minProficiency).toBeGreaterThan(
							nodes[i - 1].disciplineRequirements[0].minProficiency
						);
					}
				}
			}
		}

		const hasNonMultipleOf50 = MOCK_KNOWLEDGE_DATASET.nodes.some((n) =>
			n.disciplineRequirements.some((r) => r.minProficiency % 50 !== 0)
		);
		expect(hasNonMultipleOf50).toBe(true);
	});

	it('marks pending-design nodes as pending and non-discoverable', () => {
		const unarmedPending = MOCK_KNOWLEDGE_DATASET.nodes.find((n) => n.id === 'unarmed_pending_1')!;
		const evaluated = evaluateKnowledgeNode(
			unarmedPending,
			MOCK_KNOWLEDGE_DATASET,
			makeState({ proficiencies: { unarmed: 999 } })
		);
		expect(evaluated.state).toBe('pending');
		expect(evaluated.canDiscover).toBe(false);
	});

	it('enforces independent both-discipline seam checks on Blades + Stealth Hamstring', () => {
		const hamstring = MOCK_KNOWLEDGE_DATASET.nodes.find(
			(n) => n.id === 'seam_blades__stealth_hamstring'
		)!;

		const onlySum = evaluateKnowledgeNode(
			hamstring,
			MOCK_KNOWLEDGE_DATASET,
			makeState({
				proficiencies: { blades: 600, stealth: 100 },
				discoveredNodeIds: hamstring.prerequisiteNodeIds
			})
		);
		expect(onlySum.state).toBe('locked');
		expect(onlySum.missingDisciplineRequirements.map((r) => r.disciplineId)).toEqual(['stealth']);

		const metBoth = evaluateKnowledgeNode(
			hamstring,
			MOCK_KNOWLEDGE_DATASET,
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
		expect(getTechniqueSourceNodeIds('tech_riposte', MOCK_KNOWLEDGE_DATASET).sort()).toEqual([
			'blades_flowing_cut',
			'blades_riposte'
		]);

		const evaluated = evaluateKnowledgeGraph(
			MOCK_KNOWLEDGE_DATASET,
			makeState({
				proficiencies: { blades: 200 },
				discoveredNodeIds: ['blades_riposte'],
				discoveredTechniqueIds: []
			})
		);
		expect(evaluated['blades_riposte'].state).toBe('discovered');

		const riposteTech = MOCK_KNOWLEDGE_DATASET.techniques['tech_riposte'];
		const evalTech = evaluateTechnique(
			riposteTech,
			MOCK_KNOWLEDGE_DATASET,
			makeState({
				proficiencies: { blades: 200 },
				discoveredNodeIds: ['blades_riposte'],
				discoveredTechniqueIds: []
			})
		);
		expect(evalTech.unlockedByAnyDiscoveredNode).toBe(true);
		expect(evalTech.allProficiencyRequirementsMet).toBe(false);
		expect(evalTech.disciplineRequirements[0].missingTenths).toBe(63);

		const neighbors = getConnectedNodeIds('seam_blades__stealth_hamstring', MOCK_KNOWLEDGE_DATASET);
		expect(neighbors.has('blades_feint')).toBe(true);
		expect(neighbors.has('stealth_distract')).toBe(true);
		expect(neighbors.has('seam_blades__stealth_throat_cut')).toBe(true);

		const bounds = computeGraphBounds(MOCK_KNOWLEDGE_DATASET.nodes, 100);
		expect(bounds.width).toBeGreaterThan(0);
	});
});
