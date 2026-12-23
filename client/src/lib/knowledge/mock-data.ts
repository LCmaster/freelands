import { formatProficiency } from './evaluation';
import type {
	CharacterKnowledgeState,
	DisciplinePresentation,
	DisciplineSeamPresentation,
	KnowledgeConnection,
	KnowledgeGraphDataset,
	KnowledgeNode,
	Stratum,
	TechniqueReference,
	ThematicTriadPresentation
} from './types';

/**
 * CANONICAL 9-DISCIPLINE TOPOLOGY (UNARMED REPLACING DEFENSE)
 *
 * Mirrors `server/internal/progression/catalog.go` for unit tests and initial empty-state
 * rendering before `GET /api/progression/catalog` resolves.
 * Live gameplay consumes authoritative catalog and character state from the server.
 */
export const MOCK_DATA_BANNER = 'Loading live server progression catalog…';

export const CANONICAL_DISCIPLINES: DisciplinePresentation[] = [
	{
		id: 'heavy_arms',
		name: 'Heavy Arms',
		description: 'Heavy weapons, crushing force, and armor penetration.',
		leftId: 'unarmed',
		rightId: 'blades',
		accentColor: '#b56045',
		sigil: 'axe'
	},
	{
		id: 'blades',
		name: 'Blades',
		description: 'Balanced bladed weaponry, precision strikes, and stamina efficiency.',
		leftId: 'heavy_arms',
		rightId: 'stealth',
		accentColor: '#c48a47',
		sigil: 'blade'
	},
	{
		id: 'stealth',
		name: 'Stealth',
		description: 'Concealment, reduced detection, and ambush precision.',
		leftId: 'blades',
		rightId: 'marksmanship',
		accentColor: '#78718a',
		sigil: 'stealth'
	},
	{
		id: 'marksmanship',
		name: 'Marksmanship',
		description: 'Ranged precision, bowcraft, and attack accuracy.',
		leftId: 'stealth',
		rightId: 'wildcraft',
		accentColor: '#7b9a62',
		sigil: 'bow'
	},
	{
		id: 'wildcraft',
		name: 'Wildcraft',
		description: 'Gathering, foraging, tracking, and wilderness survival.',
		leftId: 'marksmanship',
		rightId: 'artifice',
		accentColor: '#5d8d6e',
		sigil: 'leaf'
	},
	{
		id: 'artifice',
		name: 'Artifice',
		description: 'Traps, alchemy, coatings, and equipment maintenance.',
		leftId: 'wildcraft',
		rightId: 'arcana',
		accentColor: '#b58c56',
		sigil: 'anvil'
	},
	{
		id: 'arcana',
		name: 'Arcana',
		description: 'Spellcasting potency and focused arcane theory.',
		leftId: 'artifice',
		rightId: 'restoration',
		accentColor: '#8d74a8',
		sigil: 'rune'
	},
	{
		id: 'restoration',
		name: 'Restoration',
		description: 'Healing potency, cleansing, and sustained recovery.',
		leftId: 'arcana',
		rightId: 'unarmed',
		accentColor: '#c9a659',
		sigil: 'restoration'
	},
	{
		id: 'unarmed',
		name: 'Unarmed',
		description: 'Bare-handed combat mastery and physical conditioning.',
		leftId: 'restoration',
		rightId: 'heavy_arms',
		accentColor: '#a85c52',
		sigil: 'unarmed'
	}
];

export const CANONICAL_TRIADS: ThematicTriadPresentation[] = [];

export const CANONICAL_SEAMS: DisciplineSeamPresentation[] = [
	{
		id: 'heavy_arms__blades',
		leftDisciplineId: 'heavy_arms',
		rightDisciplineId: 'blades',
		archetypeName: 'Knight / Vanguard',
		theme: 'Martial weapon mastery and frontline versatility'
	},
	{
		id: 'blades__stealth',
		leftDisciplineId: 'blades',
		rightDisciplineId: 'stealth',
		archetypeName: 'Assassin / Rogue',
		theme: 'Precision strikes, ambushes, and mobility'
	},
	{
		id: 'stealth__marksmanship',
		leftDisciplineId: 'stealth',
		rightDisciplineId: 'marksmanship',
		archetypeName: 'Sniper / Stalker',
		theme: 'Positioning and unseen ranged takedowns'
	},
	{
		id: 'marksmanship__wildcraft',
		leftDisciplineId: 'marksmanship',
		rightDisciplineId: 'wildcraft',
		archetypeName: 'Ranger / Hunter',
		theme: 'Tracking, terrain mastery, and bowcraft'
	},
	{
		id: 'wildcraft__artifice',
		leftDisciplineId: 'wildcraft',
		rightDisciplineId: 'artifice',
		archetypeName: 'Trapper / Alchemist',
		theme: 'Poisons, snares, and field concoctions'
	},
	{
		id: 'artifice__arcana',
		leftDisciplineId: 'artifice',
		rightDisciplineId: 'arcana',
		archetypeName: 'Spellwright / Enchanter',
		theme: 'Runes, arcane devices, and infused gear'
	},
	{
		id: 'arcana__restoration',
		leftDisciplineId: 'arcana',
		rightDisciplineId: 'restoration',
		archetypeName: 'Sage / Mystic',
		theme: 'Focused spellcasting, wards, and recovery'
	},
	{
		id: 'restoration__unarmed',
		leftDisciplineId: 'restoration',
		rightDisciplineId: 'unarmed',
		archetypeName: 'Ascetic / Monk',
		theme: 'Body discipline, endurance, and inner restoration'
	},
	{
		id: 'unarmed__heavy_arms',
		leftDisciplineId: 'unarmed',
		rightDisciplineId: 'heavy_arms',
		archetypeName: 'Brawler / Grappler',
		theme: 'Raw close-quarters power and brutal impact'
	}
];

interface NodeSpec {
	name: string;
	req: number;
	isPassive?: boolean;
	techniqueIds?: string[];
}

function slugify(name: string): string {
	return name
		.toLowerCase()
		.replaceAll("'", '')
		.replaceAll(/[^a-z0-9]+/g, '_')
		.replaceAll(/^_+|_+$/g, '');
}

const PURE_NODE_SPECS: Partial<Record<string, NodeSpec[]>> = {
	heavy_arms: [
		{ name: 'Cleave', req: 0 },
		{ name: 'Overhead Smash', req: 87 },
		{ name: 'Iron Grip', req: 146, isPassive: true },
		{ name: 'Sundering Blow', req: 214 },
		{ name: 'Sweeping Arc', req: 312 },
		{ name: 'Earthshaker', req: 418 },
		{ name: 'Momentum Carry', req: 513, isPassive: true },
		{ name: 'Crushing Verdict', req: 664 },
		{ name: "Titan's Fall", req: 857 }
	],
	blades: [
		{ name: 'Quick Slash', req: 0 },
		{ name: 'Feint', req: 92 },
		{ name: 'Edge Alignment', req: 154, isPassive: true },
		{ name: 'Riposte', req: 263, techniqueIds: ['tech_riposte'] },
		{ name: 'Lunge', req: 348 },
		{ name: 'Flowing Cut', req: 456, techniqueIds: ['tech_riposte'] },
		{ name: 'Disrupting Strike', req: 558 },
		{ name: 'Thousand Cuts', req: 672 },
		{ name: 'Master Stroke', req: 861 }
	],
	stealth: [
		{ name: 'Low Profile', req: 0 },
		{ name: 'Distract', req: 61 },
		{ name: 'Soft Step', req: 118, isPassive: true },
		{ name: 'Smoke Veil', req: 209 },
		{ name: 'Backstab', req: 307 },
		{ name: 'Shadow Step', req: 414, techniqueIds: ['tech_shadow_step'] },
		{ name: 'Blindspot', req: 546, isPassive: true },
		{ name: 'Vanish', req: 694 },
		{ name: 'Phantom Presence', req: 893 }
	],
	marksmanship: [
		{ name: 'Steady Aim', req: 0 },
		{ name: 'Snap Shot', req: 84 },
		{ name: 'Breath Control', req: 141, isPassive: true },
		{ name: 'Piercing Arrow', req: 246 },
		{ name: 'Pinning Shot', req: 354 },
		{ name: 'Volley', req: 443 },
		{ name: 'Ricochet', req: 516 },
		{ name: 'Deadeye', req: 658 },
		{ name: 'Heartseeker', req: 847 }
	],
	wildcraft: [
		{ name: 'Track Spoor', req: 0 },
		{ name: 'Forage', req: 54 },
		{ name: 'Trail Sense', req: 149, isPassive: true },
		{ name: 'Snare', req: 207 },
		{ name: 'Herbal Poultice', req: 296 },
		{ name: 'Camouflage', req: 409 },
		{ name: 'Beast Call', req: 508 },
		{ name: 'Briar Surge', req: 706 },
		{ name: 'Apex Instinct', req: 914 }
	],
	artifice: [
		{ name: 'Caltrops', req: 0 },
		{ name: 'Oil Flask', req: 96 },
		{ name: 'Field Repair', req: 157, isPassive: true },
		{ name: 'Flash Powder', req: 242 },
		{ name: 'Tripwire', req: 316 },
		{ name: 'Alchemical Bomb', req: 462 },
		{ name: 'Clockwork Decoy', req: 544 },
		{ name: 'Volatile Coating', req: 667 },
		{ name: 'Masterwork Detonation', req: 853 }
	],
	arcana: [
		{ name: 'Spark', req: 0 },
		{ name: 'Light Orb', req: 57, techniqueIds: ['tech_light_orb'] },
		{ name: 'Mana Sense', req: 114, isPassive: true },
		{ name: 'Arcane Bolt', req: 211 },
		{ name: 'Force Push', req: 344 },
		{ name: 'Blink', req: 417 },
		{ name: 'Spell Ward', req: 552 },
		{ name: 'Rift Tear', req: 689 },
		{ name: 'Astral Convergence', req: 904 }
	],
	restoration: [
		{ name: 'Mend', req: 0 },
		{ name: 'Soothe', req: 93 },
		{ name: 'Second Wind', req: 152, isPassive: true },
		{ name: 'Purify', req: 248 },
		{ name: 'Revitalize', req: 357 },
		{ name: 'Sanctuary', req: 451 },
		{ name: 'Lifebond', req: 563 },
		{ name: 'Mass Renewal', req: 714 },
		{ name: 'Miracle of Breath', req: 911, techniqueIds: ['tech_miracle_of_breath'] }
	]
};

const SEAM_NODE_SPECS: Partial<Record<string, NodeSpec[]>> = {
	blades__stealth: [
		{ name: 'Hamstring', req: 256 },
		{ name: 'Throat Cut', req: 349 },
		{ name: 'Vital Strike', req: 458, techniqueIds: ['tech_vital_strike'] },
		{ name: 'Dance of Shadows', req: 848 }
	],
	stealth__marksmanship: [
		{ name: 'Silent Draw', req: 208 },
		{ name: 'Ambush Shot', req: 311 },
		{ name: 'Ghost Arrow', req: 406 },
		{ name: 'Unseen Execution', req: 812 }
	],
	marksmanship__wildcraft: [
		{ name: 'Barbed Arrow', req: 247 },
		{ name: "Hunter's Mark", req: 346 },
		{ name: 'Thorn Volley', req: 454 },
		{ name: "Windrunner's Eye", req: 856 }
	],
	wildcraft__artifice: [
		{ name: 'Venomous Snare', req: 216 },
		{ name: 'Spore Flask', req: 309 },
		{ name: 'Acidic Briar', req: 512 },
		{ name: 'Plague Alchemist', req: 896 }
	],
	artifice__arcana: [
		{ name: 'Runed Caltrops', req: 253 },
		{ name: 'Mana Vial', req: 351 },
		{ name: 'Arcane Mine', req: 448 },
		{ name: 'Aether Construct', req: 844 }
	],
	arcana__restoration: [
		{ name: 'Mana Mend', req: 204 },
		{ name: 'Ward of Light', req: 297 },
		{ name: 'Leyline Sanctuary', req: 496 },
		{ name: 'Conduit of Grace', req: 903 }
	]
};

const PURE_STRATA: Stratum[] = [
	'novice',
	'novice',
	'novice',
	'apprentice',
	'apprentice',
	'adept',
	'adept',
	'veteran',
	'elite'
];

const SEAM_STRATA: Stratum[] = ['apprentice', 'apprentice', 'adept', 'elite'];

export const MOCK_TECHNIQUES: Record<string, TechniqueReference> = {
	tech_riposte: {
		id: 'tech_riposte',
		name: 'Riposte',
		description: 'Blade counter-technique requiring a blade weapon equipped to remain usable.',
		disciplineIds: ['blades'],
		proficiencyRequirements: [{ disciplineId: 'blades', minProficiency: 263 }],
		slotKind: 'reactive',
		resource: 'stamina',
		globalCost: 30,
		disciplineAllocations: [{ disciplineId: 'blades', amount: 20 }],
		requiredWeaponDisciplines: ['blades'],
		effectDefined: false
	},
	tech_light_orb: {
		id: 'tech_light_orb',
		name: 'Light Orb',
		description: 'Sustained arcane illumination technique that can be toggled on and off.',
		disciplineIds: ['arcana'],
		proficiencyRequirements: [{ disciplineId: 'arcana', minProficiency: 57 }],
		slotKind: 'sustained',
		resource: 'focus',
		globalCost: 20,
		disciplineAllocations: [{ disciplineId: 'arcana', amount: 15 }],
		effectDefined: false
	},
	tech_shadow_step: {
		id: 'tech_shadow_step',
		name: 'Shadow Step',
		description: 'Reactive stealth technique; runtime combat effect pending finalization.',
		disciplineIds: ['stealth'],
		proficiencyRequirements: [{ disciplineId: 'stealth', minProficiency: 414 }],
		slotKind: 'reactive',
		resource: 'stamina',
		globalCost: 35,
		disciplineAllocations: [{ disciplineId: 'stealth', amount: 25 }],
		effectDefined: false
	},
	tech_vital_strike: {
		id: 'tech_vital_strike',
		name: 'Vital Strike',
		description:
			'Convergent Blades — Stealth strike. Global specialization cost is counted once while allocating across both disciplines.',
		disciplineIds: ['blades', 'stealth'],
		proficiencyRequirements: [
			{ disciplineId: 'blades', minProficiency: 458 },
			{ disciplineId: 'stealth', minProficiency: 458 }
		],
		slotKind: 'one_time',
		resource: 'stamina',
		globalCost: 50,
		disciplineAllocations: [
			{ disciplineId: 'blades', amount: 25 },
			{ disciplineId: 'stealth', amount: 25 }
		],
		requiredWeaponDisciplines: ['blades'],
		effectDefined: false
	},
	tech_miracle_of_breath: {
		id: 'tech_miracle_of_breath',
		name: 'Miracle of Breath',
		description: 'Elite Restoration passive technique; runtime effect pending finalization.',
		disciplineIds: ['restoration'],
		proficiencyRequirements: [{ disciplineId: 'restoration', minProficiency: 911 }],
		slotKind: 'passive',
		resource: 'focus',
		globalCost: 50,
		disciplineAllocations: [{ disciplineId: 'restoration', amount: 35 }],
		effectDefined: false
	}
};

function buildNodes(): KnowledgeNode[] {
	const pureIdsByDiscipline: Record<string, string[]> = {};
	const nodes: KnowledgeNode[] = [];

	for (const discipline of CANONICAL_DISCIPLINES) {
		const specs = PURE_NODE_SPECS[discipline.id];
		if (!specs) {
			const ids: string[] = [];
			for (let i = 0; i < 9; i++) {
				const id = `${discipline.id}_pending_${i + 1}`;
				ids.push(id);
				nodes.push({
					id,
					name: `${discipline.name} Node ${i + 1} (Pending)`,
					shortSummary:
						'Pending design — final node definition and requirements are not yet finalized.',
					description: `Structural ${discipline.name} ${PURE_STRATA[i]} slot preserved in the 117-node knowledge graph.`,
					stratum: PURE_STRATA[i],
					pendingDesign: true,
					disciplineIds: [discipline.id],
					disciplineRequirements: [],
					prerequisiteNodeIds: [],
					techniqueIds: [],
					position: { x: 0, y: 0 }
				});
			}
			pureIdsByDiscipline[discipline.id] = ids;
			continue;
		}

		const ids = specs.map((spec) => `${discipline.id}_${slugify(spec.name)}`);
		pureIdsByDiscipline[discipline.id] = ids;

		for (let i = 0; i < specs.length; i++) {
			const spec = specs[i];
			const prereqs: string[] = [];
			if (i === 1 || i === 2) prereqs.push(ids[0]);
			else if (i === 3) prereqs.push(ids[1], ids[2]);
			else if (i === 4) prereqs.push(ids[3]);
			else if (i === 5 || i === 6) prereqs.push(ids[4]);
			else if (i === 7) prereqs.push(ids[5], ids[6]);
			else if (i === 8) prereqs.push(ids[7]);

			const displayReq = formatProficiency(spec.req);
			nodes.push({
				id: ids[i],
				name: spec.name,
				shortSummary: `${discipline.name} discovery node (req. ${displayReq}).`,
				description: `${discipline.name} knowledge node requiring ${discipline.name} proficiency ${displayReq}${spec.isPassive ? '. Classified as a passive (P) node.' : '.'}`,
				stratum: PURE_STRATA[i],
				isPassive: Boolean(spec.isPassive),
				disciplineIds: [discipline.id],
				disciplineRequirements: [{ disciplineId: discipline.id, minProficiency: spec.req }],
				prerequisiteNodeIds: prereqs,
				techniqueIds: spec.techniqueIds ?? [],
				position: { x: 0, y: 0 }
			});
		}
	}

	for (const seam of CANONICAL_SEAMS) {
		const specs = SEAM_NODE_SPECS[seam.id];
		if (!specs) {
			for (let i = 0; i < 4; i++) {
				nodes.push({
					id: `seam_${seam.id}_pending_${i + 1}`,
					name: `${seam.archetypeName} ${i + 1} (Pending)`,
					shortSummary: 'Pending redesign — Defense replacement seam node awaits finalization.',
					description: `Structural ${seam.archetypeName} ${SEAM_STRATA[i]} slot preserved in the 117-node knowledge graph.`,
					stratum: SEAM_STRATA[i],
					pendingDesign: true,
					disciplineIds: [seam.leftDisciplineId, seam.rightDisciplineId],
					disciplineRequirements: [],
					prerequisiteNodeIds: [],
					techniqueIds: [],
					position: { x: 0, y: 0 }
				});
			}
			continue;
		}

		const leftDisc = CANONICAL_DISCIPLINES.find((d) => d.id === seam.leftDisciplineId)!;
		const rightDisc = CANONICAL_DISCIPLINES.find((d) => d.id === seam.rightDisciplineId)!;
		const leftIds = pureIdsByDiscipline[seam.leftDisciplineId] ?? [];
		const rightIds = pureIdsByDiscipline[seam.rightDisciplineId] ?? [];
		const seamIds = specs.map((spec) => `seam_${seam.id}_${slugify(spec.name)}`);

		for (let i = 0; i < specs.length; i++) {
			const spec = specs[i];
			const prereqs: string[] = [];
			if (i === 0) {
				if (leftIds[1]) prereqs.push(leftIds[1]);
				if (rightIds[1]) prereqs.push(rightIds[1]);
			} else if (i === 1) {
				prereqs.push(seamIds[0]);
			} else if (i === 2) {
				prereqs.push(seamIds[1]);
			} else if (i === 3) {
				prereqs.push(seamIds[2]);
				if (leftIds[7]) prereqs.push(leftIds[7]);
				if (rightIds[7]) prereqs.push(rightIds[7]);
			}

			const displayReq = formatProficiency(spec.req);
			nodes.push({
				id: seamIds[i],
				name: spec.name,
				shortSummary: `${seam.archetypeName} seam node (req. ${displayReq} in both).`,
				description: `Adjacent-seam node on ${leftDisc.name} — ${rightDisc.name} (${seam.archetypeName}: ${seam.theme}). Independently requires ${leftDisc.name} ${displayReq} and ${rightDisc.name} ${displayReq}.`,
				stratum: SEAM_STRATA[i],
				isPassive: Boolean(spec.isPassive),
				disciplineIds: [seam.leftDisciplineId, seam.rightDisciplineId],
				disciplineRequirements: [
					{ disciplineId: seam.leftDisciplineId, minProficiency: spec.req },
					{ disciplineId: seam.rightDisciplineId, minProficiency: spec.req }
				],
				prerequisiteNodeIds: prereqs,
				techniqueIds: spec.techniqueIds ?? [],
				position: { x: 0, y: 0 }
			});
		}
	}

	return nodes;
}

export const MOCK_NODES: KnowledgeNode[] = buildNodes();

export const MOCK_CONNECTIONS: KnowledgeConnection[] = MOCK_NODES.flatMap((node) =>
	node.prerequisiteNodeIds.map((fromNodeId) => ({
		id: `${fromNodeId}__${node.id}`,
		fromNodeId,
		toNodeId: node.id,
		isPrerequisite: true
	}))
);

export const MOCK_KNOWLEDGE_DATASET: KnowledgeGraphDataset = {
	isMockData: true,
	disciplines: CANONICAL_DISCIPLINES,
	triads: CANONICAL_TRIADS,
	seams: CANONICAL_SEAMS,
	nodes: MOCK_NODES,
	connections: MOCK_CONNECTIONS,
	techniques: MOCK_TECHNIQUES
};

export function createMockCharacterKnowledgeState(): CharacterKnowledgeState {
	return {
		isMockData: true,
		proficiencies: {
			heavy_arms: 0,
			blades: 0,
			stealth: 0,
			marksmanship: 0,
			wildcraft: 0,
			artifice: 0,
			arcana: 0,
			restoration: 0,
			unarmed: 0
		},
		discoveredNodeIds: [],
		discoveredTechniqueIds: []
	};
}
