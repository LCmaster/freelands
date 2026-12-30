<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { StageEngine } from './engine/stage-engine';
	import type { PerfStatsSnapshot } from './engine/perf-stats';
	import type { GraphicsQuality } from './graphics-settings';
	import { getActionCursor, type HoveredInteractable } from './interaction-ui';
	import type { StagePresentationConfig } from './stage-registry';
	import type { EntitySnapshot } from './types';

	interface Props {
		entities: EntitySnapshot[];
		localEntityId: string;
		attackTargetId?: string;
		recentHits?: Record<string, { damage: number; seq: number }>;
		recentAttacks?: Record<string, { seq: number }>;
		apiBaseUrl?: string;
		stageSize?: number;
		stageId?: string;
		stageConfig?: StagePresentationConfig;
		interactive?: boolean;
		graphicsQuality?: GraphicsQuality;
		onMove?: (x: number, z: number, y?: number) => void;
		onInteract?: (action: string, targetId: string) => void;
		onPerfStats?: (stats: PerfStatsSnapshot) => void;
	}

	let {
		entities,
		localEntityId,
		attackTargetId = '',
		recentHits = {},
		recentAttacks = {},
		apiBaseUrl,
		stageSize = 40,
		stageId = '',
		stageConfig,
		interactive = false,
		graphicsQuality = 'medium',
		onMove,
		onInteract,
		onPerfStats
	}: Props = $props();

	let container: HTMLDivElement | undefined = $state();
	let engine: StageEngine | null = null;
	let hoveredInteractable = $state<HoveredInteractable | null>(null);
	let canvasCursor = $derived(getActionCursor(hoveredInteractable?.action, interactive));

	onMount(() => {
		if (!container) return;
		engine = new StageEngine({
			container,
			graphicsQuality,
			onMove,
			onInteract,
			onHoverInteractable: (hovered) => {
				hoveredInteractable = hovered;
			},
			onPerfStats
		});
		engine.sync({
			entities,
			localEntityId,
			attackTargetId,
			recentHits,
			recentAttacks,
			apiBaseUrl,
			stageSize,
			stageId,
			stageConfig,
			interactive,
			graphicsQuality
		});
	});

	$effect(() => {
		if (!engine) return;
		engine.setCallbacks({
			onMove,
			onInteract,
			onHoverInteractable: (hovered) => {
				hoveredInteractable = hovered;
			},
			onPerfStats
		});
		engine.sync({
			entities,
			localEntityId,
			attackTargetId,
			recentHits,
			recentAttacks,
			apiBaseUrl,
			stageSize,
			stageId,
			stageConfig,
			interactive,
			graphicsQuality
		});
	});

	onDestroy(() => {
		engine?.dispose();
		engine = null;
	});
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
	bind:this={container}
	oncontextmenu={(e) => e.preventDefault()}
	class="relative isolate z-0 h-full w-full bg-sky-100"
	style:cursor={canvasCursor}
></div>
