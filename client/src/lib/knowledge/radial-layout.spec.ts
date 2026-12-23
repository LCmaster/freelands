import { describe, expect, it } from 'vitest';
import {
	CANONICAL_DISCIPLINES,
	CANONICAL_SEAMS,
	CANONICAL_TRIADS,
	MOCK_KNOWLEDGE_DATASET
} from './mock-data';
import {
	areAdjacentDisciplines,
	buildArcPath,
	buildRadialEdgePath,
	buildSectorWedgePath,
	computeRadialLayout,
	computeSectorFocusBounds,
	findAdjacentSeam,
	isCrossDisciplineConnection,
	normalizeAngle,
	RADIAL_NODE_HEIGHT,
	RADIAL_NODE_WIDTH,
	radiusForProficiency
} from './radial-layout';
import type { KnowledgeGraphDataset } from './types';

describe('canonical 9-discipline closed-ring topology', () => {
	it('defines the exact 9 canonical disciplines with exact display names and IDs', () => {
		expect(CANONICAL_DISCIPLINES.map((d) => [d.name, d.id])).toEqual([
			['Heavy Arms', 'heavy_arms'],
			['Defense', 'defense'],
			['Blades', 'blades'],
			['Stealth', 'stealth'],
			['Marksmanship', 'marksmanship'],
			['Wildcraft', 'wildcraft'],
			['Artifice', 'artifice'],
			['Arcana', 'arcana'],
			['Restoration', 'restoration']
		]);
	});

	it('preserves exact LeftID/RightID adjacency and closes the ring between Restoration and Heavy Arms', () => {
		const expectedNeighbors: Record<string, { leftId: string; rightId: string }> = {
			heavy_arms: { leftId: 'restoration', rightId: 'defense' },
			defense: { leftId: 'heavy_arms', rightId: 'blades' },
			blades: { leftId: 'defense', rightId: 'stealth' },
			stealth: { leftId: 'blades', rightId: 'marksmanship' },
			marksmanship: { leftId: 'stealth', rightId: 'wildcraft' },
			wildcraft: { leftId: 'marksmanship', rightId: 'artifice' },
			artifice: { leftId: 'wildcraft', rightId: 'arcana' },
			arcana: { leftId: 'artifice', rightId: 'restoration' },
			restoration: { leftId: 'arcana', rightId: 'heavy_arms' }
		};

		for (const disc of CANONICAL_DISCIPLINES) {
			expect({ leftId: disc.leftId, rightId: disc.rightId }).toEqual(expectedNeighbors[disc.id]);
		}

		const layout = computeRadialLayout(MOCK_KNOWLEDGE_DATASET);
		expect(layout.sectors.map((s) => s.disciplineId)).toEqual([
			'heavy_arms',
			'defense',
			'blades',
			'stealth',
			'marksmanship',
			'wildcraft',
			'artifice',
			'arcana',
			'restoration'
		]);

		const wrapSeam = findAdjacentSeam(['restoration', 'heavy_arms'], MOCK_KNOWLEDGE_DATASET);
		expect(wrapSeam?.archetypeName).toBe('Templar / Cleric');
		expect(areAdjacentDisciplines('restoration', 'heavy_arms', MOCK_KNOWLEDGE_DATASET)).toBe(true);
		expect(areAdjacentDisciplines('heavy_arms', 'restoration', MOCK_KNOWLEDGE_DATASET)).toBe(true);
	});

	it('preserves the 3 thematic triads and 9 adjacent seams accurately', () => {
		expect(CANONICAL_TRIADS.map((t) => [t.name, t.disciplineIds])).toEqual([
			['Frontline', ['heavy_arms', 'defense', 'blades']],
			['Skirmish & Field', ['stealth', 'marksmanship', 'wildcraft']],
			['Craft & Mystic', ['artifice', 'arcana', 'restoration']]
		]);

		expect(CANONICAL_SEAMS).toHaveLength(9);
		expect(
			CANONICAL_SEAMS.map((s) => [s.leftDisciplineId, s.rightDisciplineId, s.archetypeName])
		).toEqual([
			['heavy_arms', 'defense', 'Juggernaut / Guardian'],
			['defense', 'blades', 'Knight / Duelist'],
			['blades', 'stealth', 'Assassin / Rogue'],
			['stealth', 'marksmanship', 'Sniper / Stalker'],
			['marksmanship', 'wildcraft', 'Ranger / Hunter'],
			['wildcraft', 'artifice', 'Trapper / Alchemist'],
			['artifice', 'arcana', 'Spellwright / Enchanter'],
			['arcana', 'restoration', 'Sage / Mystic'],
			['restoration', 'heavy_arms', 'Templar / Cleric']
		]);
	});

	it('does not treat opposing poles as adjacent disciplines or seams', () => {
		expect(areAdjacentDisciplines('defense', 'marksmanship', MOCK_KNOWLEDGE_DATASET)).toBe(false);
		expect(areAdjacentDisciplines('defense', 'wildcraft', MOCK_KNOWLEDGE_DATASET)).toBe(false);
		expect(areAdjacentDisciplines('blades', 'artifice', MOCK_KNOWLEDGE_DATASET)).toBe(false);
		expect(areAdjacentDisciplines('blades', 'arcana', MOCK_KNOWLEDGE_DATASET)).toBe(false);

		expect(findAdjacentSeam(['blades', 'arcana'], MOCK_KNOWLEDGE_DATASET)).toBeNull();
		expect(findAdjacentSeam(['defense', 'wildcraft'], MOCK_KNOWLEDGE_DATASET)).toBeNull();
	});
});

describe('requirement-driven radial layout (117 nodes)', () => {
	it('places all 117 nodes deterministically with 5 stratum boundary rings', () => {
		const layout = computeRadialLayout(MOCK_KNOWLEDGE_DATASET);
		expect(layout.sectors).toHaveLength(9);
		expect(layout.seams).toHaveLength(9);
		expect(layout.triads).toHaveLength(3);
		expect(layout.nodes).toHaveLength(117);
		expect(layout.stratumRings.map((r) => r.proficiency)).toEqual([0, 200, 400, 600, 800]);

		const expectedStep = (Math.PI * 2) / 9;
		for (let i = 1; i < layout.sectors.length; i++) {
			const diff = layout.sectors[i].centerAngle - layout.sectors[i - 1].centerAngle;
			expect(diff).toBeCloseTo(expectedStep, 6);
		}
	});

	it('spaces nodes strictly by individual proficiency requirement even inside the same stratum', () => {
		const layout = computeRadialLayout(MOCK_KNOWLEDGE_DATASET);

		// Defense Novice stratum: Brace (0) < Shield Bash (58) < Steady Footing (143)
		expect(layout.nodesById['defense_brace'].radius).toBeLessThan(
			layout.nodesById['defense_shield_bash'].radius
		);
		expect(layout.nodesById['defense_shield_bash'].radius).toBeLessThan(
			layout.nodesById['defense_steady_footing'].radius
		);

		// Seam nodes sit on their shared seam ray at their shared proficiency radius
		const shieldCharge = layout.nodesById['seam_heavy_arms__defense_shield_charge'];
		const parryingStance = layout.nodesById['seam_defense__blades_parrying_stance'];
		const riposte = layout.nodesById['blades_riposte'];

		expect(shieldCharge.seamId).toBe('heavy_arms__defense');
		expect(shieldCharge.angle).toBeCloseTo(layout.seamsById['heavy_arms__defense'].angle, 6);
		expect(parryingStance.radius).toBeCloseTo(radiusForProficiency(212), 6);
		expect(shieldCharge.radius).toBeCloseTo(radiusForProficiency(243), 6);
		expect(shieldCharge.radius).toBeGreaterThan(parryingStance.radius);
		expect(riposte.radius).toBeCloseTo(radiusForProficiency(263), 6);
		expect(riposte.radius).toBeGreaterThan(shieldCharge.radius);
	});

	it('is completely independent of input node ordering', () => {
		const reversedDataset: KnowledgeGraphDataset = {
			...MOCK_KNOWLEDGE_DATASET,
			nodes: [...MOCK_KNOWLEDGE_DATASET.nodes].reverse()
		};

		const normal = computeRadialLayout(MOCK_KNOWLEDGE_DATASET);
		const reversed = computeRadialLayout(reversedDataset);

		for (const node of MOCK_KNOWLEDGE_DATASET.nodes) {
			const a = normal.nodesById[node.id];
			const b = reversed.nodesById[node.id];
			expect(b.x).toBeCloseTo(a.x, 6);
			expect(b.y).toBeCloseTo(a.y, 6);
			expect(b.radius).toBeCloseTo(a.radius, 6);
			expect(normalizeAngle(b.angle - a.angle)).toBeCloseTo(0, 6);
		}
	});

	it('places all 117 nodes without pairwise plaque overlap', () => {
		const layout = computeRadialLayout(MOCK_KNOWLEDGE_DATASET);
		const minClearanceX = RADIAL_NODE_WIDTH - 4;
		const minClearanceY = RADIAL_NODE_HEIGHT - 4;

		for (let i = 0; i < layout.nodes.length; i++) {
			for (let j = i + 1; j < layout.nodes.length; j++) {
				const a = layout.nodes[i];
				const b = layout.nodes[j];
				const overlapsX = Math.abs(a.x - b.x) < minClearanceX;
				const overlapsY = Math.abs(a.y - b.y) < minClearanceY;
				expect(overlapsX && overlapsY).toBe(false);
			}
		}
	});

	it('detects cross-discipline edges and emits valid SVG paths without NaN', () => {
		const layout = computeRadialLayout(MOCK_KNOWLEDGE_DATASET);
		let foundCross = false;
		let foundIntra = false;

		for (const conn of MOCK_KNOWLEDGE_DATASET.connections) {
			const from = layout.nodesById[conn.fromNodeId];
			const to = layout.nodesById[conn.toNodeId];
			const isCross = isCrossDisciplineConnection(from, to);
			const path = buildRadialEdgePath(from, to, isCross);

			expect(path).toMatch(/^M .+ C .+$/);
			expect(path).not.toContain('NaN');
			if (isCross) foundCross = true;
			else foundIntra = true;
		}

		expect(foundCross).toBe(true);
		expect(foundIntra).toBe(true);

		const sector = layout.sectorsByDisciplineId['blades'];
		const wedge = buildSectorWedgePath(sector.startAngle, sector.endAngle, 116, layout.outerRadius);
		expect(wedge).toContain('A ');
		expect(wedge).not.toContain('NaN');

		const triad = layout.triads[0];
		const arc = buildArcPath(triad.startAngle, triad.endAngle, triad.arcRadius);
		expect(arc).toContain('A ');
		expect(arc).not.toContain('NaN');

		const bounds = computeSectorFocusBounds('blades', layout);
		expect(bounds.width).toBeGreaterThan(0);
		expect(bounds.height).toBeGreaterThan(0);
	});

	it('places multiple pure and seam nodes with identical requirements side by side on the exact same radius', () => {
		const dataset: KnowledgeGraphDataset = {
			...MOCK_KNOWLEDGE_DATASET,
			nodes: [
				...MOCK_KNOWLEDGE_DATASET.nodes,
				{
					id: 'test_blade_263_a',
					name: 'Blade 263 A',
					shortSummary: 'Test node',
					description: 'Same-requirement pure node A',
					disciplineIds: ['blades'],
					disciplineRequirements: [{ disciplineId: 'blades', minProficiency: 263 }],
					prerequisiteNodeIds: [],
					techniqueIds: [],
					position: { x: 0, y: 0 }
				},
				{
					id: 'test_blade_263_b',
					name: 'Blade 263 B',
					shortSummary: 'Test node',
					description: 'Same-requirement pure node B',
					disciplineIds: ['blades'],
					disciplineRequirements: [{ disciplineId: 'blades', minProficiency: 263 }],
					prerequisiteNodeIds: [],
					techniqueIds: [],
					position: { x: 0, y: 0 }
				},
				{
					id: 'test_seam_juggernaut_243_extra',
					name: 'Juggernaut 243 Extra',
					shortSummary: 'Test seam node',
					description: 'Same-requirement seam node',
					disciplineIds: ['heavy_arms', 'defense'],
					disciplineRequirements: [
						{ disciplineId: 'heavy_arms', minProficiency: 243 },
						{ disciplineId: 'defense', minProficiency: 243 }
					],
					prerequisiteNodeIds: [],
					techniqueIds: [],
					position: { x: 0, y: 0 }
				}
			]
		};

		const layout = computeRadialLayout(dataset);
		const riposte = layout.nodesById['blades_riposte'];
		const bladeA = layout.nodesById['test_blade_263_a'];
		const bladeB = layout.nodesById['test_blade_263_b'];
		const juggBase = layout.nodesById['seam_heavy_arms__defense_shield_charge'];
		const juggExtra = layout.nodesById['test_seam_juggernaut_243_extra'];
		const jugg358 = layout.nodesById['seam_heavy_arms__defense_staggering_wall'];

		// Identical proficiency requirement => exact same progression radius (zero radial staggering)
		expect(bladeA.radius).toBeCloseTo(riposte.radius, 6);
		expect(bladeB.radius).toBeCloseTo(riposte.radius, 6);
		expect(juggExtra.radius).toBeCloseTo(juggBase.radius, 6);
		expect(jugg358.radius).toBeGreaterThan(juggBase.radius);

		// Lateral positions remain distinct and evenly spaced
		expect(Math.abs(normalizeAngle(bladeA.angle - riposte.angle))).toBeGreaterThan(0.05);
		expect(Math.abs(normalizeAngle(bladeB.angle - bladeA.angle))).toBeGreaterThan(0.05);
		expect(Math.abs(normalizeAngle(juggExtra.angle - juggBase.angle))).toBeGreaterThan(0.05);

		// Same-ring edge renders a valid curved SVG path without NaN
		const sameRingEdge = buildRadialEdgePath(riposte, bladeA, false);
		expect(sameRingEdge).toMatch(/^M .+ C .+$/);
		expect(sameRingEdge).not.toContain('NaN');

		// Zero pairwise plaque overlaps across the expanded dataset
		const minClearanceX = RADIAL_NODE_WIDTH - 4;
		const minClearanceY = RADIAL_NODE_HEIGHT - 4;
		for (let i = 0; i < layout.nodes.length; i++) {
			for (let j = i + 1; j < layout.nodes.length; j++) {
				const a = layout.nodes[i];
				const b = layout.nodes[j];
				const overlapsX = Math.abs(a.x - b.x) < minClearanceX;
				const overlapsY = Math.abs(a.y - b.y) < minClearanceY;
				expect(overlapsX && overlapsY).toBe(false);
			}
		}
	});

	it('aligns multiple nodes at minimum (0) and maximum (900/999) proficiency levels', () => {
		const dataset: KnowledgeGraphDataset = {
			...MOCK_KNOWLEDGE_DATASET,
			nodes: [
				...MOCK_KNOWLEDGE_DATASET.nodes,
				{
					id: 'test_min_zero_extra',
					name: 'Zero Extra',
					shortSummary: 'Test min node',
					description: 'Extra node at minimum proficiency 0',
					disciplineIds: ['blades'],
					disciplineRequirements: [{ disciplineId: 'blades', minProficiency: 0 }],
					prerequisiteNodeIds: [],
					techniqueIds: [],
					position: { x: 0, y: 0 }
				},
				{
					id: 'test_max_999_a',
					name: 'Max 999 A',
					shortSummary: 'Test max node A',
					description: 'Extra node at maximum proficiency 999',
					disciplineIds: ['arcana'],
					disciplineRequirements: [{ disciplineId: 'arcana', minProficiency: 999 }],
					prerequisiteNodeIds: [],
					techniqueIds: [],
					position: { x: 0, y: 0 }
				},
				{
					id: 'test_max_999_b',
					name: 'Max 999 B',
					shortSummary: 'Test max node B',
					description: 'Extra node at maximum proficiency 999',
					disciplineIds: ['arcana'],
					disciplineRequirements: [{ disciplineId: 'arcana', minProficiency: 999 }],
					prerequisiteNodeIds: [],
					techniqueIds: [],
					position: { x: 0, y: 0 }
				}
			]
		};

		const layout = computeRadialLayout(dataset);
		const quickSlash = layout.nodesById['blades_quick_slash'];
		const zeroExtra = layout.nodesById['test_min_zero_extra'];
		const aegis = layout.nodesById['defense_aegis_of_stone'];
		const astral = layout.nodesById['arcana_astral_convergence'];
		const maxA = layout.nodesById['test_max_999_a'];
		const maxB = layout.nodesById['test_max_999_b'];

		expect(zeroExtra.radius).toBeCloseTo(quickSlash.radius, 6);
		expect(Math.abs(normalizeAngle(zeroExtra.angle - quickSlash.angle))).toBeGreaterThan(0.05);

		expect(maxA.radius).toBeCloseTo(maxB.radius, 6);
		expect(aegis.radius).toBeGreaterThan(astral.radius);
		expect(maxA.radius).toBeGreaterThan(aegis.radius);
		expect(Math.abs(normalizeAngle(maxA.angle - maxB.angle))).toBeGreaterThan(0.01);
	});
});
