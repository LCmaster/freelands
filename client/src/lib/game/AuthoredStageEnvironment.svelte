<script lang="ts">
	import { T, useTask } from '@threlte/core';
	import type { IntersectionEvent } from '@threlte/extras';
	import type * as THREE from 'three';
	import { upgradeCoastalWaterMaterials, type WaterFogOptions } from './coastal-water';
	import {
		isWalkableVisualClickHit,
		loadStageVisualAsset,
		type LoadedStageVisual
	} from './stage-visual-loader';

	interface Props {
		visualAssetUrl: string;
		interactive: boolean;
		fog?: WaterFogOptions;
		onGroundClick?: (x: number, y: number, z: number) => void;
		onLoaded?: (asset: LoadedStageVisual) => void;
		onError?: (err: Error) => void;
	}

	let { visualAssetUrl, interactive, fog, onGroundClick, onLoaded, onError }: Props = $props();

	let loaded = $state<LoadedStageVisual | null>(null);
	let waterMaterials: THREE.ShaderMaterial[] = [];

	$effect(() => {
		const url = visualAssetUrl;
		let cancelled = false;
		loaded = null;
		waterMaterials = [];

		loadStageVisualAsset(url)
			.then((asset) => {
				if (cancelled) return;
				waterMaterials = upgradeCoastalWaterMaterials(asset.scene, fog);
				loaded = asset;
				onLoaded?.(asset);
			})
			.catch((err: unknown) => {
				if (cancelled) return;
				onError?.(err instanceof Error ? err : new Error(String(err)));
			});

		return () => {
			cancelled = true;
		};
	});

	$effect(() => {
		if (!loaded || !fog) return;
		for (const mat of waterMaterials) {
			mat.uniforms.uFogColor.value.set(fog.color);
			mat.uniforms.uFogNear.value = fog.near;
			mat.uniforms.uFogFar.value = fog.far;
		}
	});

	useTask((delta) => {
		for (const mat of waterMaterials) {
			mat.uniforms.uTime.value += delta;
		}
	});

	function handleSurfaceClick(event: IntersectionEvent<MouseEvent>) {
		if (!interactive || !onGroundClick) return;
		if (event.nativeEvent.button !== 0) return;
		if (!isWalkableVisualClickHit({ object: event.object, face: event.face })) return;
		event.stopPropagation();
		onGroundClick(event.point.x, event.point.y, event.point.z);
	}
</script>

{#if loaded}
	<T is={loaded.scene} onclick={handleSurfaceClick} />
{/if}
