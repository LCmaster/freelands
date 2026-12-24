export type Stratum = 'novice' | 'apprentice' | 'adept' | 'veteran' | 'elite';

export type NodeDiscoveryState = 'locked' | 'available' | 'discovered' | 'pending';

export type ThematicTriadId = 'frontline' | 'skirmish_and_field' | 'craft_and_mystic';

export type DisciplineSigil =
	'axe' | 'blade' | 'stealth' | 'bow' | 'leaf' | 'anvil' | 'rune' | 'restoration' | 'unarmed';

export type TechniqueSlotKind = 'one_time' | 'active' | 'passive' | 'sustained' | 'reactive';

/** Presentation metadata and closed-ring adjacency for a canonical discipline. */
export interface DisciplinePresentation {
	id: string;
	name: string;
	description: string;
	leftId: string;
	rightId: string;
	triadId?: ThematicTriadId;
	accentColor: string;
	sigil: DisciplineSigil;
}

/** Optional broad thematic grouping of disciplines on the closed ring. */
export interface ThematicTriadPresentation {
	id: ThematicTriadId;
	name: string;
	description: string;
	disciplineIds: string[];
	accentColor: string;
}

/** Descriptive hybrid theme associated with the border between two adjacent disciplines. */
export interface DisciplineSeamPresentation {
	id: string;
	leftDisciplineId: string;
	rightDisciplineId: string;
	archetypeName: string;
	theme: string;
}

/** Stored integer tenths requirement (`0..999`, displayed as `0.0..99.9`). */
export interface DisciplineRequirement {
	disciplineId: string;
	minProficiency: number;
}

export interface TechniqueDisciplineAllocation {
	disciplineId: string;
	amount: number;
}

/** Directed connection between two knowledge nodes in the atlas graph. */
export interface KnowledgeConnection {
	id: string;
	fromNodeId: string;
	toNodeId: string;
	isPrerequisite: boolean;
}

/** Authoritative technique definition linked to one or more knowledge nodes. */
export interface TechniqueReference {
	id: string;
	name: string;
	description: string;
	disciplineIds: string[];
	proficiencyRequirements: DisciplineRequirement[];
	slotKind: TechniqueSlotKind;
	resource?: string;
	resourceCost?: number;
	cooldownMs?: number;
	globalCost: number;
	disciplineAllocations: TechniqueDisciplineAllocation[];
	requiredWeaponDisciplines?: string[];
	effectKind?: string;
	effectSummary?: string;
	effectDefined?: boolean;
}

/** A knowledge node in the graph. Distinct from the techniques it makes available. */
export interface KnowledgeNode {
	id: string;
	name: string;
	shortSummary: string;
	description: string;
	stratum?: Stratum;
	isPassive?: boolean;
	pendingDesign?: boolean;
	disciplineIds: string[];
	disciplineRequirements: DisciplineRequirement[];
	prerequisiteNodeIds: string[];
	relatedNodeIds?: string[];
	techniqueIds: string[];
	position: {
		x: number;
		y: number;
	};
}

/** Character progression snapshot consumed by the client-side evaluator. */
export interface CharacterKnowledgeState {
	isMockData: boolean;
	/** Stored integer tenths (`0..999`) keyed by discipline ID. */
	proficiencies: Record<string, number>;
	discoveredTechniqueIds: string[];
}

/** Complete client-side dataset for rendering the Knowledge Atlas. */
export interface KnowledgeGraphDataset {
	isMockData: boolean;
	disciplines: DisciplinePresentation[];
	triads: ThematicTriadPresentation[];
	seams: DisciplineSeamPresentation[];
	nodes: KnowledgeNode[];
	connections: KnowledgeConnection[];
	techniques: Record<string, TechniqueReference>;
}

export interface EvaluatedDisciplineRequirement {
	disciplineId: string;
	disciplineName: string;
	currentProficiency: number;
	requiredProficiency: number;
	missingTenths: number;
	met: boolean;
}

export interface EvaluatedNodePrerequisite {
	nodeId: string;
	nodeName: string;
	discovered: boolean;
}

export interface EvaluatedTechniquePreview {
	technique: TechniqueReference;
	sourceNodeIds: string[];
	discovered: boolean;
	disciplineRequirements: EvaluatedDisciplineRequirement[];
	allProficiencyRequirementsMet: boolean;
	unlockedByAnyDiscoveredNode: boolean;
}

export interface EvaluatedKnowledgeNode {
	node: KnowledgeNode;
	state: NodeDiscoveryState;
	canDiscover: boolean;
	isHybrid: boolean;
	requiredProficiency: number;
	stratum: Stratum;
	disciplineRequirements: EvaluatedDisciplineRequirement[];
	nodePrerequisites: EvaluatedNodePrerequisite[];
	missingDisciplineRequirements: EvaluatedDisciplineRequirement[];
	missingNodePrerequisites: EvaluatedNodePrerequisite[];
	techniques: EvaluatedTechniquePreview[];
	incomingNodeIds: string[];
	outgoingNodeIds: string[];
}

export interface GraphBounds {
	minX: number;
	minY: number;
	maxX: number;
	maxY: number;
	width: number;
	height: number;
}
