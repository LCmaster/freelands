import type {
	CharacterKnowledgeState,
	DisciplinePresentation,
	DisciplineSeamPresentation,
	KnowledgeConnection,
	KnowledgeGraphDataset,
	KnowledgeNode,
	ThematicTriadPresentation
} from './types';

/**
 * CANONICAL 9-DISCIPLINE TOPOLOGY (UNARMED REPLACING DEFENSE)
 *
 * Mirrors `server/internal/progression/catalog.go` for unit tests and initial empty-state
 * rendering before `GET /api/progression/catalog` resolves.
 * Live gameplay consumes authoritative disciplines and character state from the server.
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

export const MOCK_NODES: KnowledgeNode[] = [];

export const MOCK_CONNECTIONS: KnowledgeConnection[] = [];

export const MOCK_KNOWLEDGE_DATASET: KnowledgeGraphDataset = {
	isMockData: true,
	disciplines: CANONICAL_DISCIPLINES,
	triads: CANONICAL_TRIADS,
	seams: CANONICAL_SEAMS,
	nodes: MOCK_NODES,
	connections: MOCK_CONNECTIONS,
	techniques: {}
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
