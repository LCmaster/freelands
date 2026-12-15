<script lang="ts">
	import { Canvas } from '@threlte/core';
	import StageScene from './StageScene.svelte';
	import type { EntitySnapshot, ResourceSnapshot } from './types';

	interface Props {
		entities: EntitySnapshot[];
		localEntityId: string;
		localStamina?: ResourceSnapshot;
		attackTargetId?: string;
		recentHits?: Record<string, { damage: number; seq: number }>;
		stageSize?: number;
		interactive?: boolean;
		onMove?: (x: number, z: number) => void;
		onInteract?: (action: string, targetId: string) => void;
	}

	let {
		entities,
		localEntityId,
		localStamina,
		attackTargetId = '',
		recentHits = {},
		stageSize = 40,
		interactive = false,
		onMove,
		onInteract
	}: Props = $props();

	let hoveringInteractable = $state(false);
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
	oncontextmenu={(e) => e.preventDefault()}
	class="relative isolate z-0 h-full w-full bg-sky-100"
	class:cursor-pointer={interactive && hoveringInteractable}
	class:cursor-crosshair={interactive && !hoveringInteractable}
>
	<Canvas>
		<StageScene
			{entities}
			{localEntityId}
			{localStamina}
			{attackTargetId}
			{recentHits}
			{stageSize}
			{interactive}
			{onMove}
			{onInteract}
			onHoverInteractable={(hovering) => (hoveringInteractable = hovering)}
		/>
	</Canvas>
</div>
