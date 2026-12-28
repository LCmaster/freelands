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
			position: { x: -4.8, y: 0, z: 19 },
			rotation: { x: 0, y: -1, z: 0, w: 0 },
			interactable: { action: 'npc.talk', label: 'Talk to Town Guard', range: 3.5 }
		},
		{
			id: '11111111-0000-4000-8000-000000000010',
			kind: 'npc',
			name: 'Town Informant',
			archetype_id: '/characters/humanoids/informant/town_informant',
			position: { x: 3.8, y: 3, z: -3.2 },
			rotation: { x: 0, y: -0.7071, z: 0, w: 0.7071 },
			interactable: { action: 'npc.talk', label: 'Talk to Town Informant', range: 3.5 }
		},
		{
			id: '11111111-0000-4000-8000-000000000002',
			kind: 'location',
			name: 'The Inn',
			archetype_id: '/structures/buildings/inn/inn_building',
			position: { x: -19.17, y: 3, z: -13.23 },
			rotation: { x: 0, y: 0.2079, z: 0, w: 0.9781 }
		},
		{
			id: '11111111-0000-4000-8000-000000000003',
			kind: 'object',
			name: 'Inn Door',
			archetype_id: '/structures/doors/wooden/inn_door',
			position: { x: -16.3742, y: 3, z: -10.8843 },
			rotation: { x: 0, y: 0.2079, z: 0, w: 0.9781 },
			interactable: { action: 'door.open', label: 'Enter The Inn', range: 3.5 }
		},
		{
			id: '11111111-0000-4000-8000-000000000006',
			kind: 'location',
			name: 'The Outfitter',
			archetype_id: '/structures/buildings/outfitter/outfitter_building',
			position: { x: 14.58, y: 3, z: -11.07 },
			rotation: { x: 0, y: -0.1736, z: 0, w: 0.9848 }
		},
		{
			id: '11111111-0000-4000-8000-000000000007',
			kind: 'object',
			name: 'Outfitter Door',
			archetype_id: '/structures/doors/wooden/inn_door',
			position: { x: 15.6222, y: 3, z: -7.6471 },
			rotation: { x: 0, y: -0.1736, z: 0, w: 0.9848 },
			interactable: { action: 'door.open', label: 'Enter The Outfitter', range: 3.5 }
		},
		{
			id: '11111111-0000-4000-8000-000000000008',
			kind: 'location',
			name: 'Hall of Contemplation',
			archetype_id: '/structures/buildings/contemplation_hall/contemplation_hall_building',
			position: { x: 8.8, y: 6, z: -34.5 },
			rotation: { x: 0, y: 0, z: 0, w: 1 }
		},
		{
			id: '11111111-0000-4000-8000-000000000009',
			kind: 'object',
			name: 'Hall of Contemplation Door',
			archetype_id: '/structures/doors/wooden/inn_door',
			position: { x: 8.8, y: 6, z: -27.73 },
			rotation: { x: 0, y: 0, z: 0, w: 1 },
			interactable: { action: 'door.open', label: 'Enter Hall of Contemplation', range: 3.5 }
		},
		{
			id: '11111111-0000-4000-8000-000000000005',
			kind: 'object',
			name: 'Forest Entrance',
			archetype_id: '/structures/doors/wooden/inn_door',
			position: { x: 44.145, y: 0, z: 3.375 },
			rotation: { x: 0, y: 0.777, z: 0, w: 0.6295 },
			interactable: { action: 'door.open', label: 'Enter Forest', range: 3.5 }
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

		expect(asset.stats.nodeCount).toBe(683);
		// Multi-material glTF meshes expand into child primitive THREE.Mesh objects in Three.js.
		expect(asset.stats.meshCount).toBeGreaterThanOrEqual(683);
		expect(asset.stats.uniqueGeometryCount).toBeGreaterThanOrEqual(39);
		expect(asset.stats.textureCount).toBe(17);
		expect(asset.stats.vertexColorPrimitiveCount).toBeGreaterThanOrEqual(197);
		expect(asset.stats.nodesWithMetadata).toBe(683);

		// Confirm caching returns the same loaded instance without refetching.
		const cached = await loadStageVisualAsset(url);
		expect(cached).toBe(asset);

		// Verify Y-up landmark positions match gameplay-markers.json.
		const worldPos = new THREE.Vector3();
		const hall = asset.scene.getObjectByName('VIS_Inst_Hall_of_Contemplation');
		const inn = asset.scene.getObjectByName('VIS_Inst_The_Inn');
		const outfitter = asset.scene.getObjectByName('VIS_Inst_The_Outfitter');
		const water = asset.scene.getObjectByName('VIS_Coastal_Water_Plane');

		expect(hall).toBeTruthy();
		expect(inn).toBeTruthy();
		expect(outfitter).toBeTruthy();
		expect(water).toBeTruthy();

		hall!.getWorldPosition(worldPos);
		expect(worldPos.x).toBeCloseTo(8.8, 2);
		expect(worldPos.y).toBeCloseTo(6.0, 2);
		expect(worldPos.z).toBeCloseTo(-34.5, 2);

		inn!.getWorldPosition(worldPos);
		expect(worldPos.x).toBeCloseTo(-19.17, 2);
		expect(worldPos.y).toBeCloseTo(3.0, 2);
		expect(worldPos.z).toBeCloseTo(-13.23, 2);

		outfitter!.getWorldPosition(worldPos);
		expect(worldPos.x).toBeCloseTo(14.58, 2);
		expect(worldPos.y).toBeCloseTo(3.0, 2);
		expect(worldPos.z).toBeCloseTo(-11.07, 2);

		// Confirm water plane clicks are rejected by the lightweight surface filter.
		let waterMesh: THREE.Object3D = water!;
		water!.traverse((child) => {
			if (child instanceof THREE.Mesh) waterMesh = child;
		});
		expect(
			isWalkableVisualClickHit({ object: waterMesh, face: { normal: new THREE.Vector3(0, 1, 0) } })
		).toBe(false);
		expect(
			isWalkableVisualClickHit({ object: hall!, face: { normal: new THREE.Vector3(1, 0, 0) } })
		).toBe(false);
		expect(
			isWalkableVisualClickHit({ object: hall!, face: { normal: new THREE.Vector3(0, 1, 0) } })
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
