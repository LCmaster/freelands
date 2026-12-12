<script lang="ts">
	import { T, useTask } from '@threlte/core';
	import * as THREE from 'three';
	import CharacterNameplate from './CharacterNameplate.svelte';
	import Interactable from './Interactable.svelte';
	import TargetEntity from './TargetEntity.svelte';
	import type { EntitySnapshot } from './types';

	interface Props {
		entity: EntitySnapshot;
		isLocalPlayer: boolean;
		inRange?: boolean;
		isPrimaryTarget?: boolean;
		isAttackTarget?: boolean;
		lastHit?: { damage: number; seq: number };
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
		isAttackTarget = false,
		lastHit,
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
	let isEntityDead = $derived(Boolean(entity.health && entity.health.current <= 0));
	let showNameplate = $derived(
		entity.kind === 'player' ||
			entity.kind === 'npc' ||
			entity.kind === 'creature' ||
			Boolean(entity.health && entity.interactable?.action === 'target.attack')
	);
	let isAttackable = $derived(entity.interactable?.action === 'target.attack');
	let nameplateY = $derived(entity.kind === 'creature' ? 1.85 : 2.9);
	let promptY = $derived(entity.kind === 'creature' ? 1.05 : showNameplate ? 1.7 : 2.7);
	let hitY = $derived(entity.kind === 'creature' ? 1.4 : 2.2);
	let creatureColor = $derived(isEntityDead ? '#6b645c' : '#d6c7b2');
	let creatureAccentColor = $derived(isEntityDead ? '#524c46' : '#a8957e');
</script>

{#snippet meshes()}
	{#if entity.kind === 'player' || entity.kind === 'npc'}
		<T.Group position.y={isEntityDead ? 0.5 : 0} rotation.z={isEntityDead ? Math.PI / 2 : 0}>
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
		</T.Group>
	{:else if entity.kind === 'creature'}
		<T.Group position.y={isEntityDead ? 0.22 : 0} rotation.z={isEntityDead ? Math.PI / 2 : 0}>
			<!-- Creature body + head + ears + tail (+Z forward) -->
			<T.Mesh position={[0, 0.26, -0.05]} castShadow receiveShadow>
				<T.BoxGeometry args={[0.58, 0.44, 0.78]} />
				<T.MeshStandardMaterial color={creatureColor} roughness={0.7} />
			</T.Mesh>
			<T.Mesh position={[0, 0.5, 0.32]} castShadow receiveShadow>
				<T.BoxGeometry args={[0.4, 0.36, 0.4]} />
				<T.MeshStandardMaterial color={creatureColor} roughness={0.65} />
			</T.Mesh>
			<T.Mesh position={[-0.1, 0.78, 0.28]} castShadow>
				<T.BoxGeometry args={[0.1, 0.28, 0.1]} />
				<T.MeshStandardMaterial color={creatureAccentColor} roughness={0.7} />
			</T.Mesh>
			<T.Mesh position={[0.1, 0.78, 0.28]} castShadow>
				<T.BoxGeometry args={[0.1, 0.28, 0.1]} />
				<T.MeshStandardMaterial color={creatureAccentColor} roughness={0.7} />
			</T.Mesh>
			<T.Mesh position={[0, 0.24, -0.5]}>
				<T.BoxGeometry args={[0.2, 0.2, 0.2]} />
				<T.MeshStandardMaterial color="#f5f5f4" roughness={0.75} />
			</T.Mesh>
		</T.Group>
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
	{#if showNameplate}
		<CharacterNameplate
			name={entity.name}
			health={entity.health}
			{isLocalPlayer}
			positionY={nameplateY}
		/>
	{/if}
	<TargetEntity activeTarget={isAttackTarget} isDead={isEntityDead} {lastHit} {hitY} />
	{#if entity.interactable && !isEntityDead}
		<Interactable
			label={entity.interactable.label}
			range={entity.interactable.range}
			{inRange}
			{isPrimaryTarget}
			{interactive}
			{isAttackable}
			{promptY}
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
