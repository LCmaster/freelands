<script lang="ts">
	import { T } from '@threlte/core';
	import * as THREE from 'three';

	interface Props {
		variant: 'item' | 'loot_bag';
	}

	let { variant }: Props = $props();
</script>

{#if variant === 'loot_bag'}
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
{/if}
