<script lang="ts">
	import { T } from '@threlte/core';
	import type * as THREE from 'three';
	import type { EntityVisualMeta } from '../entity-visuals';
	import type { EntitySnapshot } from '../types';

	interface Props {
		entity: EntitySnapshot;
		meta: EntityVisualMeta;
		doorPivot?: THREE.Group;
	}

	let { entity, meta, doorPivot = $bindable() }: Props = $props();
</script>

{#if entity.kind === 'location'}
	<T.Mesh position.y={1.8} castShadow receiveShadow>
		<T.BoxGeometry args={[6, 3.6, 6]} />
		<T.MeshStandardMaterial color="#78716c" roughness={0.85} />
	</T.Mesh>
	<T.Mesh position.y={4.0} castShadow>
		<T.BoxGeometry args={[6.6, 0.8, 6.6]} />
		<T.MeshStandardMaterial color={meta.isOutfitter ? '#1e3a5f' : '#991b1b'} roughness={0.8} />
	</T.Mesh>
{:else if meta.isFountain}
	<T.Mesh position.y={0.3} castShadow receiveShadow>
		<T.BoxGeometry args={[3.2, 0.6, 3.2]} />
		<T.MeshStandardMaterial color="#94a3b8" roughness={0.8} />
	</T.Mesh>
	<T.Mesh position.y={0.65}>
		<T.BoxGeometry args={[2.4, 0.3, 2.4]} />
		<T.MeshStandardMaterial color="#38bdf8" roughness={0.25} />
	</T.Mesh>
{:else if meta.isDoor}
	<T.Group position={[-0.7, 0, 0]} bind:ref={doorPivot}>
		<T.Mesh position={[0.7, 1.1, 0]} castShadow>
			<T.BoxGeometry args={[1.4, 2.2, 0.3]} />
			<T.MeshStandardMaterial color="#713f12" roughness={0.75} />
		</T.Mesh>
	</T.Group>
{:else if meta.isWoodenCrate}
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
{:else if meta.isProvisionBarrel}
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
{:else if meta.isGrainSack}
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
{:else}
	<T.Mesh position.y={0.6} castShadow>
		<T.BoxGeometry args={[1.2, 1.2, 1.2]} />
		<T.MeshStandardMaterial color="#64748b" roughness={0.7} />
	</T.Mesh>
{/if}
