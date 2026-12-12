<script lang="ts">
	import { T, useTask } from '@threlte/core';
	import { HTML } from '@threlte/extras';
	import * as THREE from 'three';

	interface HitIndicator {
		damage: number;
		seq: number;
	}

	interface Props {
		activeTarget?: boolean;
		isDead?: boolean;
		lastHit?: HitIndicator;
		hitY?: number;
	}

	let { activeTarget = false, isDead = false, lastHit, hitY = 1.6 }: Props = $props();

	let ringMesh: THREE.Mesh | undefined = $state();
	let pulseTime = 0;

	let visibleHit = $state<HitIndicator | null>(null);
	let lastHandledSeq = 0;
	let hitTimer: ReturnType<typeof setTimeout> | undefined;

	$effect(() => {
		if (isDead) {
			clearTimeout(hitTimer);
			visibleHit = null;
			if (lastHit) {
				lastHandledSeq = lastHit.seq;
			}
			return;
		}
		if (!lastHit || lastHit.seq === lastHandledSeq) return;
		lastHandledSeq = lastHit.seq;
		visibleHit = lastHit;

		clearTimeout(hitTimer);
		hitTimer = setTimeout(() => {
			visibleHit = null;
		}, 850);

		return () => {
			clearTimeout(hitTimer);
		};
	});

	useTask((delta) => {
		if (isDead || !activeTarget || !ringMesh) return;
		pulseTime += delta * 4.5;
		const s = 1 + Math.sin(pulseTime) * 0.08;
		ringMesh.scale.set(s, s, 1);
	});
</script>

{#if activeTarget && !isDead}
	<T.Mesh bind:ref={ringMesh} position.y={0.055} rotation.x={-Math.PI / 2}>
		<T.RingGeometry args={[0.72, 0.94, 32]} />
		<T.MeshBasicMaterial color="#dc2626" transparent opacity={0.92} side={THREE.DoubleSide} />
	</T.Mesh>
{/if}

{#if visibleHit && !isDead}
	{#key visibleHit.seq}
		<HTML position={[0, hitY, 0]} center pointerEvents="none">
			<div
				class="animate-bounce text-sm font-extrabold whitespace-nowrap text-red-400 select-none [text-shadow:-1px_-1px_0_rgba(0,0,0,0.95),1px_-1px_0_rgba(0,0,0,0.95),-1px_1px_0_rgba(0,0,0,0.95),1px_1px_0_rgba(0,0,0,0.95)]"
			>
				-{visibleHit.damage}
			</div>
		</HTML>
	{/key}
{/if}
