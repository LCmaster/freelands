import { describe, expect, it } from 'vitest';
import { CANONICAL_DISCIPLINES, CANONICAL_SEAMS, MOCK_KNOWLEDGE_DATASET } from './mock-data';
import {
	areAdjacentDisciplines,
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

function makeSyntheticGraphDataset(): KnowledgeGraphDataset {
	const nodes = [
		{
			id: 'blades_quick_slash',
			name: 'Quick Slash',
			shortSummary: 'Test node',
			description: 'Synthetic starter node',
			disciplineIds: ['blades'],
			disciplineRequirements: [{ disciplineId: 'blades', minProficiency: 0 }],
			prerequisiteNodeIds: [],
			techniqueIds: [],
			position: { x: 0, y: 0 }
		},
		{
			id: 'blades_feint',
			name: 'Feint',
			shortSummary: 'Test node',
			description: 'Synthetic blades node',
			disciplineIds: ['blades'],
			disciplineRequirements: [{ disciplineId: 'blades', minProficiency: 92 }],
			prerequisiteNodeIds: ['blades_quick_slash'],
			techniqueIds: [],
			position: { x: 0, y: 0 }
		},
		{
			id: 'blades_edge_alignment',
			name: 'Edge Alignment',
			shortSummary: 'Test node',
			description: 'Synthetic blades node',
			disciplineIds: ['blades'],
			disciplineRequirements: [{ disciplineId: 'blades', minProficiency: 154 }],
			prerequisiteNodeIds: ['blades_quick_slash'],
			techniqueIds: [],
			position: { x: 0, y: 0 }
		},
		{
			id: 'blades_riposte',
			name: 'Riposte',
			shortSummary: 'Test node',
			description: 'Synthetic blades node',
			disciplineIds: ['blades'],
			disciplineRequirements: [{ disciplineId: 'blades', minProficiency: 263 }],
			prerequisiteNodeIds: ['blades_feint', 'blades_edge_alignment'],
			techniqueIds: [],
			position: { x: 0, y: 0 }
		},
		{
			id: 'stealth_distract',
			name: 'Distract',
			shortSummary: 'Test node',
			description: 'Synthetic stealth node',
			disciplineIds: ['stealth'],
			disciplineRequirements: [{ disciplineId: 'stealth', minProficiency: 61 }],
			prerequisiteNodeIds: [],
			techniqueIds: [],
			position: { x: 0, y: 0 }
		},
		{
			id: 'seam_blades__stealth_hamstring',
			name: 'Hamstring',
			shortSummary: 'Test seam node',
			description: 'Synthetic seam node',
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
			description: 'Synthetic seam node',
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
			name: 'Unarmed Pending 1',
			shortSummary: 'Pending node',
			description: 'Synthetic pending node',
			pendingDesign: true,
			disciplineIds: ['unarmed'],
			disciplineRequirements: [],
			prerequisiteNodeIds: [],
			techniqueIds: [],
			position: { x: 0, y: 0 }
		},
		{
			id: 'unarmed_pending_2',
			name: 'Unarmed Pending 2',
			shortSummary: 'Pending node',
			description: 'Synthetic pending node',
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
		)
	};
}

describe('canonical 9-discipline Unarmed closed-ring topology', () => {
	it('defines the exact 9 canonical disciplines with exact display names and IDs', () => {
		expect(CANONICAL_DISCIPLINES.map((d) => [d.name, d.id])).toEqual([
			['Heavy Arms', 'heavy_arms'],
			['Blades', 'blades'],
			['Stealth', 'stealth'],
			['Marksmanship', 'marksmanship'],
			['Wildcraft', 'wildcraft'],
			['Artifice', 'artifice'],
			['Arcana', 'arcana'],
			['Restoration', 'restoration'],
			['Unarmed', 'unarmed']
		]);
	});

	it('preserves exact LeftID/RightID adjacency and closes the ring between Unarmed and Heavy Arms', () => {
		const expectedNeighbors: Record<string, { leftId: string; rightId: string }> = {
			heavy_arms: { leftId: 'unarmed', rightId: 'blades' },
			blades: { leftId: 'heavy_arms', rightId: 'stealth' },
			stealth: { leftId: 'blades', rightId: 'marksmanship' },
			marksmanship: { leftId: 'stealth', rightId: 'wildcraft' },
			wildcraft: { leftId: 'marksmanship', rightId: 'artifice' },
			artifice: { leftId: 'wildcraft', rightId: 'arcana' },
			arcana: { leftId: 'artifice', rightId: 'restoration' },
			restoration: { leftId: 'arcana', rightId: 'unarmed' },
			unarmed: { leftId: 'restoration', rightId: 'heavy_arms' }
		};

		for (const disc of CANONICAL_DISCIPLINES) {
			expect({ leftId: disc.leftId, rightId: disc.rightId }).toEqual(expectedNeighbors[disc.id]);
		}

		const layout = computeRadialLayout(MOCK_KNOWLEDGE_DATASET);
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

		const wrapSeam = findAdjacentSeam(['unarmed', 'heavy_arms'], MOCK_KNOWLEDGE_DATASET);
		expect(wrapSeam?.archetypeName).toBe('Brawler / Grappler');
		expect(areAdjacentDisciplines('unarmed', 'heavy_arms', MOCK_KNOWLEDGE_DATASET)).toBe(true);
		expect(areAdjacentDisciplines('heavy_arms', 'unarmed', MOCK_KNOWLEDGE_DATASET)).toBe(true);
	});

	it('preserves the 9 canonical adjacent seams accurately', () => {
		expect(CANONICAL_SEAMS).toHaveLength(9);
		expect(
			CANONICAL_SEAMS.map((s) => [s.leftDisciplineId, s.rightDisciplineId, s.archetypeName])
		).toEqual([
			['heavy_arms', 'blades', 'Knight / Vanguard'],
			['blades', 'stealth', 'Assassin / Rogue'],
			['stealth', 'marksmanship', 'Sniper / Stalker'],
			['marksmanship', 'wildcraft', 'Ranger / Hunter'],
			['wildcraft', 'artifice', 'Trapper / Alchemist'],
			['artifice', 'arcana', 'Spellwright / Enchanter'],
			['arcana', 'restoration', 'Sage / Mystic'],
			['restoration', 'unarmed', 'Ascetic / Monk'],
			['unarmed', 'heavy_arms', 'Brawler / Grappler']
		]);
	});

	it('does not treat non-adjacent poles as adjacent disciplines or seams', () => {
		expect(areAdjacentDisciplines('blades', 'marksmanship', MOCK_KNOWLEDGE_DATASET)).toBe(false);
		expect(areAdjacentDisciplines('blades', 'wildcraft', MOCK_KNOWLEDGE_DATASET)).toBe(false);
		expect(areAdjacentDisciplines('unarmed', 'arcana', MOCK_KNOWLEDGE_DATASET)).toBe(false);
		expect(findAdjacentSeam(['blades', 'arcana'], MOCK_KNOWLEDGE_DATASET)).toBeNull();
	});
});

describe('radial discipline wheel and empty-node layout', () => {
	it('renders the 9 sectors, 9 seams, and 5 stratum rings with zero nodes on default dataset', () => {
		const layout = computeRadialLayout(MOCK_KNOWLEDGE_DATASET);
		expect(layout.sectors).toHaveLength(9);
		expect(layout.seams).toHaveLength(9);
		expect(layout.nodes).toHaveLength(0);
		expect(layout.stratumRings.map((r) => r.proficiency)).toEqual([0, 200, 400, 600, 800]);

		const expectedStep = (Math.PI * 2) / 9;
		for (let i = 1; i < layout.sectors.length; i++) {
			const diff = layout.sectors[i].centerAngle - layout.sectors[i - 1].centerAngle;
			expect(diff).toBeCloseTo(expectedStep, 6);
		}

		const sector = layout.sectorsByDisciplineId['blades'];
		const wedge = buildSectorWedgePath(sector.startAngle, sector.endAngle, 116, layout.outerRadius);
		expect(wedge).toContain('A ');
		expect(wedge).not.toContain('NaN');

		const bounds = computeSectorFocusBounds('blades', layout);
		expect(bounds.width).toBeGreaterThan(layout.outerRadius * 0.5);
		expect(bounds.height).toBeGreaterThan(layout.outerRadius * 0.5);
	});
});

describe('requirement-driven radial node layout algorithm', () => {
	it('spaces nodes strictly by individual proficiency requirement inside each stratum', () => {
		const layout = computeRadialLayout(makeSyntheticGraphDataset());

		expect(layout.nodesById['blades_quick_slash'].radius).toBeLessThan(
			layout.nodesById['blades_feint'].radius
		);
		expect(layout.nodesById['blades_feint'].radius).toBeLessThan(
			layout.nodesById['blades_edge_alignment'].radius
		);

		const hamstring = layout.nodesById['seam_blades__stealth_hamstring'];
		const throatCut = layout.nodesById['seam_blades__stealth_throat_cut'];
		const riposte = layout.nodesById['blades_riposte'];

		expect(hamstring.seamId).toBe('blades__stealth');
		expect(hamstring.angle).toBeCloseTo(layout.seamsById['blades__stealth'].angle, 6);
		expect(hamstring.radius).toBeCloseTo(radiusForProficiency(256), 6);
		expect(riposte.radius).toBeCloseTo(radiusForProficiency(263), 6);
		expect(throatCut.radius).toBeGreaterThan(riposte.radius);
	});

	it('is completely independent of input node ordering (including pending-design nodes)', () => {
		const dataset = makeSyntheticGraphDataset();
		const reversedDataset: KnowledgeGraphDataset = {
			...dataset,
			nodes: [...dataset.nodes].reverse()
		};

		const normal = computeRadialLayout(dataset);
		const reversed = computeRadialLayout(reversedDataset);

		for (const node of dataset.nodes) {
			const a = normal.nodesById[node.id];
			const b = reversed.nodesById[node.id];
			expect(b.x).toBeCloseTo(a.x, 6);
			expect(b.y).toBeCloseTo(a.y, 6);
			expect(b.radius).toBeCloseTo(a.radius, 6);
			expect(normalizeAngle(b.angle - a.angle)).toBeCloseTo(0, 6);
		}
	});

	it('places synthetic nodes without pairwise plaque overlap', () => {
		const layout = computeRadialLayout(makeSyntheticGraphDataset());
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
		const dataset = makeSyntheticGraphDataset();
		const layout = computeRadialLayout(dataset);
		let foundCross = false;
		let foundIntra = false;

		for (const conn of dataset.connections) {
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

		const bounds = computeSectorFocusBounds('blades', layout);
		expect(bounds.width).toBeGreaterThan(0);
		expect(bounds.height).toBeGreaterThan(0);
	});

	it('places multiple pure and seam nodes with identical requirements side by side on the exact same radius', () => {
		const base = makeSyntheticGraphDataset();
		const dataset: KnowledgeGraphDataset = {
			...base,
			nodes: [
				...base.nodes,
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
					id: 'test_seam_bs_256_extra',
					name: 'Assassin 256 Extra',
					shortSummary: 'Test seam node',
					description: 'Same-requirement seam node',
					disciplineIds: ['blades', 'stealth'],
					disciplineRequirements: [
						{ disciplineId: 'blades', minProficiency: 256 },
						{ disciplineId: 'stealth', minProficiency: 256 }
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
		const hamstring = layout.nodesById['seam_blades__stealth_hamstring'];
		const seamExtra = layout.nodesById['test_seam_bs_256_extra'];

		expect(bladeA.radius).toBeCloseTo(riposte.radius, 6);
		expect(seamExtra.radius).toBeCloseTo(hamstring.radius, 6);
		expect(Math.abs(normalizeAngle(bladeA.angle - riposte.angle))).toBeGreaterThan(0.05);
		expect(Math.abs(normalizeAngle(seamExtra.angle - hamstring.angle))).toBeGreaterThan(0.05);
	});
});
