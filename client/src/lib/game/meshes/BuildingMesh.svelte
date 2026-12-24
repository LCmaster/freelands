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
	{#if meta.isContemplationHall}
		<!-- Hall of Contemplation exterior: aged stone hall + domed brass-trimmed observatory roof -->
		<T.Mesh position.y={1.9} castShadow receiveShadow>
			<T.BoxGeometry args={[6, 3.8, 6]} />
			<T.MeshStandardMaterial color="#6b6560" roughness={0.85} />
		</T.Mesh>
		<!-- Upper parapet trim -->
		<T.Mesh position.y={3.95} castShadow>
			<T.BoxGeometry args={[6.5, 0.35, 6.5]} />
			<T.MeshStandardMaterial color="#272d47" roughness={0.78} />
		</T.Mesh>
		<!-- Brass cornice ring -->
		<T.Mesh position.y={4.15}>
			<T.CylinderGeometry args={[2.55, 2.65, 0.14, 24]} />
			<T.MeshStandardMaterial color="#c49a45" metalness={0.72} roughness={0.32} />
		</T.Mesh>
		<!-- Observatory dome -->
		<T.Mesh position.y={4.2} castShadow>
			<T.SphereGeometry args={[2.4, 24, 14, 0, Math.PI * 2, 0, Math.PI / 2]} />
			<T.MeshStandardMaterial color="#1f2947" roughness={0.65} metalness={0.18} />
		</T.Mesh>
		<!-- Meridian brass ribs -->
		<T.Mesh position.y={4.2} rotation.y={0}>
			<T.TorusGeometry args={[2.42, 0.06, 8, 24, Math.PI]} />
			<T.MeshStandardMaterial color="#d4a84f" metalness={0.78} roughness={0.28} />
		</T.Mesh>
		<T.Mesh position.y={4.2} rotation.y={Math.PI / 2}>
			<T.TorusGeometry args={[2.42, 0.06, 8, 24, Math.PI]} />
			<T.MeshStandardMaterial color="#d4a84f" metalness={0.78} roughness={0.28} />
		</T.Mesh>
		<!-- Finial spire -->
		<T.Mesh position.y={6.85} castShadow>
			<T.CylinderGeometry args={[0.04, 0.14, 0.75, 10]} />
			<T.MeshStandardMaterial color="#d4a84f" metalness={0.8} roughness={0.25} />
		</T.Mesh>
		<T.Mesh position.y={7.25}>
			<T.SphereGeometry args={[0.14, 12, 10]} />
			<T.MeshStandardMaterial color="#f2c86b" metalness={0.85} roughness={0.2} />
		</T.Mesh>
	{:else}
		<T.Mesh position.y={1.8} castShadow receiveShadow>
			<T.BoxGeometry args={[6, 3.6, 6]} />
			<T.MeshStandardMaterial color="#78716c" roughness={0.85} />
		</T.Mesh>
		<T.Mesh position.y={4.0} castShadow>
			<T.BoxGeometry args={[6.6, 0.8, 6.6]} />
			<T.MeshStandardMaterial color={meta.isOutfitter ? '#1e3a5f' : '#991b1b'} roughness={0.8} />
		</T.Mesh>
	{/if}
{:else if meta.isAstrolabeTable}
	<!-- Engraved golden floor ring marking the 4.5-unit contemplation zone -->
	<T.Mesh position.y={0.03} rotation.x={-Math.PI / 2} receiveShadow>
		<T.RingGeometry args={[4.35, 4.52, 48]} />
		<T.MeshStandardMaterial
			color="#e6b95c"
			emissive="#8a621c"
			emissiveIntensity={0.45}
			transparent
			opacity={0.42}
			roughness={0.4}
		/>
	</T.Mesh>
	<!-- Inner decorative floor ring -->
	<T.Mesh position.y={0.025} rotation.x={-Math.PI / 2}>
		<T.RingGeometry args={[1.65, 1.76, 32]} />
		<T.MeshStandardMaterial color="#b88d3a" transparent opacity={0.35} roughness={0.5} />
	</T.Mesh>
	<!-- Octagonal dark-stone dais & pedestal -->
	<T.Mesh position.y={0.14} castShadow receiveShadow>
		<T.CylinderGeometry args={[1.38, 1.5, 0.28, 8]} />
		<T.MeshStandardMaterial color="#44403c" roughness={0.82} />
	</T.Mesh>
	<T.Mesh position.y={0.68} castShadow receiveShadow>
		<T.CylinderGeometry args={[0.72, 0.92, 0.82, 8]} />
		<T.MeshStandardMaterial color="#3b2f24" roughness={0.78} />
	</T.Mesh>
	<!-- Tabletop disc with brass rim -->
	<T.Mesh position.y={1.14} castShadow receiveShadow>
		<T.CylinderGeometry args={[1.18, 1.08, 0.14, 16]} />
		<T.MeshStandardMaterial color="#271e16" roughness={0.72} />
	</T.Mesh>
	<T.Mesh position.y={1.15}>
		<T.CylinderGeometry args={[1.22, 1.22, 0.08, 24, 1, true]} />
		<T.MeshStandardMaterial color="#c99b3f" metalness={0.78} roughness={0.28} />
	</T.Mesh>
	<!-- Concentric brass astrolabe rings & glowing core orb -->
	<T.Group position.y={1.82}>
		<T.Mesh rotation.x={Math.PI / 2}>
			<T.TorusGeometry args={[0.76, 0.045, 10, 32]} />
			<T.MeshStandardMaterial color="#d4a84f" metalness={0.82} roughness={0.24} />
		</T.Mesh>
		<T.Mesh rotation={[0.6, 0.35, 0]}>
			<T.TorusGeometry args={[0.62, 0.04, 10, 28]} />
			<T.MeshStandardMaterial color="#e0bc6c" metalness={0.82} roughness={0.22} />
		</T.Mesh>
		<T.Mesh rotation={[-0.45, 0.9, 0.4]}>
			<T.TorusGeometry args={[0.46, 0.035, 10, 24]} />
			<T.MeshStandardMaterial color="#b88934" metalness={0.8} roughness={0.28} />
		</T.Mesh>
		<T.Mesh>
			<T.SphereGeometry args={[0.17, 16, 14]} />
			<T.MeshStandardMaterial
				color="#fde68a"
				emissive="#f59e0b"
				emissiveIntensity={0.85}
				roughness={0.2}
				metalness={0.35}
			/>
		</T.Mesh>
	</T.Group>
{:else if meta.isBookshelf}
	<!-- Tall dark oak bookcase filled with bound book spines -->
	<T.Mesh position={[0, 1.3, -0.26]} castShadow receiveShadow>
		<T.BoxGeometry args={[2.4, 2.6, 0.1]} />
		<T.MeshStandardMaterial color="#3b2616" roughness={0.85} />
	</T.Mesh>
	<T.Mesh position={[-1.15, 1.3, 0]} castShadow receiveShadow>
		<T.BoxGeometry args={[0.12, 2.6, 0.62]} />
		<T.MeshStandardMaterial color="#4a301c" roughness={0.82} />
	</T.Mesh>
	<T.Mesh position={[1.15, 1.3, 0]} castShadow receiveShadow>
		<T.BoxGeometry args={[0.12, 2.6, 0.62]} />
		<T.MeshStandardMaterial color="#4a301c" roughness={0.82} />
	</T.Mesh>
	<!-- Top, base, and interior shelves -->
	{#each [0.1, 0.72, 1.32, 1.92, 2.54] as shelfY (shelfY)}
		<T.Mesh position={[0, shelfY, 0]} castShadow receiveShadow>
			<T.BoxGeometry args={[2.42, 0.1, 0.64]} />
			<T.MeshStandardMaterial color="#573920" roughness={0.8} />
		</T.Mesh>
	{/each}
	<!-- Rows of bound books -->
	{#each [0.4, 1.0, 1.6, 2.2] as rowY, rowIdx (rowY)}
		<T.Mesh position={[-0.78, rowY, 0.02]}>
			<T.BoxGeometry args={[0.42, 0.42, 0.36]} />
			<T.MeshStandardMaterial color={rowIdx % 2 === 0 ? '#7f1d1d' : '#1e3a5f'} roughness={0.88} />
		</T.Mesh>
		<T.Mesh position={[-0.25, rowY - 0.02, 0.04]}>
			<T.BoxGeometry args={[0.48, 0.38, 0.34]} />
			<T.MeshStandardMaterial color={rowIdx % 2 === 0 ? '#365314' : '#78350f'} roughness={0.88} />
		</T.Mesh>
		<T.Mesh position={[0.3, rowY + 0.01, 0.02]}>
			<T.BoxGeometry args={[0.45, 0.44, 0.36]} />
			<T.MeshStandardMaterial color={rowIdx % 2 === 0 ? '#4c1d95' : '#7f1d1d'} roughness={0.88} />
		</T.Mesh>
		<T.Mesh position={[0.8, rowY - 0.03, 0.04]}>
			<T.BoxGeometry args={[0.38, 0.36, 0.34]} />
			<T.MeshStandardMaterial color={rowIdx % 2 === 0 ? '#78350f' : '#1e3a5f'} roughness={0.88} />
		</T.Mesh>
	{/each}
{:else if meta.isStudyLectern}
	<!-- Timber study lectern with angled desk and open parchment tome -->
	<T.Mesh position.y={0.08} castShadow receiveShadow>
		<T.CylinderGeometry args={[0.36, 0.42, 0.16, 8]} />
		<T.MeshStandardMaterial color="#3b2616" roughness={0.82} />
	</T.Mesh>
	<T.Mesh position.y={0.58} castShadow receiveShadow>
		<T.BoxGeometry args={[0.2, 0.88, 0.2]} />
		<T.MeshStandardMaterial color="#4a301c" roughness={0.82} />
	</T.Mesh>
	<T.Group position={[0, 1.06, 0]} rotation.x={0.42}>
		<T.Mesh castShadow receiveShadow>
			<T.BoxGeometry args={[0.76, 0.08, 0.54]} />
			<T.MeshStandardMaterial color="#5c3a21" roughness={0.78} />
		</T.Mesh>
		<!-- Open aged-parchment book -->
		<T.Mesh position={[-0.14, 0.06, 0]}>
			<T.BoxGeometry args={[0.26, 0.04, 0.36]} />
			<T.MeshStandardMaterial color="#eadbb8" roughness={0.92} />
		</T.Mesh>
		<T.Mesh position={[0.14, 0.06, 0]}>
			<T.BoxGeometry args={[0.26, 0.04, 0.36]} />
			<T.MeshStandardMaterial color="#e3d0a6" roughness={0.92} />
		</T.Mesh>
		<T.Mesh position={[0, 0.05, 0]}>
			<T.BoxGeometry args={[0.04, 0.05, 0.38]} />
			<T.MeshStandardMaterial color="#6b3e1f" roughness={0.85} />
		</T.Mesh>
	</T.Group>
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
