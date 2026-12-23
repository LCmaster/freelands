import { formatProficiency } from './evaluation';
import type {
	CharacterKnowledgeState,
	DisciplinePresentation,
	DisciplineSeamPresentation,
	KnowledgeConnection,
	KnowledgeGraphDataset,
	KnowledgeNode,
	TechniqueReference,
	ThematicTriadPresentation
} from './types';

/**
 * CANONICAL 9-DISCIPLINE TOPOLOGY & 117-NODE PROFICIENCY REQUIREMENTS
 *
 * The nine disciplines, closed-ring adjacency (`leftId`/`rightId`), adjacent seams,
 * three thematic triads, and all 117 node discovery requirements (81 pure + 36 seam,
 * non-uniform 0–999 integers preserving progression order, strata, and identical
 * seam pairs) match Freelands' finalized design.
 * Local discovery state, technique previews, and character proficiencies remain
 * mock client-side data until server-side M4 endpoints exist.
 */
export const MOCK_DATA_BANNER =
	'Mock Knowledge State — Authoritative 117-Node Ring (Local Simulation Only)';

export const CANONICAL_DISCIPLINES: DisciplinePresentation[] = [
	{
		id: 'heavy_arms',
		name: 'Heavy Arms',
		description: 'Heavy weapons, sweeping force, stagger, and frontline impact.',
		leftId: 'restoration',
		rightId: 'defense',
		triadId: 'frontline',
		accentColor: '#b56045',
		sigil: 'axe'
	},
	{
		id: 'defense',
		name: 'Defense',
		description: 'Shield discipline, guard posture, bracing, and frontline anchoring.',
		leftId: 'heavy_arms',
		rightId: 'blades',
		triadId: 'frontline',
		accentColor: '#6c8c9e',
		sigil: 'shield'
	},
	{
		id: 'blades',
		name: 'Blades',
		description: 'Light and balanced bladed weaponry, precision cuts, and counter-play.',
		leftId: 'defense',
		rightId: 'stealth',
		triadId: 'frontline',
		accentColor: '#c48a47',
		sigil: 'blade'
	},
	{
		id: 'stealth',
		name: 'Stealth',
		description: 'Evasion, shadow movement, positioning, and opportunistic ambushes.',
		leftId: 'blades',
		rightId: 'marksmanship',
		triadId: 'skirmish_and_field',
		accentColor: '#78718a',
		sigil: 'stealth'
	},
	{
		id: 'marksmanship',
		name: 'Marksmanship',
		description: 'Ranged precision, bowcraft, sightlines, and controlled distance.',
		leftId: 'stealth',
		rightId: 'wildcraft',
		triadId: 'skirmish_and_field',
		accentColor: '#7b9a62',
		sigil: 'bow'
	},
	{
		id: 'wildcraft',
		name: 'Wildcraft',
		description: 'Tracking, terrain mastery, survival instinct, and field foraging.',
		leftId: 'marksmanship',
		rightId: 'artifice',
		triadId: 'skirmish_and_field',
		accentColor: '#5d8d6e',
		sigil: 'leaf'
	},
	{
		id: 'artifice',
		name: 'Artifice',
		description: 'Crafted tools, concoctions, traps, runes, and prepared devices.',
		leftId: 'wildcraft',
		rightId: 'arcana',
		triadId: 'craft_and_mystic',
		accentColor: '#b58c56',
		sigil: 'anvil'
	},
	{
		id: 'arcana',
		name: 'Arcana',
		description: 'Focused spellcasting, arcane theory, wards, and mystical manipulation.',
		leftId: 'artifice',
		rightId: 'restoration',
		triadId: 'craft_and_mystic',
		accentColor: '#8d74a8',
		sigil: 'rune'
	},
	{
		id: 'restoration',
		name: 'Restoration',
		description: 'Sustain, wards, resilience, and recovery-focused mystical arts.',
		leftId: 'arcana',
		rightId: 'heavy_arms',
		triadId: 'craft_and_mystic',
		accentColor: '#c9a659',
		sigil: 'restoration'
	}
];

export const CANONICAL_TRIADS: ThematicTriadPresentation[] = [
	{
		id: 'frontline',
		name: 'Frontline',
		description: 'Direct melee engagement, mitigation, and weapon mastery.',
		disciplineIds: ['heavy_arms', 'defense', 'blades'],
		accentColor: '#b97b4c'
	},
	{
		id: 'skirmish_and_field',
		name: 'Skirmish & Field',
		description: 'Evasion, range, and environmental control.',
		disciplineIds: ['stealth', 'marksmanship', 'wildcraft'],
		accentColor: '#6f9271'
	},
	{
		id: 'craft_and_mystic',
		name: 'Craft & Mystic',
		description: 'Preparation, magic, and sustain.',
		disciplineIds: ['artifice', 'arcana', 'restoration'],
		accentColor: '#9b83a8'
	}
];

export const CANONICAL_SEAMS: DisciplineSeamPresentation[] = [
	{
		id: 'heavy_arms__defense',
		leftDisciplineId: 'heavy_arms',
		rightDisciplineId: 'defense',
		archetypeName: 'Juggernaut / Guardian',
		theme: 'Heavy armor, stagger, frontline anchoring'
	},
	{
		id: 'defense__blades',
		leftDisciplineId: 'defense',
		rightDisciplineId: 'blades',
		archetypeName: 'Knight / Duelist',
		theme: 'Sword-and-board, parries, Counterflow'
	},
	{
		id: 'blades__stealth',
		leftDisciplineId: 'blades',
		rightDisciplineId: 'stealth',
		archetypeName: 'Assassin / Rogue',
		theme: 'Precision strikes, ambushes, mobility'
	},
	{
		id: 'stealth__marksmanship',
		leftDisciplineId: 'stealth',
		rightDisciplineId: 'marksmanship',
		archetypeName: 'Sniper / Stalker',
		theme: 'Positioning, unseen ranged takedowns'
	},
	{
		id: 'marksmanship__wildcraft',
		leftDisciplineId: 'marksmanship',
		rightDisciplineId: 'wildcraft',
		archetypeName: 'Ranger / Hunter',
		theme: 'Tracking, terrain mastery, bowcraft'
	},
	{
		id: 'wildcraft__artifice',
		leftDisciplineId: 'wildcraft',
		rightDisciplineId: 'artifice',
		archetypeName: 'Trapper / Alchemist',
		theme: 'Poisons, snares, field concoctions'
	},
	{
		id: 'artifice__arcana',
		leftDisciplineId: 'artifice',
		rightDisciplineId: 'arcana',
		archetypeName: 'Spellwright / Enchanter',
		theme: 'Runes, arcane devices, infused gear'
	},
	{
		id: 'arcana__restoration',
		leftDisciplineId: 'arcana',
		rightDisciplineId: 'restoration',
		archetypeName: 'Sage / Mystic',
		theme: 'Pure spellcasting, wards, mana-driven recovery'
	},
	{
		id: 'restoration__heavy_arms',
		leftDisciplineId: 'restoration',
		rightDisciplineId: 'heavy_arms',
		archetypeName: 'Templar / Cleric',
		theme: 'Blunt weapons, resilience, battle-healing'
	}
];

interface PureNodeSpec {
	name: string;
	req: number;
	isPassive?: boolean;
	techniqueIds?: string[];
}

interface SeamNodeSpec {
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

const PURE_NODE_SPECS: Record<string, PureNodeSpec[]> = {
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
	defense: [
		{ name: 'Brace', req: 0 },
		{ name: 'Shield Bash', req: 58 },
		{ name: 'Steady Footing', req: 143, isPassive: true },
		{ name: 'Deflection', req: 219 },
		{ name: 'Guard Stance', req: 342 },
		{ name: 'Bulwark', req: 447 },
		{ name: 'Absorption', req: 541, isPassive: true },
		{ name: 'Unyielding Wall', req: 712 },
		{ name: 'Aegis of Stone', req: 908 }
	],
	blades: [
		{ name: 'Quick Slash', req: 0 },
		{ name: 'Feint', req: 92 },
		{ name: 'Edge Alignment', req: 154, isPassive: true },
		{ name: 'Riposte', req: 263, techniqueIds: ['tech_riposte'] },
		{ name: 'Lunge', req: 348 },
		{ name: 'Flowing Cut', req: 456 },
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

const SEAM_NODE_SPECS: Record<string, SeamNodeSpec[]> = {
	heavy_arms__defense: [
		{ name: 'Shield Charge', req: 243, techniqueIds: ['tech_shield_charge'] },
		{ name: 'Staggering Wall', req: 358 },
		{ name: 'Ironclad Counter', req: 461 },
		{ name: 'Unstoppable Fortress', req: 862 }
	],
	defense__blades: [
		{ name: 'Parrying Stance', req: 212, techniqueIds: ['tech_riposte'] },
		{ name: 'Pommel Check', req: 304 },
		{ name: 'Counterflow', req: 413, techniqueIds: ['tech_counterflow'] },
		{ name: 'Sovereign Duelist', req: 816 }
	],
	blades__stealth: [
		{ name: 'Hamstring', req: 256 },
		{ name: 'Throat Cut', req: 349 },
		{ name: 'Vital Strike', req: 458 },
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
	],
	restoration__heavy_arms: [
		{ name: 'Consecrated Strike', req: 249 },
		{ name: 'Vow of Endurance', req: 353, isPassive: true },
		{ name: 'Judgment Hammer', req: 463 },
		{ name: 'Avatar of Resolve', req: 868 }
	]
};

/** Illustrative technique previews (distinct from knowledge node discovery requirements). */
export const MOCK_TECHNIQUES: Record<string, TechniqueReference> = {
	tech_riposte: {
		id: 'tech_riposte',
		name: 'Riposte',
		description:
			'Counter-thrust after turning a blow. Illustrates a technique accessible through more than one knowledge node (Blades or Defense — Blades seam).',
		disciplineIds: ['blades'],
		proficiencyRequirements: [{ disciplineId: 'blades', minProficiency: 263 }],
		slotKind: 'reactive',
		globalCost: 30,
		disciplineAllocations: [{ disciplineId: 'blades', amount: 20 }]
	},
	tech_light_orb: {
		id: 'tech_light_orb',
		name: 'Light Orb',
		description:
			'Sustained illumination wisp that remains active until manually dismissed to manage cooldown timing.',
		disciplineIds: ['arcana'],
		proficiencyRequirements: [{ disciplineId: 'arcana', minProficiency: 57 }],
		slotKind: 'sustained',
		globalCost: 20,
		disciplineAllocations: [{ disciplineId: 'arcana', amount: 15 }]
	},
	tech_shadow_step: {
		id: 'tech_shadow_step',
		name: 'Shadow Step',
		description:
			'Reactive passive-slot example that triggers automatically when its condition occurs.',
		disciplineIds: ['stealth'],
		proficiencyRequirements: [{ disciplineId: 'stealth', minProficiency: 414 }],
		slotKind: 'reactive',
		globalCost: 35,
		disciplineAllocations: [{ disciplineId: 'stealth', amount: 25 }]
	},
	tech_shield_charge: {
		id: 'tech_shield_charge',
		name: 'Shield Charge',
		description:
			'Convergent Heavy Arms — Defense technique. Charged once against global capacity while checking both discipline allocations.',
		disciplineIds: ['heavy_arms', 'defense'],
		proficiencyRequirements: [
			{ disciplineId: 'heavy_arms', minProficiency: 243 },
			{ disciplineId: 'defense', minProficiency: 243 }
		],
		slotKind: 'active',
		globalCost: 50,
		disciplineAllocations: [
			{ disciplineId: 'heavy_arms', amount: 25 },
			{ disciplineId: 'defense', amount: 25 }
		]
	},
	tech_counterflow: {
		id: 'tech_counterflow',
		name: 'Counterflow',
		description:
			'Convergent Defense — Blades stance linking guarded deflection with fluid blade retaliation.',
		disciplineIds: ['defense', 'blades'],
		proficiencyRequirements: [
			{ disciplineId: 'defense', minProficiency: 413 },
			{ disciplineId: 'blades', minProficiency: 413 }
		],
		slotKind: 'active',
		globalCost: 45,
		disciplineAllocations: [
			{ disciplineId: 'defense', amount: 20 },
			{ disciplineId: 'blades', amount: 25 }
		]
	},
	tech_miracle_of_breath: {
		id: 'tech_miracle_of_breath',
		name: 'Miracle of Breath',
		description:
			'Illustrative elite Restoration technique preview; temporary effects persist independently of loadout changes.',
		disciplineIds: ['restoration'],
		proficiencyRequirements: [{ disciplineId: 'restoration', minProficiency: 911 }],
		slotKind: 'passive',
		globalCost: 50,
		disciplineAllocations: [{ disciplineId: 'restoration', amount: 35 }]
	}
};

function buildNodes(): KnowledgeNode[] {
	const pureIdsByDiscipline: Record<string, string[]> = {};
	const nodes: KnowledgeNode[] = [];

	// 81 Pure Discipline Nodes (9 per discipline)
	for (const discipline of CANONICAL_DISCIPLINES) {
		const specs = PURE_NODE_SPECS[discipline.id] ?? [];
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
				shortSummary: `${discipline.name} discovery node (${spec.isPassive ? 'Passive · ' : ''}req. ${displayReq}).`,
				description: `Authoritative ${discipline.name} knowledge node requiring ${discipline.name} proficiency ${displayReq}${spec.isPassive ? '. Classified as a passive (P) node.' : '.'}`,
				isPassive: Boolean(spec.isPassive),
				disciplineIds: [discipline.id],
				disciplineRequirements: [{ disciplineId: discipline.id, minProficiency: spec.req }],
				prerequisiteNodeIds: prereqs,
				techniqueIds: spec.techniqueIds ?? [],
				position: { x: 0, y: 0 }
			});
		}
	}

	// 36 Adjacent Seam Nodes (4 per seam)
	for (const seam of CANONICAL_SEAMS) {
		const specs = SEAM_NODE_SPECS[seam.id] ?? [];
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
				description: `Adjacent-seam knowledge node on ${leftDisc.name} — ${rightDisc.name} (${seam.archetypeName}: ${seam.theme}). Independently requires ${leftDisc.name} ${displayReq} and ${rightDisc.name} ${displayReq}${spec.isPassive ? '. Classified as a passive (P) node.' : '.'}`,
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

/**
 * Creates a fresh local mock character knowledge state for prototyping.
 * Highest discipline proficiency is Arcana `450` (Adept -> 75 global capacity).
 */
export function createMockCharacterKnowledgeState(): CharacterKnowledgeState {
	return {
		isMockData: true,
		proficiencies: {
			heavy_arms: 250, // Apprentice
			defense: 300, // Apprentice
			blades: 350, // Apprentice
			stealth: 150, // Novice
			marksmanship: 100, // Novice
			wildcraft: 50, // Novice
			artifice: 150, // Novice
			arcana: 450, // Adept (highest -> 75 global capacity)
			restoration: 200 // Apprentice
		},
		discoveredNodeIds: [
			'heavy_arms_cleave',
			'heavy_arms_overhead_smash',
			'defense_brace',
			'defense_shield_bash',
			'blades_quick_slash',
			'blades_feint',
			'blades_edge_alignment',
			'arcana_spark',
			'arcana_light_orb',
			'restoration_mend'
		],
		discoveredTechniqueIds: ['tech_light_orb']
	};
}
