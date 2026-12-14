<script lang="ts">
	import { onDestroy, type Snippet } from 'svelte';
	import { T } from '@threlte/core';
	import { HTML, type IntersectionEvent } from '@threlte/extras';
	import * as THREE from 'three';

	interface Props {
		label: string;
		range: number;
		inRange: boolean;
		isPrimaryTarget: boolean;
		interactive: boolean;
		isAttackable?: boolean;
		hidePrompt?: boolean;
		promptY?: number;
		onApproach: () => void;
		onInteract: () => void;
		onHoverChange?: (hovering: boolean) => void;
		children: Snippet;
	}

	let {
		label,
		range,
		inRange,
		isPrimaryTarget,
		interactive,
		isAttackable = false,
		hidePrompt = false,
		promptY = 2.7,
		onApproach,
		onInteract,
		onHoverChange,
		children
	}: Props = $props();

	let hovered = $state(false);

	let showRing = $derived(inRange || hovered || isPrimaryTarget);
	let showPrompt = $derived(interactive && !hidePrompt && (hovered || isPrimaryTarget));
	let ringColor = $derived(
		inRange
			? isAttackable
				? hovered || isPrimaryTarget
					? '#ef4444'
					: '#f87171'
				: hovered || isPrimaryTarget
					? '#10b981'
					: '#34d399'
			: isAttackable
				? '#fb923c'
				: '#38bdf8'
	);

	function setHovered(next: boolean) {
		if (hovered === next) return;
		hovered = next;
		onHoverChange?.(next);
	}

	function handleClick(event: IntersectionEvent<MouseEvent>) {
		if (!interactive) return;
		if (event.nativeEvent.button !== 0) return;
		event.stopPropagation();

		if (inRange) {
			onInteract();
		} else {
			onApproach();
		}
	}

	onDestroy(() => {
		if (hovered) {
			onHoverChange?.(false);
		}
	});
</script>

<T.Group
	onpointerenter={(e: IntersectionEvent<PointerEvent>) => {
		if (!interactive) return;
		e.stopPropagation();
		setHovered(true);
	}}
	onpointerleave={() => {
		setHovered(false);
	}}
	onclick={handleClick}
>
	{@render children()}

	{#if showRing}
		<!-- Entity highlight ring -->
		<T.Mesh position.y={0.04} rotation.x={-Math.PI / 2}>
			<T.RingGeometry args={[0.95, 1.2, 32]} />
			<T.MeshBasicMaterial
				color={ringColor}
				transparent
				opacity={hovered || isPrimaryTarget ? 0.9 : 0.45}
				side={THREE.DoubleSide}
			/>
		</T.Mesh>
	{/if}

	{#if hovered && interactive}
		<!-- Faint interaction range boundary while hovering -->
		<T.Mesh position.y={0.03} rotation.x={-Math.PI / 2}>
			<T.RingGeometry args={[Math.max(range - 0.08, 0.2), range, 48]} />
			<T.MeshBasicMaterial color={ringColor} transparent opacity={0.22} side={THREE.DoubleSide} />
		</T.Mesh>
	{/if}

	{#if showPrompt}
		<HTML position={[0, promptY, 0]} center pointerEvents="none">
			<div
				class="rounded border bg-gray-900 px-2 py-1 text-xs font-medium whitespace-nowrap shadow-md select-none"
				class:border-emerald-400={inRange && !isAttackable}
				class:text-emerald-200={inRange && !isAttackable}
				class:border-red-400={inRange && isAttackable}
				class:text-red-200={inRange && isAttackable}
				class:border-sky-400={!inRange && !isAttackable}
				class:text-sky-100={!inRange && !isAttackable}
				class:border-amber-400={!inRange && isAttackable}
				class:text-amber-100={!inRange && isAttackable}
			>
				{#if inRange}
					<span
						class="mr-1 rounded px-1 py-0.5 text-[10px] font-bold text-white"
						class:bg-emerald-600={!isAttackable}
						class:bg-red-600={isAttackable}
					>
						E
					</span>
					<span>{label}</span>
				{:else}
					<span>{label} · Click to approach</span>
				{/if}
			</div>
		</HTML>
	{/if}
</T.Group>
