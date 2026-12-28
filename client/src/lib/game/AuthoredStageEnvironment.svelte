<script lang="ts">
	import { T } from '@threlte/core';
	import type { IntersectionEvent } from '@threlte/extras';
	import {
		isWalkableVisualClickHit,
		loadStageVisualAsset,
		type LoadedStageVisual
	} from './stage-visual-loader';

	interface Props {
		visualAssetUrl: string;
		interactive: boolean;
		onGroundClick?: (x: number, y: number, z: number) => void;
		onLoaded?: (asset: LoadedStageVisual) => void;
		onError?: (err: Error) => void;
	}

	let { visualAssetUrl, interactive, onGroundClick, onLoaded, onError }: Props = $props();

	let loaded = $state<LoadedStageVisual | null>(null);

	$effect(() => {
		const url = visualAssetUrl;
		let cancelled = false;
		loaded = null;

		loadStageVisualAsset(url)
			.then((asset) => {
				if (cancelled) return;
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
