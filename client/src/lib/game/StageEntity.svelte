<script lang="ts">
	import { T, useTask } from '@threlte/core';
	import * as THREE from 'three';
	import CharacterNameplate from './CharacterNameplate.svelte';
	import Interactable from './Interactable.svelte';
	import TargetEntity from './TargetEntity.svelte';
	import type { EntitySnapshot, ResourceSnapshot } from './types';

	interface Props {
		entity: EntitySnapshot;
		isLocalPlayer: boolean;
		stamina?: ResourceSnapshot;
		inRange?: boolean;
		isPrimaryTarget?: boolean;
		isPendingTarget?: boolean;
		isAttackTarget?: boolean;
		lastHit?: { damage: number; seq: number };
		interactive?: boolean;
		onInteract?: () => void;
		onHoverChange?: (hovering: boolean) => void;
	}

	let {
		entity,
		isLocalPlayer,
		stamina,
		inRange = false,
		isPrimaryTarget = false,
		isPendingTarget = false,
		isAttackTarget = false,
		lastHit,
		interactive = false,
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

	const CORPSE_REST_SECONDS = 5;
	const CORPSE_SINK_SECONDS = 2;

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

		if (entity.kind === 'creature' && isEntityDead) {
			deadElapsed += delta;
			const baseDeadY = isRat ? 0.14 : isWolf ? 0.28 : 0.22;
			const sinkDepth = isRat ? 0.55 : isWolf ? 0.95 : 0.75;
			const sinkProgress =
				deadElapsed > CORPSE_REST_SECONDS
					? Math.min(1, (deadElapsed - CORPSE_REST_SECONDS) / CORPSE_SINK_SECONDS)
					: 0;
			if (creatureGroup) {
				creatureGroup.position.y = baseDeadY - sinkProgress * sinkDepth;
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

	let isOutfitter = $derived(
		entity.archetype_id === '/structures/buildings/outfitter/outfitter_building'
	);
	let isLootBag = $derived(entity.archetype_id === '/objects/containers/loot_bag');
	let isMerchant = $derived(entity.archetype_id === '/characters/humanoids/merchants/shopkeeper');
	let bodyColor = $derived(
		entity.kind === 'player'
			? isLocalPlayer
				? '#4f46e5'
				: '#059669'
			: isMerchant
				? '#0f766e'
				: '#d97706'
	);
	let headColor = $derived(
		entity.kind === 'player'
			? isLocalPlayer
				? '#818cf8'
				: '#34d399'
			: isMerchant
				? '#5eead4'
				: '#fbbf24'
	);
	let isEntityDead = $derived(Boolean(entity.health && entity.health.current <= 0));
	let showNameplate = $derived(
		(entity.kind === 'player' ||
			entity.kind === 'npc' ||
			entity.kind === 'creature' ||
			isLootBag ||
			(entity.kind === 'item' && Boolean(entity.interactable)) ||
			Boolean(entity.health && entity.interactable?.action === 'target.attack')) &&
			!(entity.kind === 'creature' && isSinking)
	);
	let isAttackable = $derived(entity.interactable?.action === 'target.attack');
	let isRat = $derived(entity.archetype_id === '/creatures/wildlife/rat');
	let isWolf = $derived(entity.archetype_id === '/creatures/wildlife/wolf');
	let nameplateY = $derived(
		isLootBag
			? 1.35
			: entity.kind === 'item'
				? 1.15
				: isRat
					? 1.45
					: isWolf
						? 2.1
						: entity.kind === 'creature'
							? 1.85
							: 2.9
	);
	let promptY = $derived(
		isLootBag
			? 0.95
			: entity.kind === 'item'
				? 0.75
				: isRat
					? 0.85
					: isWolf
						? 1.35
						: entity.kind === 'creature'
							? 1.05
							: showNameplate
								? 1.7
								: 2.7
	);
	let hitY = $derived(isRat ? 1.15 : isWolf ? 1.65 : entity.kind === 'creature' ? 1.4 : 2.2);
	let creatureColor = $derived(isEntityDead ? '#6b645c' : '#d6c7b2');
	let creatureAccentColor = $derived(isEntityDead ? '#524c46' : '#a8957e');
	let ratBodyColor = $derived(isEntityDead ? '#4b4642' : '#57534e');
	let ratAccentColor = $derived(isEntityDead ? '#3f3a36' : '#78716c');
	let ratTailColor = $derived(isEntityDead ? '#6b5e5a' : '#d6a3a3');
	let wolfBodyColor = $derived(isEntityDead ? '#474a4f' : '#525b66');
	let wolfRuffColor = $derived(isEntityDead ? '#595d63' : '#707a87');
	let wolfDarkColor = $derived(isEntityDead ? '#3a3d42' : '#3f4752');
	let wolfBellyColor = $derived(isEntityDead ? '#64686e' : '#94a3b8');
	let wolfEyeColor = $derived(isEntityDead ? '#475569' : '#f59e0b');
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
		{#if isRat}
			<T.Group bind:ref={creatureGroup} rotation.z={isEntityDead ? Math.PI / 2 : 0}>
				<!-- Rat body + snout + nose + round ears + long tail (+Z forward) -->
				<T.Mesh position={[0, 0.14, -0.02]} castShadow receiveShadow>
					<T.BoxGeometry args={[0.36, 0.24, 0.56]} />
					<T.MeshStandardMaterial color={ratBodyColor} roughness={0.75} />
				</T.Mesh>
				<T.Mesh position={[0, 0.18, 0.34]} castShadow receiveShadow>
					<T.BoxGeometry args={[0.24, 0.18, 0.28]} />
					<T.MeshStandardMaterial color={ratBodyColor} roughness={0.7} />
				</T.Mesh>
				<T.Mesh position={[0, 0.16, 0.5]}>
					<T.BoxGeometry args={[0.08, 0.07, 0.08]} />
					<T.MeshStandardMaterial color={ratTailColor} roughness={0.6} />
				</T.Mesh>
				<T.Mesh position={[-0.1, 0.29, 0.24]} castShadow>
					<T.BoxGeometry args={[0.09, 0.1, 0.06]} />
					<T.MeshStandardMaterial color={ratAccentColor} roughness={0.75} />
				</T.Mesh>
				<T.Mesh position={[0.1, 0.29, 0.24]} castShadow>
					<T.BoxGeometry args={[0.09, 0.1, 0.06]} />
					<T.MeshStandardMaterial color={ratAccentColor} roughness={0.75} />
				</T.Mesh>
				<T.Mesh position={[0, 0.1, -0.54]}>
					<T.BoxGeometry args={[0.05, 0.05, 0.55]} />
					<T.MeshStandardMaterial color={ratTailColor} roughness={0.65} />
				</T.Mesh>
			</T.Group>
		{:else if isWolf}
			<T.Group bind:ref={creatureGroup} rotation.z={isEntityDead ? Math.PI / 2 : 0}>
				<!-- Wolf: 4 legs, lean torso, chest ruff, underbelly, head, snout, nose, eyes, ears, angled tail (+Z forward) -->
				<T.Mesh position={[-0.18, 0.22, 0.34]} castShadow receiveShadow>
					<T.BoxGeometry args={[0.13, 0.44, 0.14]} />
					<T.MeshStandardMaterial color={wolfDarkColor} roughness={0.8} />
				</T.Mesh>
				<T.Mesh position={[0.18, 0.22, 0.34]} castShadow receiveShadow>
					<T.BoxGeometry args={[0.13, 0.44, 0.14]} />
					<T.MeshStandardMaterial color={wolfDarkColor} roughness={0.8} />
				</T.Mesh>
				<T.Mesh position={[-0.18, 0.22, -0.34]} castShadow receiveShadow>
					<T.BoxGeometry args={[0.13, 0.44, 0.14]} />
					<T.MeshStandardMaterial color={wolfDarkColor} roughness={0.8} />
				</T.Mesh>
				<T.Mesh position={[0.18, 0.22, -0.34]} castShadow receiveShadow>
					<T.BoxGeometry args={[0.13, 0.44, 0.14]} />
					<T.MeshStandardMaterial color={wolfDarkColor} roughness={0.8} />
				</T.Mesh>
				<T.Mesh position={[0, 0.56, -0.04]} castShadow receiveShadow>
					<T.BoxGeometry args={[0.5, 0.42, 0.96]} />
					<T.MeshStandardMaterial color={wolfBodyColor} roughness={0.75} />
				</T.Mesh>
				<T.Mesh position={[0, 0.6, 0.34]} castShadow receiveShadow>
					<T.BoxGeometry args={[0.56, 0.46, 0.34]} />
					<T.MeshStandardMaterial color={wolfRuffColor} roughness={0.8} />
				</T.Mesh>
				<T.Mesh position={[0, 0.37, -0.02]} receiveShadow>
					<T.BoxGeometry args={[0.38, 0.08, 0.82]} />
					<T.MeshStandardMaterial color={wolfBellyColor} roughness={0.85} />
				</T.Mesh>
				<T.Mesh position={[0, 0.8, 0.62]} castShadow receiveShadow>
					<T.BoxGeometry args={[0.4, 0.36, 0.42]} />
					<T.MeshStandardMaterial color={wolfBodyColor} roughness={0.7} />
				</T.Mesh>
				<T.Mesh position={[0, 0.74, 0.94]} castShadow receiveShadow>
					<T.BoxGeometry args={[0.22, 0.18, 0.3]} />
					<T.MeshStandardMaterial color={wolfRuffColor} roughness={0.7} />
				</T.Mesh>
				<T.Mesh position={[0, 0.78, 1.1]}>
					<T.BoxGeometry args={[0.1, 0.08, 0.08]} />
					<T.MeshStandardMaterial color="#1e293b" roughness={0.45} />
				</T.Mesh>
				<T.Mesh position={[-0.13, 0.85, 0.83]}>
					<T.BoxGeometry args={[0.06, 0.06, 0.04]} />
					<T.MeshStandardMaterial color={wolfEyeColor} roughness={0.3} />
				</T.Mesh>
				<T.Mesh position={[0.13, 0.85, 0.83]}>
					<T.BoxGeometry args={[0.06, 0.06, 0.04]} />
					<T.MeshStandardMaterial color={wolfEyeColor} roughness={0.3} />
				</T.Mesh>
				<T.Mesh position={[-0.13, 1.04, 0.56]} castShadow>
					<T.BoxGeometry args={[0.1, 0.18, 0.09]} />
					<T.MeshStandardMaterial color={wolfDarkColor} roughness={0.75} />
				</T.Mesh>
				<T.Mesh position={[0.13, 1.04, 0.56]} castShadow>
					<T.BoxGeometry args={[0.1, 0.18, 0.09]} />
					<T.MeshStandardMaterial color={wolfDarkColor} roughness={0.75} />
				</T.Mesh>
				<T.Mesh position={[0, 0.6, -0.68]} rotation.x={-0.45} castShadow>
					<T.BoxGeometry args={[0.16, 0.16, 0.52]} />
					<T.MeshStandardMaterial color={wolfDarkColor} roughness={0.8} />
				</T.Mesh>
				<T.Mesh position={[0, 0.5, -0.92]} rotation.x={-0.45} castShadow>
					<T.BoxGeometry args={[0.13, 0.13, 0.18]} />
					<T.MeshStandardMaterial color={wolfBellyColor} roughness={0.85} />
				</T.Mesh>
			</T.Group>
		{:else}
			<T.Group bind:ref={creatureGroup} rotation.z={isEntityDead ? Math.PI / 2 : 0}>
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
		{/if}
	{:else if entity.kind === 'item'}
		<T.Group>
			<!-- Compact leather ground satchel/bundle with warm gold clasp -->
			<T.Mesh position.y={0.14} castShadow receiveShadow>
				<T.BoxGeometry args={[0.42, 0.28, 0.3]} />
				<T.MeshStandardMaterial color="#784421" roughness={0.85} />
			</T.Mesh>
			<T.Mesh position={[0, 0.24, 0.12]} castShadow receiveShadow>
				<T.BoxGeometry args={[0.14, 0.08, 0.08]} />
				<T.MeshStandardMaterial color="#d4a74a" roughness={0.45} metalness={0.5} />
			</T.Mesh>
		</T.Group>
	{:else if entity.kind === 'location'}
		<T.Mesh position.y={1.8} castShadow receiveShadow>
			<T.BoxGeometry args={[6, 3.6, 6]} />
			<T.MeshStandardMaterial color="#78716c" roughness={0.85} />
		</T.Mesh>
		<T.Mesh position.y={4.0} castShadow>
			<T.BoxGeometry args={[6.6, 0.8, 6.6]} />
			<T.MeshStandardMaterial color={isOutfitter ? '#1e3a5f' : '#991b1b'} roughness={0.8} />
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
	{:else if entity.archetype_id === '/props/inn/wooden_crate'}
		<!-- Wooden crate: recessed plank core + outer timber frame + lid slats + diagonal braces -->
		<T.Mesh position={[0, 0.52, 0]} castShadow receiveShadow>
			<T.BoxGeometry args={[0.92, 0.9, 0.92]} />
			<T.MeshStandardMaterial color="#a16207" roughness={0.85} />
		</T.Mesh>
		<!-- Bottom frame rails -->
		<T.Mesh position={[0, 0.06, -0.47]} castShadow receiveShadow>
			<T.BoxGeometry args={[1.06, 0.12, 0.12]} />
			<T.MeshStandardMaterial color="#713f12" roughness={0.8} />
		</T.Mesh>
		<T.Mesh position={[0, 0.06, 0.47]} castShadow receiveShadow>
			<T.BoxGeometry args={[1.06, 0.12, 0.12]} />
			<T.MeshStandardMaterial color="#713f12" roughness={0.8} />
		</T.Mesh>
		<T.Mesh position={[-0.47, 0.06, 0]} castShadow receiveShadow>
			<T.BoxGeometry args={[0.12, 0.12, 0.82]} />
			<T.MeshStandardMaterial color="#713f12" roughness={0.8} />
		</T.Mesh>
		<T.Mesh position={[0.47, 0.06, 0]} castShadow receiveShadow>
			<T.BoxGeometry args={[0.12, 0.12, 0.82]} />
			<T.MeshStandardMaterial color="#713f12" roughness={0.8} />
		</T.Mesh>
		<!-- Top frame rails -->
		<T.Mesh position={[0, 0.98, -0.47]} castShadow receiveShadow>
			<T.BoxGeometry args={[1.06, 0.12, 0.12]} />
			<T.MeshStandardMaterial color="#713f12" roughness={0.8} />
		</T.Mesh>
		<T.Mesh position={[0, 0.98, 0.47]} castShadow receiveShadow>
			<T.BoxGeometry args={[1.06, 0.12, 0.12]} />
			<T.MeshStandardMaterial color="#713f12" roughness={0.8} />
		</T.Mesh>
		<T.Mesh position={[-0.47, 0.98, 0]} castShadow receiveShadow>
			<T.BoxGeometry args={[0.12, 0.12, 0.82]} />
			<T.MeshStandardMaterial color="#713f12" roughness={0.8} />
		</T.Mesh>
		<T.Mesh position={[0.47, 0.98, 0]} castShadow receiveShadow>
			<T.BoxGeometry args={[0.12, 0.12, 0.82]} />
			<T.MeshStandardMaterial color="#713f12" roughness={0.8} />
		</T.Mesh>
		<!-- Corner posts -->
		<T.Mesh position={[-0.47, 0.52, -0.47]} castShadow receiveShadow>
			<T.BoxGeometry args={[0.12, 0.8, 0.12]} />
			<T.MeshStandardMaterial color="#713f12" roughness={0.8} />
		</T.Mesh>
		<T.Mesh position={[0.47, 0.52, -0.47]} castShadow receiveShadow>
			<T.BoxGeometry args={[0.12, 0.8, 0.12]} />
			<T.MeshStandardMaterial color="#713f12" roughness={0.8} />
		</T.Mesh>
		<T.Mesh position={[-0.47, 0.52, 0.47]} castShadow receiveShadow>
			<T.BoxGeometry args={[0.12, 0.8, 0.12]} />
			<T.MeshStandardMaterial color="#713f12" roughness={0.8} />
		</T.Mesh>
		<T.Mesh position={[0.47, 0.52, 0.47]} castShadow receiveShadow>
			<T.BoxGeometry args={[0.12, 0.8, 0.12]} />
			<T.MeshStandardMaterial color="#713f12" roughness={0.8} />
		</T.Mesh>
		<!-- Top lid slats -->
		<T.Mesh position={[0, 0.99, -0.27]} castShadow receiveShadow>
			<T.BoxGeometry args={[0.82, 0.04, 0.23]} />
			<T.MeshStandardMaterial color="#b47619" roughness={0.82} />
		</T.Mesh>
		<T.Mesh position={[0, 0.99, 0]} castShadow receiveShadow>
			<T.BoxGeometry args={[0.82, 0.04, 0.23]} />
			<T.MeshStandardMaterial color="#b47619" roughness={0.82} />
		</T.Mesh>
		<T.Mesh position={[0, 0.99, 0.27]} castShadow receiveShadow>
			<T.BoxGeometry args={[0.82, 0.04, 0.23]} />
			<T.MeshStandardMaterial color="#b47619" roughness={0.82} />
		</T.Mesh>
		<!-- Diagonal cross-braces -->
		<T.Mesh position={[0, 0.52, 0.48]} rotation.z={Math.PI / 4} castShadow receiveShadow>
			<T.BoxGeometry args={[0.95, 0.1, 0.04]} />
			<T.MeshStandardMaterial color="#854d0e" roughness={0.82} />
		</T.Mesh>
		<T.Mesh position={[0, 0.52, -0.48]} rotation.z={Math.PI / 4} castShadow receiveShadow>
			<T.BoxGeometry args={[0.95, 0.1, 0.04]} />
			<T.MeshStandardMaterial color="#854d0e" roughness={0.82} />
		</T.Mesh>
		<T.Mesh position={[0.48, 0.52, 0]} rotation.x={Math.PI / 4} castShadow receiveShadow>
			<T.BoxGeometry args={[0.04, 0.1, 0.95]} />
			<T.MeshStandardMaterial color="#854d0e" roughness={0.82} />
		</T.Mesh>
		<T.Mesh position={[-0.48, 0.52, 0]} rotation.x={Math.PI / 4} castShadow receiveShadow>
			<T.BoxGeometry args={[0.04, 0.1, 0.95]} />
			<T.MeshStandardMaterial color="#854d0e" roughness={0.82} />
		</T.Mesh>
	{:else if entity.archetype_id === '/props/inn/provision_barrel'}
		<!-- Provision barrel: tapered wood cylinder + top lid + iron hoops -->
		<T.Mesh position={[0, 0.525, 0]} castShadow receiveShadow>
			<T.CylinderGeometry args={[0.42, 0.38, 1.05, 14]} />
			<T.MeshStandardMaterial color="#854d0e" roughness={0.8} />
		</T.Mesh>
		<T.Mesh position={[0, 1.04, 0]}>
			<T.CylinderGeometry args={[0.35, 0.35, 0.04, 14]} />
			<T.MeshStandardMaterial color="#5c2e0e" roughness={0.85} />
		</T.Mesh>
		<T.Mesh position={[0, 0.78, 0]}>
			<T.CylinderGeometry args={[0.435, 0.43, 0.08, 14]} />
			<T.MeshStandardMaterial color="#334155" metalness={0.5} roughness={0.45} />
		</T.Mesh>
		<T.Mesh position={[0, 0.26, 0]}>
			<T.CylinderGeometry args={[0.415, 0.41, 0.08, 14]} />
			<T.MeshStandardMaterial color="#334155" metalness={0.5} roughness={0.45} />
		</T.Mesh>
	{:else if entity.archetype_id === '/props/inn/grain_sack'}
		<!-- Grain sack: plump burlap body + rope tie neck + flared gathered top -->
		<T.Mesh position={[0, 0.36, 0]} scale={[1.05, 0.78, 0.95]} castShadow receiveShadow>
			<T.SphereGeometry args={[0.48, 14, 10]} />
			<T.MeshStandardMaterial color="#c2a278" roughness={0.95} />
		</T.Mesh>
		<T.Mesh position={[0, 0.72, 0]}>
			<T.CylinderGeometry args={[0.14, 0.18, 0.08, 10]} />
			<T.MeshStandardMaterial color="#78350f" roughness={0.9} />
		</T.Mesh>
		<T.Mesh position={[0, 0.83, 0]} castShadow>
			<T.CylinderGeometry args={[0.24, 0.13, 0.16, 10]} />
			<T.MeshStandardMaterial color="#d4b88c" roughness={0.95} />
		</T.Mesh>
	{:else if isLootBag}
		<!-- Tied leather loot bag: warm ground glint, grounded base, plump saddle-leather pouch with crossed straps, gleaming gold drawstring & dangling cords, flared gathered top -->
		<T.Group>
			<T.Mesh position={[0, 0.02, 0]} rotation.x={-Math.PI / 2}>
				<T.RingGeometry args={[0.34, 0.46, 24]} />
				<T.MeshBasicMaterial color="#f59e0b" transparent opacity={0.38} side={THREE.DoubleSide} />
			</T.Mesh>
			<T.Mesh position={[0, 0.07, 0]} castShadow receiveShadow>
				<T.CylinderGeometry args={[0.34, 0.36, 0.14, 14]} />
				<T.MeshStandardMaterial color="#4a2511" roughness={0.9} />
			</T.Mesh>
			<T.Mesh position={[0, 0.28, 0]} scale={[1.08, 0.86, 0.96]} castShadow receiveShadow>
				<T.SphereGeometry args={[0.36, 14, 10]} />
				<T.MeshStandardMaterial color="#783f1d" roughness={0.82} />
			</T.Mesh>
			<T.Mesh position={[0, 0.27, 0]} scale={[1.1, 0.88, 0.26]} castShadow>
				<T.SphereGeometry args={[0.365, 12, 8]} />
				<T.MeshStandardMaterial color="#592c12" roughness={0.86} />
			</T.Mesh>
			<T.Mesh position={[0, 0.27, 0]} scale={[0.26, 0.88, 0.98]} castShadow>
				<T.SphereGeometry args={[0.365, 12, 8]} />
				<T.MeshStandardMaterial color="#592c12" roughness={0.86} />
			</T.Mesh>
			<T.Mesh position={[0, 0.54, 0]} castShadow>
				<T.CylinderGeometry args={[0.13, 0.16, 0.08, 12]} />
				<T.MeshStandardMaterial
					color="#eab308"
					emissive="#854d0e"
					emissiveIntensity={0.25}
					metalness={0.6}
					roughness={0.35}
				/>
			</T.Mesh>
			<T.Mesh position={[0, 0.54, 0.15]} castShadow>
				<T.BoxGeometry args={[0.09, 0.08, 0.08]} />
				<T.MeshStandardMaterial color="#facc15" metalness={0.55} roughness={0.35} />
			</T.Mesh>
			<T.Mesh position={[-0.06, 0.43, 0.2]} rotation.z={0.28} rotation.x={-0.35}>
				<T.CylinderGeometry args={[0.022, 0.022, 0.2, 6]} />
				<T.MeshStandardMaterial color="#d97706" metalness={0.45} roughness={0.45} />
			</T.Mesh>
			<T.Mesh position={[0.06, 0.43, 0.2]} rotation.z={-0.28} rotation.x={-0.35}>
				<T.CylinderGeometry args={[0.022, 0.022, 0.2, 6]} />
				<T.MeshStandardMaterial color="#d97706" metalness={0.45} roughness={0.45} />
			</T.Mesh>
			<T.Mesh position={[0, 0.65, 0]} castShadow>
				<T.CylinderGeometry args={[0.24, 0.12, 0.16, 12]} />
				<T.MeshStandardMaterial color="#9a5628" roughness={0.85} />
			</T.Mesh>
			<T.Mesh position={[0, 0.725, 0]}>
				<T.CylinderGeometry args={[0.18, 0.14, 0.02, 12]} />
				<T.MeshStandardMaterial color="#2e1508" roughness={0.95} />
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
			{stamina}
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
			{isPendingTarget}
			{interactive}
			{isAttackable}
			hidePrompt={isAttackTarget}
			{promptY}
			{onInteract}
			{onHoverChange}
		>
			{@render meshes()}
		</Interactable>
	{:else}
		{@render meshes()}
	{/if}
</T.Group>
