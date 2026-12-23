<script lang="ts">
	import { T, useTask, useThrelte } from '@threlte/core';
	import { interactivity, OrbitControls, type IntersectionEvent } from '@threlte/extras';
	import * as THREE from 'three';
	import type { OrbitControls as ThreeOrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';
	import { ApproachController, distanceXZ } from './approach';
	import {
		getEntityActions,
		resolveEntityLeftClick,
		updateHoveredInteractable,
		type HoveredInteractable
	} from './interaction-ui';
	import StageEntity from './StageEntity.svelte';
	import type { EntitySnapshot, ResourceSnapshot } from './types';

	interface Props {
		entities: EntitySnapshot[];
		localEntityId: string;
		localStamina?: ResourceSnapshot;
		attackTargetId?: string;
		recentHits?: Record<string, { damage: number; seq: number }>;
		stageSize: number;
		interactive: boolean;
		onMove?: (x: number, z: number) => void;
		onInteract?: (action: string, targetId: string) => void;
		onHoverInteractable?: (hovered: HoveredInteractable | null) => void;
	}

	let {
		entities,
		localEntityId,
		localStamina,
		attackTargetId = '',
		recentHits = {},
		stageSize,
		interactive,
		onMove,
		onInteract,
		onHoverInteractable
	}: Props = $props();

	interactivity();

	const { scene, size } = useThrelte();

	$effect(() => {
		scene.background = new THREE.Color('#dbeafe');
	});

	let center = $derived(stageSize / 2);
	let initialZoom = $derived(Math.min($size.width, $size.height) / (stageSize * 0.85));

	let cameraRef: THREE.OrthographicCamera | undefined = $state();
	let controlsRef: ThreeOrbitControls | undefined = $state();

	const targetFocus = new THREE.Vector3();
	const currentFocus = new THREE.Vector3();
	const focusDelta = new THREE.Vector3();
	let focusInitialized = false;

	let localEntity = $derived(entities.find((e) => e.id === localEntityId));

	$effect(() => {
		if (localEntity) {
			targetFocus.set(localEntity.position.x, localEntity.position.y + 1, localEntity.position.z);
		} else {
			targetFocus.set(center, 0, center);
		}
	});

	let inRangeIds = $derived.by(() => {
		const set: Record<string, boolean> = {};
		if (!localEntity) return set;
		for (const e of entities) {
			if (!e.interactable) continue;
			if (e.health && e.health.current <= 0) continue;
			if (distanceXZ(localEntity.position, e.position) <= e.interactable.range) {
				set[e.id] = true;
			}
		}
		return set;
	});

	let nearestInteractableId = $derived.by(() => {
		if (!localEntity) return '';
		let bestId = '';
		let bestDist = Infinity;
		for (const e of entities) {
			if (!e.interactable) continue;
			if (e.id === attackTargetId) continue;
			if (e.health && e.health.current <= 0) continue;
			const d = distanceXZ(localEntity.position, e.position);
			if (d <= e.interactable.range && d < bestDist) {
				bestDist = d;
				bestId = e.id;
			}
		}
		return bestId;
	});

	const approach = new ApproachController();
	let pendingTargetId = $state('');
	let trackedLocalEntityId = '';
	let hoveredInteractable: HoveredInteractable | null = null;

	function syncPendingTarget() {
		pendingTargetId = approach.targetId;
	}

	function handleEntityHover(entity: EntitySnapshot, hovering: boolean) {
		const action = entity.interactable?.action ?? '';
		const next = updateHoveredInteractable(hoveredInteractable, entity.id, action, hovering);
		if (next !== hoveredInteractable) {
			hoveredInteractable = next;
			onHoverInteractable?.(next);
		}
	}

	$effect(() => {
		if (!hoveredInteractable) return;
		if (!interactive) {
			hoveredInteractable = null;
			onHoverInteractable?.(null);
			return;
		}
		const target = entities.find((e) => e.id === hoveredInteractable!.id);
		if (!target || !target.interactable || (target.health && target.health.current <= 0)) {
			hoveredInteractable = null;
			onHoverInteractable?.(null);
		}
	});

	$effect(() => {
		if (localEntityId !== trackedLocalEntityId) {
			trackedLocalEntityId = localEntityId;
			approach.cancel();
		}
		const cmd = approach.evaluate(localEntity, entities, interactive, stageSize);
		syncPendingTarget();
		if (cmd.type === 'interact') {
			onInteract?.(cmd.action, cmd.targetId);
		} else if (cmd.type === 'move') {
			onMove?.(cmd.x, cmd.z);
		}
	});

	let markerPos = $state<[number, number, number]>([0, 0.05, 0]);
	let markerVisible = $state(false);
	let markerHideAt = 0;

	useTask((delta) => {
		if (controlsRef && cameraRef) {
			if (!focusInitialized) {
				currentFocus.copy(targetFocus);
				controlsRef.target.copy(currentFocus);
				controlsRef.update();
				focusInitialized = true;
			} else {
				const alpha = 1 - Math.exp(-10 * delta);
				focusDelta.copy(currentFocus);
				currentFocus.lerp(targetFocus, alpha);
				focusDelta.subVectors(currentFocus, focusDelta);
				// Shift both camera and orbit target by the same delta so user orbit angle is preserved.
				cameraRef.position.add(focusDelta);
				controlsRef.target.copy(currentFocus);
				controlsRef.update();
			}
		}

		if (markerVisible && performance.now() > markerHideAt) {
			markerVisible = false;
		}
	});

	function showMoveMarker(x: number, z: number) {
		markerPos = [x, 0.05, z];
		markerVisible = true;
		markerHideAt = performance.now() + 900;
	}

	function handleGroundClick(event: IntersectionEvent<MouseEvent>) {
		if (!interactive || !onMove) return;
		if (event.nativeEvent.button !== 0) return;
		event.stopPropagation();
		approach.cancel();
		syncPendingTarget();
		const pt = event.point;
		const x = Number(pt.x.toFixed(2));
		const z = Number(pt.z.toFixed(2));
		showMoveMarker(x, z);
		onMove(x, z);
	}

	function handleEntityInteract(target: EntitySnapshot) {
		if (!interactive) return;
		const resolution = resolveEntityLeftClick(getEntityActions(target));
		if (resolution.mode !== 'execute') return;

		if (target.id === attackTargetId && resolution.option.action === 'target.attack') return;

		const cmd = approach.startOrInteract(localEntity, target, stageSize);
		syncPendingTarget();
		if (cmd.type === 'interact') {
			onInteract?.(cmd.action, cmd.targetId);
		} else if (cmd.type === 'move') {
			showMoveMarker(cmd.x, cmd.z);
			onMove?.(cmd.x, cmd.z);
		}
	}

	function handleKeyDown(event: KeyboardEvent) {
		if (!interactive) return;
		const active = document.activeElement;
		if (
			active instanceof HTMLInputElement ||
			active instanceof HTMLTextAreaElement ||
			(active instanceof HTMLElement && active.isContentEditable)
		) {
			return;
		}
		if (event.key === 'Escape' && pendingTargetId) {
			approach.cancel();
			syncPendingTarget();
			return;
		}
		if (!onInteract || !nearestInteractableId) return;
		if (event.key !== 'e' && event.key !== 'E') return;
		const target = entities.find((e) => e.id === nearestInteractableId);
		if (!target?.interactable) return;
		event.preventDefault();
		approach.cancel();
		syncPendingTarget();
		onInteract(target.interactable.action, target.id);
	}
</script>

<svelte:window onkeydown={handleKeyDown} />

<T.OrthographicCamera
	bind:ref={cameraRef}
	makeDefault
	position={[center + 35, 35, center + 35]}
	zoom={initialZoom}
	near={0.1}
	far={250}
>
	<OrbitControls
		bind:ref={controlsRef}
		enableDamping
		dampingFactor={0.08}
		enablePan={false}
		minPolarAngle={0.35}
		maxPolarAngle={Math.PI / 2.2}
		minZoom={6}
		maxZoom={45}
		mouseButtons={{
			LEFT: null,
			MIDDLE: THREE.MOUSE.ROTATE,
			RIGHT: THREE.MOUSE.ROTATE
		}}
	/>
</T.OrthographicCamera>

<T.HemisphereLight args={['#f8fafc', '#4d7c0f', 0.9]} />

<T.DirectionalLight
	position={[center + 20, 35, center + 10]}
	intensity={1.1}
	castShadow
	shadow.mapSize={[1024, 1024]}
	shadow.camera.left={-stageSize}
	shadow.camera.right={stageSize}
	shadow.camera.top={stageSize}
	shadow.camera.bottom={-stageSize}
/>

<!-- Ground plane + grid -->
<T.Mesh
	position={[center, 0, center]}
	rotation.x={-Math.PI / 2}
	receiveShadow
	onclick={handleGroundClick}
>
	<T.PlaneGeometry args={[stageSize, stageSize]} />
	<T.MeshStandardMaterial color="#86efac" roughness={0.95} />
</T.Mesh>

<T.GridHelper
	args={[stageSize, stageSize / 2, '#15803d', '#4ade80']}
	position={[center, 0.01, center]}
/>

{#if markerVisible}
	<T.Mesh position={markerPos} rotation.x={-Math.PI / 2}>
		<T.RingGeometry args={[0.4, 0.65, 24]} />
		<T.MeshBasicMaterial color="#4f46e5" side={THREE.DoubleSide} />
	</T.Mesh>
{/if}

{#each entities as entity (entity.id)}
	<StageEntity
		{entity}
		isLocalPlayer={entity.id === localEntityId}
		stamina={entity.id === localEntityId ? localStamina : undefined}
		inRange={Boolean(inRangeIds[entity.id])}
		isPrimaryTarget={entity.id === nearestInteractableId}
		isPendingTarget={entity.id === pendingTargetId}
		isAttackTarget={entity.id === attackTargetId}
		lastHit={recentHits[entity.id]}
		{interactive}
		onInteract={() => handleEntityInteract(entity)}
		onHoverChange={(hovering) => handleEntityHover(entity, hovering)}
	/>
{/each}
