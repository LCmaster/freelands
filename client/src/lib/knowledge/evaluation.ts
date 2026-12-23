import type {
	CharacterKnowledgeState,
	DisciplineRequirement,
	EvaluatedDisciplineRequirement,
	EvaluatedKnowledgeNode,
	EvaluatedNodePrerequisite,
	EvaluatedTechniquePreview,
	GraphBounds,
	KnowledgeGraphDataset,
	KnowledgeNode,
	NodeDiscoveryState,
	Stratum,
	TechniqueReference
} from './types';

export const MIN_PROFICIENCY = 0;
export const MAX_PROFICIENCY = 999;

const STRATUM_CAPACITY: Record<Stratum, number> = {
	novice: 30,
	apprentice: 55,
	adept: 75,
	veteran: 90,
	elite: 100
};

const STRATUM_ORDER: Record<Stratum, number> = {
	novice: 0,
	apprentice: 1,
	adept: 2,
	veteran: 3,
	elite: 4
};

const STRATUM_LABELS: Record<Stratum, string> = {
	novice: 'Novice',
	apprentice: 'Apprentice',
	adept: 'Adept',
	veteran: 'Veteran',
	elite: 'Elite'
};

/** Clamps a stored proficiency value to integer tenths within `[0, 999]`. */
export function clampProficiency(value: number): number {
	if (!Number.isFinite(value)) return MIN_PROFICIENCY;
	return Math.max(MIN_PROFICIENCY, Math.min(MAX_PROFICIENCY, Math.round(value)));
}

/** Formats stored integer tenths (`0..999`) for client display with one decimal place (`"0.0"`..`"99.9"`). */
export function formatProficiency(value: number): string {
	const clamped = clampProficiency(value);
	const whole = Math.floor(clamped / 10);
	const tenths = clamped % 10;
	return `${whole}.${tenths}`;
}

/** Returns a node's governing discovery requirement (max across its discipline requirements, or 0). */
export function getNodeRequiredProficiency(node: KnowledgeNode): number {
	if (node.disciplineRequirements.length === 0) return 0;
	let maxReq = 0;
	for (const req of node.disciplineRequirements) {
		const clamped = clampProficiency(req.minProficiency);
		if (clamped > maxReq) maxReq = clamped;
	}
	return maxReq;
}

/** Derives a discipline's Stratum from its stored integer-tenths proficiency. */
export function getStratumForProficiency(value: number): Stratum {
	const clamped = clampProficiency(value);
	if (clamped >= 800) return 'elite';
	if (clamped >= 600) return 'veteran';
	if (clamped >= 400) return 'adept';
	if (clamped >= 200) return 'apprentice';
	return 'novice';
}

export function formatStratumLabel(stratum: Stratum): string {
	return STRATUM_LABELS[stratum];
}

/** Returns global specialization capacity derived from the highest Stratum reached. */
export function getGlobalCapacityForStratum(stratum: Stratum): number {
	return STRATUM_CAPACITY[stratum];
}

/** Computes the highest Stratum reached across all discipline proficiencies. */
export function getHighestStratum(proficiencies: Record<string, number>): Stratum {
	let highest: Stratum = 'novice';
	for (const value of Object.values(proficiencies)) {
		const candidate = getStratumForProficiency(value);
		if (STRATUM_ORDER[candidate] > STRATUM_ORDER[highest]) {
			highest = candidate;
		}
	}
	return highest;
}

export function evaluateDisciplineRequirements(
	requirements: DisciplineRequirement[],
	proficiencies: Record<string, number>,
	disciplineNames: Record<string, string> = {}
): EvaluatedDisciplineRequirement[] {
	return requirements.map((req) => {
		const currentProficiency = clampProficiency(proficiencies[req.disciplineId] ?? 0);
		const requiredProficiency = clampProficiency(req.minProficiency);
		const missingTenths = Math.max(0, requiredProficiency - currentProficiency);
		return {
			disciplineId: req.disciplineId,
			disciplineName: disciplineNames[req.disciplineId] ?? req.disciplineId,
			currentProficiency,
			requiredProficiency,
			missingTenths,
			met: currentProficiency >= requiredProficiency
		};
	});
}

export function getTechniqueSourceNodeIds(
	techniqueId: string,
	dataset: KnowledgeGraphDataset
): string[] {
	return dataset.nodes
		.filter((node) => node.techniqueIds.includes(techniqueId))
		.map((node) => node.id);
}

/**
 * Evaluates a technique's discovery state and proficiency checks independently
 * from the knowledge node(s) that make it available.
 */
export function evaluateTechnique(
	technique: TechniqueReference,
	dataset: KnowledgeGraphDataset,
	state: CharacterKnowledgeState,
	disciplineNames?: Record<string, string>
): EvaluatedTechniquePreview {
	const nameMap = disciplineNames ?? buildDisciplineNameMap(dataset);
	const sourceNodeIds = getTechniqueSourceNodeIds(technique.id, dataset);
	const discoveredNodes = new Set(state.discoveredNodeIds);
	const disciplineRequirements = evaluateDisciplineRequirements(
		technique.proficiencyRequirements,
		state.proficiencies,
		nameMap
	);
	return {
		technique,
		sourceNodeIds,
		discovered: state.discoveredTechniqueIds.includes(technique.id),
		disciplineRequirements,
		allProficiencyRequirementsMet: disciplineRequirements.every((req) => req.met),
		unlockedByAnyDiscoveredNode: sourceNodeIds.some((id) => discoveredNodes.has(id))
	};
}

export function evaluateKnowledgeNode(
	node: KnowledgeNode,
	dataset: KnowledgeGraphDataset,
	state: CharacterKnowledgeState,
	disciplineNames?: Record<string, string>,
	nodeNames?: Record<string, string>
): EvaluatedKnowledgeNode {
	const dNames = disciplineNames ?? buildDisciplineNameMap(dataset);
	const nNames = nodeNames ?? buildNodeNameMap(dataset);
	const discoveredNodes = new Set(state.discoveredNodeIds);

	const disciplineRequirements = evaluateDisciplineRequirements(
		node.disciplineRequirements,
		state.proficiencies,
		dNames
	);
	const nodePrerequisites: EvaluatedNodePrerequisite[] = node.prerequisiteNodeIds.map(
		(prereqId) => ({
			nodeId: prereqId,
			nodeName: nNames[prereqId] ?? prereqId,
			discovered: discoveredNodes.has(prereqId)
		})
	);

	const missingDisciplineRequirements = disciplineRequirements.filter((req) => !req.met);
	const missingNodePrerequisites = nodePrerequisites.filter((prereq) => !prereq.discovered);

	let discoveryState: NodeDiscoveryState;
	if (discoveredNodes.has(node.id)) {
		discoveryState = 'discovered';
	} else if (node.pendingDesign) {
		discoveryState = 'pending';
	} else if (missingDisciplineRequirements.length === 0 && missingNodePrerequisites.length === 0) {
		discoveryState = 'available';
	} else {
		discoveryState = 'locked';
	}

	const incomingNodeIds = uniqueIds(
		dataset.connections.filter((c) => c.toNodeId === node.id).map((c) => c.fromNodeId)
	);
	const outgoingNodeIds = uniqueIds(
		dataset.connections.filter((c) => c.fromNodeId === node.id).map((c) => c.toNodeId)
	);

	const techniques: EvaluatedTechniquePreview[] = [];
	for (const techId of node.techniqueIds) {
		const tech = dataset.techniques[techId];
		if (!tech) continue;
		techniques.push(evaluateTechnique(tech, dataset, state, dNames));
	}

	const requiredProficiency = getNodeRequiredProficiency(node);
	const stratum = node.stratum ?? getStratumForProficiency(requiredProficiency);

	return {
		node,
		state: discoveryState,
		canDiscover: discoveryState === 'available',
		isHybrid: node.disciplineIds.length > 1,
		requiredProficiency,
		stratum,
		disciplineRequirements,
		nodePrerequisites,
		missingDisciplineRequirements,
		missingNodePrerequisites,
		techniques,
		incomingNodeIds,
		outgoingNodeIds
	};
}

export function evaluateKnowledgeGraph(
	dataset: KnowledgeGraphDataset,
	state: CharacterKnowledgeState
): Record<string, EvaluatedKnowledgeNode> {
	const dNames = buildDisciplineNameMap(dataset);
	const nNames = buildNodeNameMap(dataset);
	const evaluated: Record<string, EvaluatedKnowledgeNode> = {};
	for (const node of dataset.nodes) {
		evaluated[node.id] = evaluateKnowledgeNode(node, dataset, state, dNames, nNames);
	}
	return evaluated;
}

/** Returns the selected node plus its direct incoming and outgoing neighbors. */
export function getConnectedNodeIds(nodeId: string, dataset: KnowledgeGraphDataset): Set<string> {
	const connected = new Set<string>([nodeId]);
	for (const conn of dataset.connections) {
		if (conn.fromNodeId === nodeId) {
			connected.add(conn.toNodeId);
		}
		if (conn.toNodeId === nodeId) {
			connected.add(conn.fromNodeId);
		}
	}
	return connected;
}

export function computeGraphBounds(nodes: KnowledgeNode[], padding = 140): GraphBounds {
	if (nodes.length === 0) {
		return {
			minX: -padding,
			minY: -padding,
			maxX: padding,
			maxY: padding,
			width: padding * 2,
			height: padding * 2
		};
	}

	let minX = Infinity;
	let minY = Infinity;
	let maxX = -Infinity;
	let maxY = -Infinity;

	for (const node of nodes) {
		if (node.position.x < minX) minX = node.position.x;
		if (node.position.y < minY) minY = node.position.y;
		if (node.position.x > maxX) maxX = node.position.x;
		if (node.position.y > maxY) maxY = node.position.y;
	}

	minX -= padding;
	minY -= padding;
	maxX += padding;
	maxY += padding;

	return {
		minX,
		minY,
		maxX,
		maxY,
		width: maxX - minX,
		height: maxY - minY
	};
}

function buildDisciplineNameMap(dataset: KnowledgeGraphDataset): Record<string, string> {
	const map: Record<string, string> = {};
	for (const d of dataset.disciplines) {
		map[d.id] = d.name;
	}
	return map;
}

function buildNodeNameMap(dataset: KnowledgeGraphDataset): Record<string, string> {
	const map: Record<string, string> = {};
	for (const n of dataset.nodes) {
		map[n.id] = n.name;
	}
	return map;
}

function uniqueIds(ids: string[]): string[] {
	return Array.from(new Set(ids));
}
