import {
	evaluateKnowledgeGraph,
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
	dataset = $state<KnowledgeGraphDataset>(MOCK_KNOWLEDGE_DATASET);
	characterState = $state<CharacterKnowledgeState>(createMockCharacterKnowledgeState());
	selectedNodeId = $state<string>('');
	hoveredNodeId = $state<string | null>(null);
	disciplineFilterId = $state<string | null>(null);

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

	syncDataset(nextDataset: KnowledgeGraphDataset): void {
		this.dataset = nextDataset;
		if (!nextDataset.nodes.some((n) => n.id === this.selectedNodeId)) {
			this.selectedNodeId = nextDataset.nodes[0]?.id ?? '';
		}
	}

	syncCharacterState(nextState: CharacterKnowledgeState): void {
		this.characterState = nextState;
	}

	selectNode = (nodeId: string): void => {
		if (!this.evaluatedNodes[nodeId]) return;
		this.selectedNodeId = nodeId;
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

	initViewport = (viewportWidth: number, viewportHeight: number): void => {
		if (viewportWidth <= 0 || viewportHeight <= 0) return;
		if (this.layout.nodes.length === 0) {
			this.fitToViewport(viewportWidth, viewportHeight);
			return;
		}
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
}

function clampZoom(value: number): number {
	return Math.max(MIN_ZOOM, Math.min(MAX_ZOOM, value));
}
