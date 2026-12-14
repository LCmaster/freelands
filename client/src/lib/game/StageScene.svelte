<script lang="ts">
	import { T, useTask, useThrelte } from '@threlte/core';
	import { interactivity, OrbitControls, type IntersectionEvent } from '@threlte/extras';
	import * as THREE from 'three';
	import type { OrbitControls as ThreeOrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';
	import StageEntity from './StageEntity.svelte';
	import type { EntitySnapshot } from './types';

	interface Props {
		entities: EntitySnapshot[];
		localEntityId: string;
		attackTargetId?: string;
		recentHits?: Record<string, { damage: number; seq: number }>;
		stageSize: number;
		interactive: boolean;
		onMove?: (x: number, z: number) => void;
		onInteract?: (action: string, targetId: string) => void;
		onHoverInteractable?: (hovering: boolean) => void;
	}

	let {
		entities,
		localEntityId,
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

	function distanceXZ(a: EntitySnapshot, b: EntitySnapshot): number {
		const dx = a.position.x - b.position.x;
		const dz = a.position.z - b.position.z;
		return Math.hypot(dx, dz);
	}

	let inRangeIds = $derived.by(() => {
		const set: Record<string, boolean> = {};
		if (!localEntity) return set;
		for (const e of entities) {
			if (!e.interactable) continue;
			if (e.health && e.health.current <= 0) continue;
			if (distanceXZ(localEntity, e) <= e.interactable.range) {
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
			const d = distanceXZ(localEntity, e);
			if (d <= e.interactable.range && d < bestDist) {
				bestDist = d;
				bestId = e.id;
			}
		}
		return bestId;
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
		const pt = event.point;
		const x = Number(pt.x.toFixed(2));
		const z = Number(pt.z.toFixed(2));
		showMoveMarker(x, z);
		onMove(x, z);
	}

	function handleApproach(target: EntitySnapshot) {
		if (!interactive || !onMove || !target.interactable) return;
		let destX = target.position.x;
		let destZ = target.position.z;

		if (localEntity) {
			const dx = target.position.x - localEntity.position.x;
			const dz = target.position.z - localEntity.position.z;
			const dist = Math.hypot(dx, dz);
			const stopDist = target.interactable.range * 0.65;
			if (dist > stopDist && dist > 0.001) {
				const scale = (dist - stopDist) / dist;
				destX = localEntity.position.x + dx * scale;
				destZ = localEntity.position.z + dz * scale;
			}
		}

		destX = Number(Math.max(0, Math.min(stageSize, destX)).toFixed(2));
		destZ = Number(Math.max(0, Math.min(stageSize, destZ)).toFixed(2));
		showMoveMarker(destX, destZ);
		onMove(destX, destZ);
	}

	function handleKeyDown(event: KeyboardEvent) {
		if (!interactive || !onInteract || !nearestInteractableId) return;
		if (event.key !== 'e' && event.key !== 'E') return;
		const active = document.activeElement;
		if (
			active instanceof HTMLInputElement ||
			active instanceof HTMLTextAreaElement ||
			(active instanceof HTMLElement && active.isContentEditable)
		) {
			return;
		}
		const target = entities.find((e) => e.id === nearestInteractableId);
		if (!target?.interactable) return;
		event.preventDefault();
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
		inRange={Boolean(inRangeIds[entity.id])}
		isPrimaryTarget={entity.id === nearestInteractableId}
		isAttackTarget={entity.id === attackTargetId}
		lastHit={recentHits[entity.id]}
		{interactive}
		onApproach={() => handleApproach(entity)}
		onInteract={() => {
			if (entity.interactable) {
				onInteract?.(entity.interactable.action, entity.id);
			}
		}}
		onHoverChange={onHoverInteractable}
	/>
{/each}
