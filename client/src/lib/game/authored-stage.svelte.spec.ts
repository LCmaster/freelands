import { render } from 'vitest-browser-svelte';
import { afterEach, describe, expect, it } from 'vitest';
import * as THREE from 'three';
import StageCanvas from './StageCanvas.svelte';
import {
	COASTAL_TOWN_SQUARE_STAGE_ID,
	resolveStagePresentation
} from './stage-registry';

const COASTAL_TEST_CONFIG = resolveStagePresentation({
	stage_id: COASTAL_TOWN_SQUARE_STAGE_ID,
	stage_name: 'Coastal Town Square',
	stage_slug: 'coastal_town_square',
	bounds: { min_x: -25.5, max_x: 39.5, min_z: -41.5, max_z: 21.5 },
	visual_asset: '/api/stages/coastal_town_square/visual.glb'
});
import {
	applyStageShadowPolicy,
	clearStageVisualCache,
	collectWalkableTargets,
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

	it('loads visual.glb preserving merged geometry, packed textures, vertex colors, and raycast filtering', async () => {
		const url = COASTAL_TEST_CONFIG.visualAssetUrl!;
		const asset = await loadStageVisualAsset(url);

		expect(asset.stats.nodeCount).toBeGreaterThanOrEqual(20);
		expect(asset.stats.nodeCount).toBeLessThanOrEqual(60);
		expect(asset.stats.meshCount).toBeGreaterThanOrEqual(20);
		expect(asset.stats.meshCount).toBeLessThanOrEqual(60);
		expect(asset.stats.textureCount).toBeGreaterThanOrEqual(20);
		expect(asset.stats.vertexColorPrimitiveCount).toBeGreaterThanOrEqual(1);

		// Confirm caching returns the same loaded instance without refetching.
		const cached = await loadStageVisualAsset(url);
		expect(cached).toBe(asset);

		// Verify separated walkable/water nodes and merged rock geometry exist.
		const terrain = asset.scene.getObjectByName('VIS_Terrain_Hillside');
		const stairs = asset.scene.getObjectByName('VIS_Walkable_Stairs');
		const water = asset.scene.getObjectByName('VIS_Coastal_Water');
		const rocks = asset.scene.getObjectByName('VIS_Merged_M_Stylized_Rock');
		const woodTrim = asset.scene.getObjectByName('VIS_Merged_MI_WoodTrim');

		expect(terrain).toBeTruthy();
		expect(stairs).toBeTruthy();
		expect(water).toBeTruthy();
		expect(rocks).toBeTruthy();
		expect(woodTrim).toBeTruthy();

		// Confirm dedicated walkable meshes keep default raycast while non-walkable meshes are disabled.
		const findMesh = (obj: THREE.Object3D): THREE.Mesh => {
			let found: THREE.Mesh | null = null;
			obj.traverse((child) => {
				if (!found && child instanceof THREE.Mesh) found = child;
			});
			expect(found).toBeTruthy();
			return found!;
		};

		const terrainMesh = findMesh(terrain!);
		const stairsMesh = findMesh(stairs!);
		const waterMesh = findMesh(water!);
		const rocksMesh = findMesh(rocks!);
		const woodTrimMesh = findMesh(woodTrim!);

		expect(terrainMesh.raycast).toBe(THREE.Mesh.prototype.raycast);
		expect(stairsMesh.raycast).toBe(THREE.Mesh.prototype.raycast);
		expect(terrainMesh.castShadow).toBe(false);
		expect(waterMesh.castShadow).toBe(false);
		expect(waterMesh.raycast).not.toBe(THREE.Mesh.prototype.raycast);
		expect(rocksMesh.raycast).not.toBe(THREE.Mesh.prototype.raycast);
		expect(woodTrimMesh.raycast).not.toBe(THREE.Mesh.prototype.raycast);

		// Confirm water clicks and vertical normals are rejected by the surface filter.
		expect(
			isWalkableVisualClickHit({ object: waterMesh, face: { normal: new THREE.Vector3(0, 1, 0) } })
		).toBe(false);
		expect(
			isWalkableVisualClickHit({
				object: woodTrimMesh,
				face: { normal: new THREE.Vector3(1, 0, 0) }
			})
		).toBe(false);
		expect(
			isWalkableVisualClickHit({
				object: woodTrimMesh,
				face: { normal: new THREE.Vector3(0, 1, 0) }
			})
		).toBe(true);

		// Confirm walkable target collection and Medium/Low/High shadow policies.
		const walkableTargets = collectWalkableTargets(asset.scene);
		expect(walkableTargets).toContain(terrainMesh);
		expect(walkableTargets).toContain(stairsMesh);
		expect(walkableTargets).not.toContain(waterMesh);
		expect(walkableTargets).not.toContain(rocksMesh);

		applyStageShadowPolicy(asset.scene, true, false);
		expect(terrainMesh.castShadow).toBe(false);
		expect(terrainMesh.receiveShadow).toBe(true);
		expect(woodTrimMesh.castShadow).toBe(true);
		expect(rocksMesh.castShadow).toBe(false);
		expect(waterMesh.castShadow).toBe(false);

		applyStageShadowPolicy(asset.scene, true, true);
		expect(rocksMesh.castShadow).toBe(true);
		expect(terrainMesh.castShadow).toBe(false);

		applyStageShadowPolicy(asset.scene, false, false);
		expect(woodTrimMesh.castShadow).toBe(false);
		expect(terrainMesh.receiveShadow).toBe(false);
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
				stageConfig: COASTAL_TEST_CONFIG,
				interactive: true
			}
		});

		try {
			await loadStageVisualAsset(COASTAL_TEST_CONFIG.visualAssetUrl!);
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
