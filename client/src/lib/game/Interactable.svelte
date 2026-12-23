<script lang="ts">
	import { onDestroy, type Snippet } from 'svelte';
	import { T, useTask } from '@threlte/core';
	import { HTML, type IntersectionEvent } from '@threlte/extras';
	import * as THREE from 'three';
	import type { ClickColliderSpec } from './entity-visuals';
	import { getActionCursor, getActionVisualKind } from './interaction-ui';

	const HOVER_LEAVE_GRACE_MS = 150;

	interface Props {
		action: string;
		label: string;
		range: number;
		collider: ClickColliderSpec;
		inRange: boolean;
		isPrimaryTarget: boolean;
		isPendingTarget?: boolean;
		interactive: boolean;
		isAttackable?: boolean;
		hidePrompt?: boolean;
		promptY?: number;
		onInteract: () => void;
		onHoverChange?: (hovering: boolean) => void;
		children: Snippet;
	}

	let {
		action,
		label,
		range,
		collider,
		inRange,
		isPrimaryTarget,
		isPendingTarget = false,
		interactive,
		isAttackable = false,
		hidePrompt = false,
		promptY = 2.7,
		onInteract,
		onHoverChange,
		children
	}: Props = $props();

	let meshHovered = $state(false);
	let pillHovered = $state(false);
	let graceActive = $state(false);
	let leaveTimer: ReturnType<typeof setTimeout> | null = null;
	let lastReportedHover = false;

	let ringMeshRef: THREE.Mesh | undefined = $state();
	let ringMatRef: THREE.MeshBasicMaterial | undefined = $state();
	let pulseTime = 0;

	let hovered = $derived(interactive && (meshHovered || pillHovered || graceActive));
	let visualKind = $derived(getActionVisualKind(action));
	let pillCursor = $derived(getActionCursor(action, interactive));
	let showRing = $derived(inRange || hovered || isPrimaryTarget || isPendingTarget);
	let showPrompt = $derived(
		interactive && !hidePrompt && (hovered || isPrimaryTarget || isPendingTarget)
	);
	let isApproaching = $derived(isPendingTarget && !inRange);
	let showKeycap = $derived(inRange && isPrimaryTarget);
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

	function clearLeaveTimer() {
		if (leaveTimer !== null) {
			clearTimeout(leaveTimer);
			leaveTimer = null;
		}
	}

	function enterSource(source: 'mesh' | 'pill') {
		if (!interactive) return;
		clearLeaveTimer();
		graceActive = false;
		if (source === 'mesh') {
			meshHovered = true;
		} else {
			pillHovered = true;
		}
	}

	function leaveSource(source: 'mesh' | 'pill') {
		if (source === 'mesh') {
			meshHovered = false;
		} else {
			pillHovered = false;
		}
		if (!meshHovered && !pillHovered && interactive) {
			clearLeaveTimer();
			graceActive = true;
			leaveTimer = setTimeout(() => {
				leaveTimer = null;
				graceActive = false;
			}, HOVER_LEAVE_GRACE_MS);
		}
	}

	$effect(() => {
		if (!interactive) {
			clearLeaveTimer();
			meshHovered = false;
			pillHovered = false;
			graceActive = false;
		}
	});

	$effect(() => {
		if (hovered !== lastReportedHover) {
			lastReportedHover = hovered;
			onHoverChange?.(hovered);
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

	function handlePillPointerDown(event: PointerEvent) {
		if (event.button !== 0) return;
		event.stopPropagation();
	}

	function handlePillClick(event: MouseEvent) {
		if (event.button !== 0) return;
		event.stopPropagation();
		if (!interactive) return;
		onInteract();
	}

	onDestroy(() => {
		clearLeaveTimer();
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
			enterSource('mesh');
		}}
		onpointerleave={() => {
			leaveSource('mesh');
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

	{#if showPrompt}
		<HTML position={[0, promptY, 0]} center pointerEvents="auto">
			<button
				type="button"
				style:cursor={pillCursor}
				onpointerenter={() => enterSource('pill')}
				onpointerleave={() => leaveSource('pill')}
				onpointerdown={handlePillPointerDown}
				onclick={handlePillClick}
				class="inline-flex items-center gap-1.5 rounded border bg-gray-900/95 px-2.5 py-1 text-xs font-medium whitespace-nowrap shadow-md transition-[filter,box-shadow,border-color] select-none hover:brightness-115 focus-visible:ring-2 focus-visible:ring-amber-300/70 focus-visible:outline-none"
				class:border-emerald-400={inRange && !isAttackable}
				class:text-emerald-200={inRange && !isAttackable}
				class:border-red-400={inRange && isAttackable}
				class:text-red-200={inRange && isAttackable}
				class:border-sky-400={!inRange && !isAttackable}
				class:text-sky-100={!inRange && !isAttackable}
				class:border-amber-400={!inRange && isAttackable}
				class:text-amber-100={!inRange && isAttackable}
				class:ring-1={hovered || isApproaching}
				class:ring-emerald-300={inRange && !isAttackable && hovered}
				class:ring-red-300={inRange && isAttackable && hovered}
				class:ring-sky-300={!inRange && !isAttackable && (hovered || isApproaching)}
				class:ring-amber-300={!inRange && isAttackable && (hovered || isApproaching)}
			>
				{#if showKeycap}
					<span
						class="rounded px-1 py-0.5 text-[10px] leading-none font-bold text-white"
						class:bg-emerald-600={!isAttackable}
						class:bg-red-600={isAttackable}
					>
						E
					</span>
				{/if}

				{#if isApproaching}
					<span
						aria-hidden="true"
						class="h-1.5 w-1.5 shrink-0 animate-pulse rounded-full"
						class:bg-sky-300={!isAttackable}
						class:bg-amber-300={isAttackable}
					></span>
				{/if}

				{#if visualKind === 'attack'}
					<svg
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="2"
						stroke-linecap="round"
						stroke-linejoin="round"
						aria-hidden="true"
						class="h-3.5 w-3.5 shrink-0"
					>
						<path d="M14.5 17.5L3 6V3h3l11.5 11.5" />
						<path d="M13 19l6-6" />
						<path d="M16 16l4 4" />
						<path d="M19 21l2-2" />
					</svg>
				{:else if visualKind === 'talk'}
					<svg
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="2"
						stroke-linecap="round"
						stroke-linejoin="round"
						aria-hidden="true"
						class="h-3.5 w-3.5 shrink-0"
					>
						<path
							d="M21 11.5a8.38 8.38 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.38 8.38 0 0 1-3.8-.9L3 21l1.9-5.7a8.38 8.38 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.38 8.38 0 0 1 3.8-.9h.5a8.48 8.48 0 0 1 8 8v.5z"
						/>
					</svg>
				{:else if visualKind === 'pickup'}
					<svg
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="2"
						stroke-linecap="round"
						stroke-linejoin="round"
						aria-hidden="true"
						class="h-3.5 w-3.5 shrink-0"
					>
						<path d="M18 11V6a2 2 0 0 0-4 0v4" />
						<path d="M14 10V4a2 2 0 0 0-4 0v6" />
						<path d="M10 10.5V6a2 2 0 0 0-4 0v8" />
						<path
							d="M18 8a2 2 0 1 1 4 0v6a8 8 0 0 1-8 8h-2c-2.8 0-4.5-.86-5.99-2.34l-3.6-3.6a2 2 0 0 1 2.83-2.82L7 15"
						/>
					</svg>
				{:else if visualKind === 'loot'}
					<svg
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="2"
						stroke-linecap="round"
						stroke-linejoin="round"
						aria-hidden="true"
						class="h-3.5 w-3.5 shrink-0"
					>
						<path d="M9 3h6l-1.5 4h-3L9 3z" />
						<path d="M8.5 7c-2.7 1.4-4 4-4 7 0 3.5 2.5 6 7.5 6s7.5-2.5 7.5-6c0-3-1.3-5.6-4-7h-7z" />
					</svg>
				{:else if visualKind === 'trade'}
					<svg
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="2"
						stroke-linecap="round"
						stroke-linejoin="round"
						aria-hidden="true"
						class="h-3.5 w-3.5 shrink-0"
					>
						<circle cx="12" cy="12" r="9" />
						<path d="M14.8 9A2 2 0 0 0 13 8h-2a2 2 0 0 0 0 4h2a2 2 0 0 1 0 4h-2a2 2 0 0 1-1.8-1" />
						<path d="M12 6v2m0 8v2" />
					</svg>
				{:else if visualKind === 'door'}
					<svg
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="2"
						stroke-linecap="round"
						stroke-linejoin="round"
						aria-hidden="true"
						class="h-3.5 w-3.5 shrink-0"
					>
						<path d="M13 4h3a2 2 0 0 1 2 2v14" />
						<path d="M2 20h20" />
						<path d="M13 20V4L6 6v14" />
						<circle cx="10.5" cy="12" r="0.8" fill="currentColor" />
					</svg>
				{/if}

				<span>{isApproaching ? `Approaching · ${label}` : label}</span>
			</button>
		</HTML>
	{/if}
</T.Group>
