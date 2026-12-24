<script lang="ts">
	import { onDestroy, type Snippet } from 'svelte';
	import { T, useTask } from '@threlte/core';
	import type { IntersectionEvent } from '@threlte/extras';
	import * as THREE from 'three';
	import type { ClickColliderSpec } from './entity-visuals';

	interface Props {
		range: number;
		collider: ClickColliderSpec;
		inRange: boolean;
		isPrimaryTarget: boolean;
		isPendingTarget?: boolean;
		interactive: boolean;
		isAttackable?: boolean;
		onInteract: () => void;
		onHoverChange?: (hovering: boolean) => void;
		children: Snippet;
	}

	let {
		range,
		collider,
		inRange,
		isPrimaryTarget,
		isPendingTarget = false,
		interactive,
		isAttackable = false,
		onInteract,
		onHoverChange,
		children
	}: Props = $props();

	let hovered = $state(false);
	let lastReportedHover = false;

	let ringMeshRef: THREE.Mesh | undefined = $state();
	let ringMatRef: THREE.MeshBasicMaterial | undefined = $state();
	let pulseTime = 0;

	let showRing = $derived(inRange || hovered || isPrimaryTarget || isPendingTarget);
	let baseRingOpacity = $derived(hovered || isPrimaryTarget || isPendingTarget ? 0.9 : 0.45);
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

	$effect(() => {
		if (!interactive) {
			hovered = false;
		}
	});

	$effect(() => {
		const current = interactive && hovered;
		if (current !== lastReportedHover) {
			lastReportedHover = current;
			onHoverChange?.(current);
		}
	});

	useTask((delta) => {
		if (!ringMeshRef || !ringMatRef) {
			pulseTime = 0;
			return;
		}
		if (isPendingTarget) {
			pulseTime += delta;
			const wave = Math.sin(pulseTime * 6);
			ringMeshRef.scale.setScalar(1 + 0.08 * wave);
			ringMatRef.opacity = 0.65 + 0.25 * wave;
		} else {
			if (pulseTime !== 0) {
				pulseTime = 0;
				ringMeshRef.scale.setScalar(1);
			}
			ringMatRef.opacity = baseRingOpacity;
		}
	});

	function handleMeshClick(event: IntersectionEvent<MouseEvent>) {
		if (!interactive) return;
		if (event.nativeEvent.button !== 0) return;
		event.stopPropagation();
		onInteract();
	}

	onDestroy(() => {
		if (lastReportedHover) {
			lastReportedHover = false;
			onHoverChange?.(false);
		}
	});
</script>

<T.Group>
	<!-- Clickable entity geometry + forgiving invisible click collider -->
	<T.Group
		onpointerenter={(e: IntersectionEvent<PointerEvent>) => {
			if (!interactive) return;
			e.stopPropagation();
			hovered = true;
		}}
		onpointerleave={() => {
			hovered = false;
		}}
		onclick={handleMeshClick}
	>
		{@render children()}

		{#if interactive}
			<!-- Raycastable invisible collider (must stay visible=true for Three.js Raycaster) -->
			<T.Mesh position.y={collider.yOffset}>
				{#if collider.shape === 'cylinder'}
					<T.CylinderGeometry args={[collider.radius, collider.radius, collider.height, 16]} />
				{:else}
					<T.BoxGeometry args={[collider.width, collider.height, collider.depth]} />
				{/if}
				<T.MeshBasicMaterial transparent opacity={0} depthWrite={false} colorWrite={false} />
			</T.Mesh>
		{/if}
	</T.Group>

	{#if showRing}
		<!-- Entity highlight ring (non-clickable visual) -->
		<T.Mesh bind:ref={ringMeshRef} position.y={0.04} rotation.x={-Math.PI / 2}>
			<T.RingGeometry args={[0.95, 1.2, 32]} />
			<T.MeshBasicMaterial
				bind:ref={ringMatRef}
				color={ringColor}
				transparent
				opacity={baseRingOpacity}
				side={THREE.DoubleSide}
			/>
		</T.Mesh>
	{/if}

	{#if hovered && interactive}
		<!-- Faint interaction range boundary while hovering (non-clickable visual) -->
		<T.Mesh position.y={0.03} rotation.x={-Math.PI / 2}>
			<T.RingGeometry args={[Math.max(range - 0.08, 0.2), range, 48]} />
			<T.MeshBasicMaterial color={ringColor} transparent opacity={0.22} side={THREE.DoubleSide} />
		</T.Mesh>
	{/if}
</T.Group>
