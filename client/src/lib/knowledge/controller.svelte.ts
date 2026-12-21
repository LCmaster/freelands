import {
	evaluateKnowledgeGraph,
	evaluateTechnique,
	getConnectedNodeIds,
	getGlobalCapacityForStratum,
	getHighestStratum
} from './evaluation';
import { createMockCharacterKnowledgeState, MOCK_KNOWLEDGE_DATASET } from './mock-data';
import {
	computeRadialLayout,
	computeSectorFocusBounds,
	type RadialGraphLayout
} from './radial-layout';
import type {
	CharacterKnowledgeState,
	EvaluatedKnowledgeNode,
	GraphBounds,
	KnowledgeGraphDataset
} from './types';

export const MIN_ZOOM = 0.07;
export const MAX_ZOOM = 1.85;
const ZOOM_STEP = 1.18;
const EMPTY_NODE_IDS: Set<string> = new Set();

export class KnowledgeGraphController {
	readonly dataset: KnowledgeGraphDataset = MOCK_KNOWLEDGE_DATASET;

	characterState = $state<CharacterKnowledgeState>(createMockCharacterKnowledgeState());
	selectedNodeId = $state<string>('seam_defense__blades_parrying_stance');
	hoveredNodeId = $state<string | null>(null);
	disciplineFilterId = $state<string | null>(null);
	simulationNotice = $state<string>('');

	panX = $state(0);
	panY = $state(0);
	zoom = $state(0.62);

	layout = $derived<RadialGraphLayout>(computeRadialLayout(this.dataset));
	evaluatedNodes = $derived<Record<string, EvaluatedKnowledgeNode>>(
		evaluateKnowledgeGraph(this.dataset, this.characterState)
	);
	selectedNode = $derived<EvaluatedKnowledgeNode | null>(
		this.evaluatedNodes[this.selectedNodeId] ?? null
	);
	activeFocusNodeId = $derived<string | null>(this.hoveredNodeId ?? this.selectedNodeId);
	connectedNodeIds = $derived<Set<string>>(
		this.activeFocusNodeId
			? getConnectedNodeIds(this.activeFocusNodeId, this.dataset)
			: EMPTY_NODE_IDS
	);
	highestStratum = $derived(getHighestStratum(this.characterState.proficiencies));
	globalCapacity = $derived(getGlobalCapacityForStratum(this.highestStratum));
	discoveredNodeCount = $derived(this.characterState.discoveredNodeIds.length);
	availableNodeCount = $derived(
		Object.values(this.evaluatedNodes).filter((entry) => entry.state === 'available').length
	);

	constructor(dataset: KnowledgeGraphDataset = MOCK_KNOWLEDGE_DATASET) {
		this.dataset = dataset;
		if (!this.dataset.nodes.some((n) => n.id === this.selectedNodeId)) {
			this.selectedNodeId = this.dataset.nodes[0]?.id ?? '';
		}
	}

	selectNode = (nodeId: string): void => {
		if (!this.evaluatedNodes[nodeId]) return;
		this.selectedNodeId = nodeId;
		this.simulationNotice = '';
	};

	setHoveredNode = (nodeId: string | null): void => {
		this.hoveredNodeId = nodeId;
	};

	toggleDisciplineFilter = (disciplineId: string): void => {
		this.disciplineFilterId = this.disciplineFilterId === disciplineId ? null : disciplineId;
	};

	clearDisciplineFilter = (): void => {
		this.disciplineFilterId = null;
	};

	setPan = (x: number, y: number): void => {
		this.panX = x;
		this.panY = y;
	};

	panBy = (dx: number, dy: number): void => {
		this.panX += dx;
		this.panY += dy;
	};

	zoomAtPoint = (factor: number, pointerX: number, pointerY: number): void => {
		const nextZoom = clampZoom(this.zoom * factor);
		if (nextZoom === this.zoom) return;
		const worldX = (pointerX - this.panX) / this.zoom;
		const worldY = (pointerY - this.panY) / this.zoom;
		this.zoom = nextZoom;
		this.panX = pointerX - worldX * nextZoom;
		this.panY = pointerY - worldY * nextZoom;
	};

	zoomIn = (viewportWidth: number, viewportHeight: number): void => {
		this.zoomAtPoint(ZOOM_STEP, viewportWidth / 2, viewportHeight / 2);
	};

	zoomOut = (viewportWidth: number, viewportHeight: number): void => {
		this.zoomAtPoint(1 / ZOOM_STEP, viewportWidth / 2, viewportHeight / 2);
	};

	fitBounds = (
		bounds: GraphBounds,
		viewportWidth: number,
		viewportHeight: number,
		minZoom = MIN_ZOOM,
		maxZoom = MAX_ZOOM
	): void => {
		if (viewportWidth <= 0 || viewportHeight <= 0) return;
		const scaleX = viewportWidth / bounds.width;
		const scaleY = viewportHeight / bounds.height;
		const nextZoom = Math.max(minZoom, Math.min(maxZoom, Math.min(scaleX, scaleY)));
		const centerX = bounds.minX + bounds.width / 2;
		const centerY = bounds.minY + bounds.height / 2;
		this.zoom = nextZoom;
		this.panX = viewportWidth / 2 - centerX * nextZoom;
		this.panY = viewportHeight / 2 - centerY * nextZoom;
	};

	fitToViewport = (viewportWidth: number, viewportHeight: number): void => {
		this.fitBounds(this.layout.bounds, viewportWidth, viewportHeight);
	};

	/**
	 * Opens the radial wheel at a readable zoom: fits the full wheel when the viewport
	 * is large enough; otherwise frames the central hub and the active selected sector.
	 */
	initViewport = (viewportWidth: number, viewportHeight: number): void => {
		if (viewportWidth <= 0 || viewportHeight <= 0) return;
		const fitZoom = Math.min(
			viewportWidth / this.layout.bounds.width,
			viewportHeight / this.layout.bounds.height
		);
		if (fitZoom >= 0.48) {
			this.fitToViewport(viewportWidth, viewportHeight);
			return;
		}
		const target = this.layout.nodesById[this.selectedNodeId];
		const focusX = target ? target.x * 0.48 : 0;
		const focusY = target ? target.y * 0.48 : 0;
		const nextZoom = 0.56;
		this.zoom = nextZoom;
		this.panX = viewportWidth / 2 - focusX * nextZoom;
		this.panY = viewportHeight / 2 - focusY * nextZoom;
	};

	focusNode = (nodeId: string, viewportWidth: number, viewportHeight: number): void => {
		const layoutNode = this.layout.nodesById[nodeId];
		if (!layoutNode || !this.evaluatedNodes[nodeId]) return;
		this.selectedNodeId = nodeId;
		this.simulationNotice = '';
		if (viewportWidth <= 0 || viewportHeight <= 0) return;
		if (this.zoom < 0.62) {
			this.zoom = 0.72;
		}
		this.panX = viewportWidth / 2 - layoutNode.x * this.zoom;
		this.panY = viewportHeight / 2 - layoutNode.y * this.zoom;
	};

	focusSector = (disciplineId: string, viewportWidth: number, viewportHeight: number): void => {
		const bounds = computeSectorFocusBounds(disciplineId, this.layout, 145);
		this.fitBounds(bounds, viewportWidth, viewportHeight, 0.55, 0.95);
	};

	/** Local mock-only discovery simulation. Does not contact any server or auto-discover techniques. */
	simulateDiscoverNode = (nodeId: string): void => {
		const entry = this.evaluatedNodes[nodeId];
		if (!entry || !entry.canDiscover) return;
		this.characterState = {
			...this.characterState,
			discoveredNodeIds: [...this.characterState.discoveredNodeIds, nodeId]
		};
		this.simulationNotice = `Simulated discovery of "${entry.node.name}" locally (not persisted to server).`;
	};

	/** Local mock-only technique discovery simulation. Discovery never auto-equips a technique. */
	simulateDiscoverTechnique = (techniqueId: string): void => {
		const technique = this.dataset.techniques[techniqueId];
		if (!technique) return;
		const preview = evaluateTechnique(technique, this.dataset, this.characterState);
		if (
			preview.discovered ||
			!preview.unlockedByAnyDiscoveredNode ||
			!preview.allProficiencyRequirementsMet
		) {
			return;
		}
		this.characterState = {
			...this.characterState,
			discoveredTechniqueIds: [...this.characterState.discoveredTechniqueIds, techniqueId]
		};
		this.simulationNotice = `Simulated discovery of technique "${technique.name}" locally. Discovery does not equip it.`;
	};

	resetSimulation = (): void => {
		this.characterState = createMockCharacterKnowledgeState();
		this.disciplineFilterId = null;
		this.simulationNotice = 'Local mock simulation reset to initial state.';
	};
}

function clampZoom(value: number): number {
	return Math.max(MIN_ZOOM, Math.min(MAX_ZOOM, value));
}
