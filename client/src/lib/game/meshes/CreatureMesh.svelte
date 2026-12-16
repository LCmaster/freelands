<script lang="ts">
	import { T } from '@threlte/core';
	import type * as THREE from 'three';
	import type { CreatureVariant } from '../entity-visuals';

	interface Props {
		variant: CreatureVariant;
		isDead: boolean;
		creatureGroup?: THREE.Group;
	}

	let { variant, isDead, creatureGroup = $bindable() }: Props = $props();

	let creatureColor = $derived(isDead ? '#6b645c' : '#d6c7b2');
	let creatureAccentColor = $derived(isDead ? '#524c46' : '#a8957e');
	let ratBodyColor = $derived(isDead ? '#4b4642' : '#57534e');
	let ratAccentColor = $derived(isDead ? '#3f3a36' : '#78716c');
	let ratTailColor = $derived(isDead ? '#6b5e5a' : '#d6a3a3');
	let wolfBodyColor = $derived(isDead ? '#474a4f' : '#525b66');
	let wolfRuffColor = $derived(isDead ? '#595d63' : '#707a87');
	let wolfDarkColor = $derived(isDead ? '#3a3d42' : '#3f4752');
	let wolfBellyColor = $derived(isDead ? '#64686e' : '#94a3b8');
	let wolfEyeColor = $derived(isDead ? '#475569' : '#f59e0b');
</script>

{#if variant === 'rat'}
	<T.Group bind:ref={creatureGroup} rotation.z={isDead ? Math.PI / 2 : 0}>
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
{:else if variant === 'wolf'}
	<T.Group bind:ref={creatureGroup} rotation.z={isDead ? Math.PI / 2 : 0}>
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
	<T.Group bind:ref={creatureGroup} rotation.z={isDead ? Math.PI / 2 : 0}>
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
