<script lang="ts">
	import { T, useTask } from '@threlte/core';
	import * as THREE from 'three';
	import CharacterNameplate from './CharacterNameplate.svelte';
	import Interactable from './Interactable.svelte';
	import type { EntitySnapshot } from './types';

	interface Props {
		entity: EntitySnapshot;
		isLocalPlayer: boolean;
		inRange?: boolean;
		isPrimaryTarget?: boolean;
		interactive?: boolean;
		onApproach?: () => void;
		onInteract?: () => void;
		onHoverChange?: (hovering: boolean) => void;
	}

	let {
		entity,
		isLocalPlayer,
		inRange = false,
		isPrimaryTarget = false,
		interactive = false,
		onApproach = () => {},
		onInteract = () => {},
		onHoverChange
	}: Props = $props();

	let group: THREE.Group | undefined = $state();
	let doorPivot: THREE.Group | undefined = $state();
	let initialized = false;
	let doorInitialized = false;

	const targetPos = new THREE.Vector3();
	const targetQuat = new THREE.Quaternion();
	let targetDoorAngle = $derived(entity.door?.is_open ? -Math.PI * 0.47 : 0);

	$effect(() => {
		targetPos.set(entity.position.x, entity.position.y, entity.position.z);
		targetQuat.set(entity.rotation.x, entity.rotation.y, entity.rotation.z, entity.rotation.w);
		if (group && !initialized) {
			group.position.copy(targetPos);
			group.quaternion.copy(targetQuat);
			initialized = true;
		}
		if (doorPivot && !doorInitialized) {
			doorPivot.rotation.y = targetDoorAngle;
			doorInitialized = true;
		}
	});

	// Imperative 60 FPS interpolation directly on the Three.js Group refs.
	useTask((delta) => {
		if (group) {
			if (!initialized) {
				group.position.copy(targetPos);
				group.quaternion.copy(targetQuat);
				initialized = true;
			} else {
				const alpha = 1 - Math.exp(-15 * delta);
				group.position.lerp(targetPos, alpha);
				group.quaternion.slerp(targetQuat, alpha);
			}
		}

		if (doorPivot) {
			if (!doorInitialized) {
				doorPivot.rotation.y = targetDoorAngle;
				doorInitialized = true;
			} else {
				const doorAlpha = 1 - Math.exp(-10 * delta);
				doorPivot.rotation.y += (targetDoorAngle - doorPivot.rotation.y) * doorAlpha;
			}
		}
	});

	let bodyColor = $derived(
		entity.kind === 'player' ? (isLocalPlayer ? '#4f46e5' : '#059669') : '#d97706'
	);
	let headColor = $derived(
		entity.kind === 'player' ? (isLocalPlayer ? '#818cf8' : '#34d399') : '#fbbf24'
	);
</script>

{#snippet meshes()}
	{#if entity.kind === 'player' || entity.kind === 'npc'}
		<!-- Stacked cubes: body + head + front visor (+Z) -->
		<T.Mesh position.y={0.6} castShadow receiveShadow>
			<T.BoxGeometry args={[1, 1.2, 1]} />
			<T.MeshStandardMaterial color={bodyColor} roughness={0.6} />
		</T.Mesh>
		<T.Mesh position.y={1.525} castShadow receiveShadow>
			<T.BoxGeometry args={[0.65, 0.65, 0.65]} />
			<T.MeshStandardMaterial color={headColor} roughness={0.5} />
		</T.Mesh>
		<T.Mesh position={[0, 1.55, 0.35]}>
			<T.BoxGeometry args={[0.35, 0.14, 0.12]} />
			<T.MeshStandardMaterial color="#f8fafc" roughness={0.3} />
		</T.Mesh>
	{:else if entity.kind === 'location'}
		<T.Mesh position.y={1.8} castShadow receiveShadow>
			<T.BoxGeometry args={[6, 3.6, 6]} />
			<T.MeshStandardMaterial color="#78716c" roughness={0.85} />
		</T.Mesh>
		<T.Mesh position.y={4.0} castShadow>
			<T.BoxGeometry args={[6.6, 0.8, 6.6]} />
			<T.MeshStandardMaterial color="#991b1b" roughness={0.8} />
		</T.Mesh>
	{:else if entity.archetype_id === 'fountain'}
		<T.Mesh position.y={0.3} castShadow receiveShadow>
			<T.BoxGeometry args={[3.2, 0.6, 3.2]} />
			<T.MeshStandardMaterial color="#94a3b8" roughness={0.8} />
		</T.Mesh>
		<T.Mesh position.y={0.65}>
			<T.BoxGeometry args={[2.4, 0.3, 2.4]} />
			<T.MeshStandardMaterial color="#38bdf8" roughness={0.25} />
		</T.Mesh>
	{:else if entity.door || entity.archetype_id === 'inn_door'}
		<T.Group position={[-0.7, 0, 0]} bind:ref={doorPivot}>
			<T.Mesh position={[0.7, 1.1, 0]} castShadow>
				<T.BoxGeometry args={[1.4, 2.2, 0.3]} />
				<T.MeshStandardMaterial color="#713f12" roughness={0.75} />
			</T.Mesh>
		</T.Group>
	{:else}
		<T.Mesh position.y={0.6} castShadow>
			<T.BoxGeometry args={[1.2, 1.2, 1.2]} />
			<T.MeshStandardMaterial color="#64748b" roughness={0.7} />
		</T.Mesh>
	{/if}
{/snippet}

<T.Group name={entity.id} bind:ref={group}>
	{#if entity.kind === 'player' || entity.kind === 'npc' || entity.kind === 'creature'}
		<CharacterNameplate name={entity.name} health={entity.health} {isLocalPlayer} />
	{/if}
	{#if entity.interactable}
		<Interactable
			label={entity.interactable.label}
			range={entity.interactable.range}
			{inRange}
			{isPrimaryTarget}
			{interactive}
			{onApproach}
			{onInteract}
			{onHoverChange}
		>
			{@render meshes()}
		</Interactable>
	{:else}
		{@render meshes()}
	{/if}
</T.Group>
