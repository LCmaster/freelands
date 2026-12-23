<script lang="ts">
	import DisciplineLedgerBar from './DisciplineLedgerBar.svelte';
	import KnowledgeGraphCanvas from './KnowledgeGraphCanvas.svelte';
	import NodeInspectPanel from './NodeInspectPanel.svelte';
	import SpecializationLoadoutPanel from './SpecializationLoadoutPanel.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import PlaqueHeader from '#lib/components/ui/PlaqueHeader.svelte';
	import { catalogSnapshotToDataset } from '#lib/knowledge/catalog-adapter.ts';
	import { KnowledgeGraphController } from '#lib/knowledge/controller.svelte.ts';
	import { findAdjacentSeam } from '#lib/knowledge/radial-layout.ts';
	import type { DisciplinePresentation } from '#lib/knowledge/types.ts';
	import type {
		PlayerProgressionPayload,
		ProgressionCatalogSnapshot
	} from '#lib/protocol/index.ts';

	interface Props {
		open: boolean;
		progression: PlayerProgressionPayload | null;
		catalog: ProgressionCatalogSnapshot | null;
		feedback: string;
		feedbackKind: 'info' | 'error';
		onDiscoverNode: (nodeId: string) => void;
		onDiscoverTechnique: (techniqueId: string) => void;
		onUpdateLoadout: (techniqueIds: string[]) => void;
		onToggleTechnique: (techniqueId: string, active: boolean) => void;
		onClose: () => void;
	}

	let {
		open,
		progression,
		catalog,
		feedback,
		feedbackKind,
		onDiscoverNode,
		onDiscoverTechnique,
		onUpdateLoadout,
		onToggleTechnique,
		onClose
	}: Props = $props();

	const controller = new KnowledgeGraphController();

	let activeTab = $state<'graph' | 'loadout'>('graph');
	let canvasWidth = $state(0);
	let canvasHeight = $state(0);

	$effect(() => {
		if (catalog) {
			controller.syncDataset(catalogSnapshotToDataset(catalog));
		}
	});

	$effect(() => {
		if (progression) {
			controller.syncCharacterState({
				isMockData: false,
				proficiencies: progression.proficiencies,
				discoveredNodeIds: progression.discovered_nodes,
				discoveredTechniqueIds: progression.discovered_techniques
			});
		}
	});

	let disciplinesById = $derived.by(() => {
		const map: Record<string, DisciplinePresentation> = {};
		for (const discipline of controller.dataset.disciplines) {
			map[discipline.id] = discipline;
		}
		return map;
	});

	let nodeNamesById = $derived.by(() => {
		const map: Record<string, string> = {};
		for (const node of controller.dataset.nodes) {
			map[node.id] = node.name;
		}
		return map;
	});

	let selectedSeam = $derived(
		controller.selectedNode
			? findAdjacentSeam(controller.selectedNode.node.disciplineIds, controller.dataset)
			: null
	);

	let equippedLoadout = $derived(progression?.loadout ?? []);
	let globalUsed = $derived.by(() => {
		let sum = 0;
		for (const id of equippedLoadout) {
			sum += controller.dataset.techniques[id]?.globalCost ?? 0;
		}
		return sum;
	});

	function handleSelectAndFocus(nodeId: string) {
		controller.focusNode(nodeId, canvasWidth, canvasHeight);
	}

	function handleSelectSector(disciplineId: string) {
		const willActivate = controller.disciplineFilterId !== disciplineId;
		controller.toggleDisciplineFilter(disciplineId);
		if (willActivate && activeTab === 'graph') {
			controller.focusSector(disciplineId, canvasWidth, canvasHeight);
		}
	}

	function handleResetHub(width: number, height: number) {
		controller.clearDisciplineFilter();
		controller.fitToViewport(width, height);
	}
</script>

{#if open}
	<div
		role="dialog"
		aria-modal="true"
		aria-label="Knowledge Atlas"
		tabindex="-1"
		onwheel={(e) => e.stopPropagation()}
		onpointerdown={(e) => e.stopPropagation()}
		class="fixed inset-0 z-40 flex items-center justify-center bg-[#070605]/80 p-2 sm:p-4"
	>
		<div
			class="fl-frame-iron-brass fl-wood flex h-[calc(100vh-1.5rem)] max-h-[920px] w-full max-w-[1440px] flex-col overflow-hidden sm:h-[calc(100vh-2.5rem)]"
		>
			<!-- Atlas Top Beam -->
			<header
				class="fl-rivet-rail flex flex-wrap items-center justify-between gap-2 px-3 py-2 sm:px-4"
			>
				<div class="flex flex-wrap items-center gap-3">
					<PlaqueHeader title="KNOWLEDGE ATLAS" as="h2" size="sm" />
					<div class="flex items-center gap-1">
						<MetalButton
							variant={activeTab === 'graph' ? 'brass' : 'iron'}
							size="sm"
							onclick={() => (activeTab = 'graph')}
						>
							Knowledge Graph
						</MetalButton>
						<MetalButton
							variant={activeTab === 'loadout' ? 'brass' : 'iron'}
							size="sm"
							onclick={() => (activeTab = 'loadout')}
						>
							Loadout ({equippedLoadout.length}/5)
						</MetalButton>
					</div>
				</div>

				<div class="flex items-center gap-2">
					<MetalButton variant="crimson" size="sm" onclick={onClose}>Close</MetalButton>
				</div>
			</header>

			<!-- 9-Discipline Ledger Bar -->
			<DisciplineLedgerBar
				disciplines={controller.dataset.disciplines}
				proficiencies={controller.characterState.proficiencies}
				masteries={progression?.masteries ?? []}
				activeFilterId={controller.disciplineFilterId}
				highestStratum={controller.highestStratum}
				globalCapacity={progression?.global_capacity ?? controller.globalCapacity}
				{globalUsed}
				discoveredNodeCount={controller.discoveredNodeCount}
				totalNodeCount={controller.dataset.nodes.length}
				onToggleFilter={handleSelectSector}
				onClearFilter={controller.clearDisciplineFilter}
			/>

			<!-- Main Atlas Body -->
			{#if activeTab === 'graph'}
				<div class="grid min-h-0 flex-1 grid-cols-1 lg:grid-cols-[minmax(0,1fr)_360px]">
					<div class="min-h-[340px] min-w-0 p-2">
						<KnowledgeGraphCanvas
							nodes={controller.dataset.nodes}
							connections={controller.dataset.connections}
							layout={controller.layout}
							{disciplinesById}
							evaluatedNodes={controller.evaluatedNodes}
							proficiencies={controller.characterState.proficiencies}
							highestStratum={controller.highestStratum}
							globalCapacity={progression?.global_capacity ?? controller.globalCapacity}
							selectedNodeId={controller.selectedNodeId}
							hoveredNodeId={controller.hoveredNodeId}
							connectedNodeIds={controller.connectedNodeIds}
							disciplineFilterId={controller.disciplineFilterId}
							panX={controller.panX}
							panY={controller.panY}
							zoom={controller.zoom}
							onPanBy={controller.panBy}
							onZoomAtPoint={controller.zoomAtPoint}
							onZoomIn={controller.zoomIn}
							onZoomOut={controller.zoomOut}
							onInitViewport={controller.initViewport}
							onFit={controller.fitToViewport}
							onSelectNode={controller.selectNode}
							onSelectSector={handleSelectSector}
							onResetHub={handleResetHub}
							onHoverNode={controller.setHoveredNode}
							onResize={(w, h) => {
								canvasWidth = w;
								canvasHeight = h;
							}}
						/>
					</div>

					<NodeInspectPanel
						selectedNode={controller.selectedNode}
						{selectedSeam}
						{disciplinesById}
						{nodeNamesById}
						{feedback}
						{feedbackKind}
						onSelectNode={handleSelectAndFocus}
						{onDiscoverNode}
						{onDiscoverTechnique}
					/>
				</div>
			{:else}
				<SpecializationLoadoutPanel
					techniquesById={controller.dataset.techniques}
					{disciplinesById}
					proficiencies={controller.characterState.proficiencies}
					globalCapacity={progression?.global_capacity ?? controller.globalCapacity}
					discoveredTechniqueIds={controller.characterState.discoveredTechniqueIds}
					{equippedLoadout}
					equippedStatus={progression?.equipped_status ?? []}
					atPlaceOfContemplation={progression?.at_place_of_contemplation ?? false}
					{feedback}
					{feedbackKind}
					onSaveLoadout={onUpdateLoadout}
					{onToggleTechnique}
				/>
			{/if}
		</div>
	</div>
{/if}
