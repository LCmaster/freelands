<script lang="ts">
	import { Canvas } from '@threlte/core';
	import { getActionCursor, type HoveredInteractable } from './interaction-ui';
	import type { StagePresentationConfig } from './stage-registry';
	import StageScene from './StageScene.svelte';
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
		onMove?: (x: number, z: number, y?: number) => void;
		onInteract?: (action: string, targetId: string) => void;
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
		onMove,
		onInteract
	}: Props = $props();

	let hoveredInteractable = $state<HoveredInteractable | null>(null);
	let canvasCursor = $derived(getActionCursor(hoveredInteractable?.action, interactive));
	const canvasDpr =
		typeof window !== 'undefined' ? Math.min(window.devicePixelRatio || 1, 1.5) : 1;
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
	oncontextmenu={(e) => e.preventDefault()}
	class="relative isolate z-0 h-full w-full bg-sky-100"
	style:cursor={canvasCursor}
>
	<Canvas dpr={canvasDpr}>
		<StageScene
			{entities}
			{localEntityId}
			{attackTargetId}
			{recentHits}
			{recentAttacks}
			{apiBaseUrl}
			{stageSize}
			{stageId}
			{stageConfig}
			{interactive}
			{onMove}
			{onInteract}
			onHoverInteractable={(hovered) => (hoveredInteractable = hovered)}
		/>
	</Canvas>
</div>
