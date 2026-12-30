import { render } from 'vitest-browser-svelte';
import { afterEach, describe, expect, it } from 'vitest';
import * as THREE from 'three';
import StageCanvas from './StageCanvas.svelte';
import { COASTAL_TOWN_SQUARE_CONFIG, COASTAL_TOWN_SQUARE_STAGE_ID } from './stage-registry';
import {
	clearStageVisualCache,
	isWalkableVisualClickHit,
	loadStageVisualAsset
} from './stage-visual-loader';
import type { EntitySnapshot } from './types';

function markerEntities(): EntitySnapshot[] {
	return [
		{
			id: 'player-local',
			kind: 'player',
			name: 'Tester',
			position: { x: 0, y: 3, z: -0.5 },
			rotation: { x: 0, y: 0, z: 0, w: 1 }
		},
		{
			id: '11111111-0000-4000-8000-000000000004',
			kind: 'npc',
			name: 'Town Guard',
			archetype_id: '/characters/humanoids/guards/town_guard',
			position: { x: 3.2, y: 0, z: 16.8 },
			rotation: { x: 0, y: -1, z: 0, w: 0 },
			interactable: { action: 'npc.talk', label: 'Talk to Town Guard', range: 3.5 }
		},
		{
			id: '11111111-0000-4000-8000-000000000010',
			kind: 'npc',
			name: 'Town Informant',
			archetype_id: '/characters/humanoids/informant/town_informant',
			position: { x: 4.5, y: 3, z: -2.4 },
			rotation: { x: 0, y: -0.7071, z: 0, w: 0.7071 },
			interactable: { action: 'npc.talk', label: 'Talk to Town Informant', range: 3.5 }
		},
		{
			id: '11111111-0000-4000-8000-000000000002',
			kind: 'location',
			name: 'The Inn',
			archetype_id: '/structures/buildings/inn/inn_building',
			position: { x: -16.5, y: 3, z: -11.0 },
			rotation: { x: 0, y: 0, z: 0, w: 1 }
		},
		{
			id: '11111111-0000-4000-8000-000000000003',
			kind: 'object',
			name: 'Inn Door',
			archetype_id: '/structures/doors/wooden/inn_door',
			position: { x: -16.5, y: 3, z: -6.8 },
			rotation: { x: 0, y: 0, z: 0, w: 1 },
			interactable: { action: 'door.open', label: 'Enter The Inn', range: 3.5 }
		},
		{
			id: '11111111-0000-4000-8000-000000000006',
			kind: 'location',
			name: 'The Outfitter',
			archetype_id: '/structures/buildings/outfitter/outfitter_building',
			position: { x: 14.0, y: 3, z: -4.0 },
			rotation: { x: 0, y: 0, z: 0, w: 1 }
		},
		{
			id: '11111111-0000-4000-8000-000000000007',
			kind: 'object',
			name: 'Outfitter Door',
			archetype_id: '/structures/doors/wooden/inn_door',
			position: { x: 9.8, y: 3, z: -4.0 },
			rotation: { x: 0, y: -0.7071, z: 0, w: 0.7071 },
			interactable: { action: 'door.open', label: 'Enter The Outfitter', range: 3.5 }
		},
		{
			id: '11111111-0000-4000-8000-000000000008',
			kind: 'location',
			name: 'Hall of Contemplation',
			archetype_id: '/structures/buildings/contemplation_hall/contemplation_hall_building',
			position: { x: 0.0, y: 6, z: -35.0 },
			rotation: { x: 0, y: 0, z: 0, w: 1 }
		},
		{
			id: '11111111-0000-4000-8000-000000000009',
			kind: 'object',
			name: 'Hall of Contemplation Door',
			archetype_id: '/structures/doors/wooden/inn_door',
			position: { x: 0.0, y: 6, z: -30.8 },
			rotation: { x: 0, y: 0, z: 0, w: 1 },
			interactable: { action: 'door.open', label: 'Enter Hall of Contemplation', range: 3.5 }
		},
		{
			id: '11111111-0000-4000-8000-000000000005',
			kind: 'object',
			name: "Town Skirt's Forest Entrance",
			archetype_id: '/structures/doors/wooden/inn_door',
			position: { x: 39.2, y: 0, z: -2.0 },
			rotation: { x: 0, y: 0.7071, z: 0, w: 0.7071 },
			interactable: { action: 'door.open', label: "Enter The Town Skirt's Forest", range: 4.5 }
		}
	];
}

describe('Coastal Town Square authored stage (browser WebGL)', () => {
	afterEach(() => {
		clearStageVisualCache();
	});

	it('loads visual.glb preserving geometry, packed textures, vertex colors, extras, and Y-up positions', async () => {
		const url = COASTAL_TOWN_SQUARE_CONFIG.visualAssetUrl!;
		const asset = await loadStageVisualAsset(url);

		expect(asset.stats.nodeCount).toBeGreaterThanOrEqual(1600);
		expect(asset.stats.meshCount).toBeGreaterThanOrEqual(1600);
		expect(asset.stats.uniqueGeometryCount).toBeGreaterThanOrEqual(150);
		expect(asset.stats.textureCount).toBeGreaterThanOrEqual(20);
		expect(asset.stats.vertexColorPrimitiveCount).toBeGreaterThanOrEqual(15);

		// Confirm caching returns the same loaded instance without refetching.
		const cached = await loadStageVisualAsset(url);
		expect(cached).toBe(asset);

		// Verify Y-up landmark objects exist at Pass 2 coordinates.
		const worldPos = new THREE.Vector3();
		const terrain = asset.scene.getObjectByName('VIS_Terrain_Hillside');
		const hallRoof = asset.scene.getObjectByName('VIS_Hall_of_Contemplation_Roof');
		const water = asset.scene.getObjectByName('VIS_Coastal_Water');

		expect(terrain).toBeTruthy();
		expect(hallRoof).toBeTruthy();
		expect(water).toBeTruthy();

		hallRoof!.getWorldPosition(worldPos);
		expect(worldPos.x).toBeCloseTo(0.0, 2);
		expect(worldPos.y).toBeCloseTo(12.0, 2);
		expect(worldPos.z).toBeCloseTo(-35.0, 2);

		// Confirm water clicks are rejected by the lightweight surface filter.
		let waterMesh: THREE.Object3D = water!;
		water!.traverse((child) => {
			if (child instanceof THREE.Mesh) waterMesh = child;
		});
		expect(
			isWalkableVisualClickHit({ object: waterMesh, face: { normal: new THREE.Vector3(0, 1, 0) } })
		).toBe(false);
		expect(
			isWalkableVisualClickHit({ object: hallRoof!, face: { normal: new THREE.Vector3(1, 0, 0) } })
		).toBe(false);
		expect(
			isWalkableVisualClickHit({ object: hallRoof!, face: { normal: new THREE.Vector3(0, 1, 0) } })
		).toBe(true);
	});

	it('mounts StageCanvas with authored visual GLB and marker-derived entities without error', async () => {
		const container = document.createElement('div');
		container.style.width = '640px';
		container.style.height = '480px';
		document.body.appendChild(container);

		const { unmount } = render(StageCanvas, {
			target: container,
			props: {
				entities: markerEntities(),
				localEntityId: 'player-local',
				stageId: COASTAL_TOWN_SQUARE_STAGE_ID,
				stageConfig: COASTAL_TOWN_SQUARE_CONFIG,
				interactive: true
			}
		});

		try {
			await loadStageVisualAsset(COASTAL_TOWN_SQUARE_CONFIG.visualAssetUrl!);
			await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));

			const canvas = container.querySelector('canvas');
			expect(canvas).toBeTruthy();
			expect(canvas!.width).toBeGreaterThan(0);
			expect(canvas!.height).toBeGreaterThan(0);
		} finally {
			unmount();
			container.remove();
		}
	});
});
