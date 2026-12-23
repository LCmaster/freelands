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
import {
	CANONICAL_DISCIPLINES,
	CANONICAL_SEAMS,
	createMockCharacterKnowledgeState,
	MOCK_KNOWLEDGE_DATASET
} from './mock-data';
import type { CharacterKnowledgeState } from './types';

function makeState(overrides: Partial<CharacterKnowledgeState> = {}): CharacterKnowledgeState {
	return {
		isMockData: true,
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
		expect(formatProficiency(50)).toBe('5.0');
		expect(formatProficiency(100)).toBe('10.0');
		expect(formatProficiency(200)).toBe('20.0');
		expect(formatProficiency(250)).toBe('25.0');
		expect(formatProficiency(350)).toBe('35.0');
		expect(formatProficiency(450)).toBe('45.0');
		expect(formatProficiency(800)).toBe('80.0');
		expect(formatProficiency(850)).toBe('85.0');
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

		expect(getHighestStratum({ blades: 150, defense: 610, heavy_arms: 20 })).toBe('veteran');
		expect(getHighestStratum({ blades: 999 })).toBe('elite');
	});
});

describe('117-node finalized proficiency requirements', () => {
	it('contains 81 pure and 36 seam nodes with non-uniform strictly increasing integer requirements', () => {
		const pureNodes = MOCK_KNOWLEDGE_DATASET.nodes.filter((n) => n.disciplineIds.length === 1);
		const seamNodes = MOCK_KNOWLEDGE_DATASET.nodes.filter((n) => n.disciplineIds.length === 2);

		expect(pureNodes).toHaveLength(81);
		expect(seamNodes).toHaveLength(36);
		expect(MOCK_KNOWLEDGE_DATASET.nodes).toHaveLength(117);

		for (const discipline of CANONICAL_DISCIPLINES) {
			const nodes = pureNodes.filter((n) => n.disciplineIds[0] === discipline.id);
			expect(nodes).toHaveLength(9);
			expect(nodes[0].disciplineRequirements[0].minProficiency).toBe(0);
			for (let i = 1; i < nodes.length; i++) {
				expect(nodes[i].disciplineRequirements[0].minProficiency).toBeGreaterThan(
					nodes[i - 1].disciplineRequirements[0].minProficiency
				);
			}
		}

		for (const seam of CANONICAL_SEAMS) {
			const nodes = seamNodes.filter(
				(n) =>
					n.disciplineIds[0] === seam.leftDisciplineId &&
					n.disciplineIds[1] === seam.rightDisciplineId
			);
			expect(nodes).toHaveLength(4);
			for (let i = 1; i < nodes.length; i++) {
				expect(nodes[i].disciplineRequirements[0].minProficiency).toBeGreaterThan(
					nodes[i - 1].disciplineRequirements[0].minProficiency
				);
			}
		}

		const hasNonMultipleOf50 = MOCK_KNOWLEDGE_DATASET.nodes.some((n) =>
			n.disciplineRequirements.some((r) => r.minProficiency % 50 !== 0)
		);
		expect(hasNonMultipleOf50).toBe(true);

		for (const node of MOCK_KNOWLEDGE_DATASET.nodes) {
			expect(node.disciplineRequirements.length).toBe(node.disciplineIds.length);
			for (const req of node.disciplineRequirements) {
				expect(Number.isInteger(req.minProficiency)).toBe(true);
				expect(req.minProficiency).toBeGreaterThanOrEqual(0);
				expect(req.minProficiency).toBeLessThanOrEqual(999);
				expect(formatProficiency(req.minProficiency)).toMatch(/^\d+\.\d$/);
			}
			const expectedDisplay = formatProficiency(node.disciplineRequirements[0].minProficiency);
			expect(node.shortSummary).toContain(expectedDisplay);
			expect(node.description).toContain(expectedDisplay);
		}
	});

	it('requires both neighboring disciplines independently on all 36 seam nodes (>= 200)', () => {
		const seamNodes = MOCK_KNOWLEDGE_DATASET.nodes.filter((n) => n.disciplineIds.length === 2);
		for (const node of seamNodes) {
			expect(node.disciplineRequirements).toHaveLength(2);
			const [leftReq, rightReq] = node.disciplineRequirements;
			expect(leftReq.minProficiency).toBeGreaterThanOrEqual(200);
			expect(rightReq.minProficiency).toBe(leftReq.minProficiency);
		}

		// Shield Charge requires Heavy Arms 243 AND Defense 243 independently (not summed)
		const shieldCharge = MOCK_KNOWLEDGE_DATASET.nodes.find((n) => n.name === 'Shield Charge')!;
		const failedOnlySum = evaluateKnowledgeNode(
			shieldCharge,
			MOCK_KNOWLEDGE_DATASET,
			makeState({
				proficiencies: { heavy_arms: 500, defense: 100 },
				discoveredNodeIds: shieldCharge.prerequisiteNodeIds
			})
		);
		expect(failedOnlySum.state).toBe('locked');
		expect(failedOnlySum.missingDisciplineRequirements.map((r) => r.disciplineId)).toEqual([
			'defense'
		]);

		const metBoth = evaluateKnowledgeNode(
			shieldCharge,
			MOCK_KNOWLEDGE_DATASET,
			makeState({
				proficiencies: { heavy_arms: 243, defense: 243 },
				discoveredNodeIds: shieldCharge.prerequisiteNodeIds
			})
		);
		expect(metBoth.state).toBe('available');
		expect(metBoth.stratum).toBe('apprentice');
	});

	it('preserves all 13 passive (P) classifications and exact spot-checked requirements', () => {
		const passiveNames = MOCK_KNOWLEDGE_DATASET.nodes
			.filter((n) => n.isPassive)
			.map((n) => n.name)
			.sort();

		expect(passiveNames).toEqual(
			[
				'Iron Grip',
				'Momentum Carry',
				'Steady Footing',
				'Absorption',
				'Edge Alignment',
				'Soft Step',
				'Blindspot',
				'Breath Control',
				'Trail Sense',
				'Field Repair',
				'Mana Sense',
				'Second Wind',
				'Vow of Endurance'
			].sort()
		);

		const evaluated = evaluateKnowledgeGraph(
			MOCK_KNOWLEDGE_DATASET,
			createMockCharacterKnowledgeState()
		);
		expect(evaluated['heavy_arms_titans_fall'].requiredProficiency).toBe(857);
		expect(evaluated['heavy_arms_titans_fall'].stratum).toBe('elite');
		expect(evaluated['defense_aegis_of_stone'].requiredProficiency).toBe(908);
		expect(evaluated['defense_unyielding_wall'].requiredProficiency).toBe(712);
		expect(evaluated['defense_unyielding_wall'].stratum).toBe('veteran');
		expect(evaluated['seam_defense__blades_counterflow'].requiredProficiency).toBe(413);
		expect(evaluated['seam_defense__blades_counterflow'].stratum).toBe('adept');
		expect(evaluated['seam_restoration__heavy_arms_vow_of_endurance'].requiredProficiency).toBe(
			353
		);
		expect(evaluated['seam_restoration__heavy_arms_vow_of_endurance'].node.isPassive).toBe(true);
		expect(evaluated['seam_wildcraft__artifice_plague_alchemist'].requiredProficiency).toBe(896);
		expect(evaluated['seam_arcana__restoration_conduit_of_grace'].requiredProficiency).toBe(903);
	});
});

describe('requirement evaluation and technique independence', () => {
	it('evaluates single-discipline and multi-discipline requirements with missing deltas', () => {
		const single = evaluateDisciplineRequirements(
			[{ disciplineId: 'blades', minProficiency: 250 }],
			{ blades: 200 },
			{ blades: 'Blades' }
		);
		expect(single[0]).toMatchObject({
			disciplineName: 'Blades',
			currentProficiency: 200,
			requiredProficiency: 250,
			missingTenths: 50,
			met: false
		});

		const multi = evaluateDisciplineRequirements(
			[
				{ disciplineId: 'blades', minProficiency: 200 },
				{ disciplineId: 'defense', minProficiency: 250 }
			],
			{ blades: 250, defense: 150 },
			{ blades: 'Blades', defense: 'Defense' }
		);
		expect(multi[0].met).toBe(true);
		expect(multi[1].met).toBe(false);
		expect(multi[1].missingTenths).toBe(100);
	});

	it('detects locked, available, and discovered states with multiple prerequisites', () => {
		const parrying = MOCK_KNOWLEDGE_DATASET.nodes.find(
			(n) => n.id === 'seam_defense__blades_parrying_stance'
		)!;

		const locked = evaluateKnowledgeNode(
			parrying,
			MOCK_KNOWLEDGE_DATASET,
			makeState({
				proficiencies: { defense: 150, blades: 250 },
				discoveredNodeIds: ['blades_feint']
			})
		);
		expect(locked.state).toBe('locked');
		expect(locked.missingDisciplineRequirements.map((r) => r.disciplineId)).toEqual(['defense']);
		expect(locked.missingNodePrerequisites.map((p) => p.nodeId)).toEqual(['defense_shield_bash']);

		const available = evaluateKnowledgeNode(
			parrying,
			MOCK_KNOWLEDGE_DATASET,
			makeState({
				proficiencies: { defense: 212, blades: 212 },
				discoveredNodeIds: ['defense_shield_bash', 'blades_feint']
			})
		);
		expect(available.state).toBe('available');
		expect(available.canDiscover).toBe(true);

		const discovered = evaluateKnowledgeNode(
			parrying,
			MOCK_KNOWLEDGE_DATASET,
			makeState({
				proficiencies: { defense: 212, blades: 212 },
				discoveredNodeIds: [
					'defense_shield_bash',
					'blades_feint',
					'seam_defense__blades_parrying_stance'
				]
			})
		);
		expect(discovered.state).toBe('discovered');
		expect(discovered.canDiscover).toBe(false);
	});

	it('tracks neighbors and evaluates shared techniques independently from unlocking nodes', () => {
		expect(getTechniqueSourceNodeIds('tech_riposte', MOCK_KNOWLEDGE_DATASET).sort()).toEqual([
			'blades_riposte',
			'seam_defense__blades_parrying_stance'
		]);

		const riposteTech = MOCK_KNOWLEDGE_DATASET.techniques['tech_riposte'];
		const state = makeState({
			proficiencies: { defense: 212, blades: 212 },
			discoveredNodeIds: ['seam_defense__blades_parrying_stance'],
			discoveredTechniqueIds: []
		});
		const evalTech = evaluateTechnique(riposteTech, MOCK_KNOWLEDGE_DATASET, state);
		expect(evalTech.unlockedByAnyDiscoveredNode).toBe(true);
		expect(evalTech.allProficiencyRequirementsMet).toBe(false);
		expect(evalTech.disciplineRequirements[0].missingTenths).toBe(51);

		const neighbors = getConnectedNodeIds(
			'seam_defense__blades_parrying_stance',
			MOCK_KNOWLEDGE_DATASET
		);
		expect(neighbors.has('defense_shield_bash')).toBe(true);
		expect(neighbors.has('blades_feint')).toBe(true);
		expect(neighbors.has('seam_defense__blades_pommel_check')).toBe(true);

		const bounds = computeGraphBounds(MOCK_KNOWLEDGE_DATASET.nodes, 100);
		expect(bounds.width).toBeGreaterThan(0);
	});
});
