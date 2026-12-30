<script lang="ts">
	import { T, useTask } from '@threlte/core';
	import * as THREE from 'three';
	import CharacterNameplate from './CharacterNameplate.svelte';
	import Interactable from './Interactable.svelte';
	import TargetEntity from './TargetEntity.svelte';
	import { getEntityVisualMeta, shouldHideProceduralShell } from './entity-visuals';
	import { resolveCharacterModel } from './character-registry';
	import BuildingMesh from './meshes/BuildingMesh.svelte';
	import CreatureMesh from './meshes/CreatureMesh.svelte';
	import HumanoidMesh from './meshes/HumanoidMesh.svelte';
	import WorldItemMesh from './meshes/WorldItemMesh.svelte';
	import type { EntitySnapshot } from './types';

	interface Props {
		entity: EntitySnapshot;
		isLocalPlayer: boolean;
		inRange?: boolean;
		isPrimaryTarget?: boolean;
		isPendingTarget?: boolean;
		isAttackTarget?: boolean;
		lastHit?: { damage: number; seq: number };
		lastAttack?: { seq: number };
		apiBaseUrl?: string;
		interactive?: boolean;
		hideAuthoredShells?: boolean;
		onInteract?: () => void;
		onHoverChange?: (hovering: boolean) => void;
	}

	let {
		entity,
		isLocalPlayer,
		inRange = false,
		isPrimaryTarget = false,
		isPendingTarget = false,
		isAttackTarget = false,
		lastHit,
		lastAttack,
		apiBaseUrl,
		interactive = false,
		hideAuthoredShells = false,
		onInteract = () => {},
		onHoverChange
	}: Props = $props();

	let group: THREE.Group | undefined = $state();
	let doorPivot: THREE.Group | undefined = $state();
	let creatureGroup: THREE.Group | undefined = $state();
	let initialized = false;
	let doorInitialized = false;
	let deadElapsed = 0;
	let isSinking = $state(false);
	let moveSpeed = 0;
	const prevPos = new THREE.Vector3();
	const getMoveSpeed = () => moveSpeed;

	const CORPSE_REST_SECONDS = 5;
	const CORPSE_SINK_SECONDS = 2;

	const targetPos = new THREE.Vector3();
	const targetQuat = new THREE.Quaternion();
	let targetDoorAngle = $derived(entity.door?.is_open ? -Math.PI * 0.47 : 0);
	let meta = $derived(getEntityVisualMeta(entity, isLocalPlayer));
	let characterModel = $derived(resolveCharacterModel(entity, isLocalPlayer, apiBaseUrl));
	let hideShell = $derived(shouldHideProceduralShell(entity, meta, hideAuthoredShells));
	let showNameplate = $derived(
		meta.showBaseNameplate && !(entity.kind === 'creature' && isSinking)
	);

	$effect(() => {
		targetPos.set(entity.position.x, entity.position.y, entity.position.z);
		targetQuat.set(entity.rotation.x, entity.rotation.y, entity.rotation.z, entity.rotation.w);
		if (group && !initialized) {
			group.position.copy(targetPos);
			group.quaternion.copy(targetQuat);
			prevPos.copy(targetPos);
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
				prevPos.copy(targetPos);
				initialized = true;
			} else {
				const alpha = 1 - Math.exp(-15 * delta);
				prevPos.copy(group.position);
				group.position.lerp(targetPos, alpha);
				group.quaternion.slerp(targetQuat, alpha);
				if (delta > 1e-4) {
					const instSpeed =
						Math.hypot(group.position.x - prevPos.x, group.position.z - prevPos.z) / delta;
					const smooth = 1 - Math.exp(-10 * delta);
					const nextSpeed = moveSpeed + (instSpeed - moveSpeed) * smooth;
					moveSpeed = nextSpeed < 0.05 ? 0 : nextSpeed;
				}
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

		if (entity.kind === 'creature' && meta.isEntityDead) {
			deadElapsed += delta;
			const sinkProgress =
				deadElapsed > CORPSE_REST_SECONDS
					? Math.min(1, (deadElapsed - CORPSE_REST_SECONDS) / CORPSE_SINK_SECONDS)
					: 0;
			if (creatureGroup) {
				creatureGroup.position.y = meta.baseDeadY - sinkProgress * meta.sinkDepth;
			}
			if (sinkProgress > 0 && !isSinking) {
				isSinking = true;
			}
		} else {
			deadElapsed = 0;
			if (isSinking) {
				isSinking = false;
			}
			if (creatureGroup) {
				creatureGroup.position.y = 0;
			}
		}
	});
</script>

{#snippet meshes()}
	{#if (entity.kind === 'player' || entity.kind === 'npc') && characterModel}
		<HumanoidMesh
			entityId={entity.id}
			assetUrl={characterModel.assetUrl}
			animationsUrl={characterModel.animationsUrl}
			defaultIdleClip={characterModel.defaultIdleClip}
			useSwordCombat={characterModel.useSwordCombat}
			isDead={meta.isEntityDead}
			{getMoveSpeed}
			{lastHit}
			{lastAttack}
			fallbackBodyColor={meta.bodyColor}
			fallbackHeadColor={meta.headColor}
		/>
	{:else if entity.kind === 'creature'}
		<CreatureMesh variant={meta.creatureVariant} isDead={meta.isEntityDead} bind:creatureGroup />
	{:else if entity.kind === 'item' || meta.isLootBag}
		<WorldItemMesh variant={meta.isLootBag ? 'loot_bag' : 'item'} />
	{:else if !hideShell}
		<BuildingMesh {entity} {meta} bind:doorPivot />
	{/if}
{/snippet}

<T.Group name={entity.id} bind:ref={group}>
	{#if showNameplate}
		<CharacterNameplate
			name={entity.name}
			health={entity.health}
			{isLocalPlayer}
			positionY={meta.nameplateY}
		/>
	{/if}
	<TargetEntity
		activeTarget={isAttackTarget}
		isDead={meta.isEntityDead}
		{lastHit}
		hitY={meta.hitY}
	/>
	{#if entity.interactable && !meta.isEntityDead}
		<Interactable
			range={entity.interactable.range}
			collider={meta.clickCollider}
			{inRange}
			{isPrimaryTarget}
			{isPendingTarget}
			{interactive}
			isAttackable={meta.isAttackable}
			{onInteract}
			{onHoverChange}
		>
			{@render meshes()}
		</Interactable>
	{:else}
		{@render meshes()}
	{/if}
</T.Group>
