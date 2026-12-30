import * as THREE from 'three';
import { GLTFLoader, type GLTF } from 'three/examples/jsm/loaders/GLTFLoader.js';
import { isWaterMeshObject } from './coastal-water';

export interface StageVisualStats {
	nodeCount: number;
	meshCount: number;
	uniqueGeometryCount: number;
	materialCount: number;
	textureCount: number;
	vertexColorPrimitiveCount: number;
	nodesWithMetadata: number;
}

export interface LoadedStageVisual {
	url: string;
	scene: THREE.Group;
	stats: StageVisualStats;
}

const MIN_WALKABLE_NORMAL_Y = 0.45;
const DEDICATED_WALKABLE_NAMES = new Set(['VIS_Terrain_Hillside', 'VIS_Walkable_Stairs']);
const TERRAIN_MESH_NAME = 'VIS_Terrain_Hillside';
const MERGED_MESH_PREFIX = 'VIS_Merged_';
const HERO_SHADOW_CAST_NAMES = new Set([
	'VIS_Walkable_Stairs',
	'VIS_Merged_MI_Plaster',
	'VIS_Merged_MI_UnevenBrick',
	'VIS_Merged_MI_Brick',
	'VIS_Merged_MI_RockTrim',
	'VIS_Merged_MI_RoundTiles',
	'VIS_Merged_MI_RoundTiles_SlateBlue',
	'VIS_Merged_MI_WoodTrim',
	'VIS_Merged_MI_WoodTrim_Wear',
	'VIS_Merged_MI_WindowGlass',
	'VIS_Merged_MI_MetalOrnaments',
	'VIS_Merged_Bark_NormalTree',
	'VIS_Merged_Bark_TwistedTree'
]);

const noopRaycast = () => {};

function hasNamedAncestor(object: THREE.Object3D, names: Set<string>): boolean {
	let cur: THREE.Object3D | null = object;
	while (cur) {
		if (names.has(cur.name)) return true;
		cur = cur.parent;
	}
	return false;
}

function isTerrainMesh(object: THREE.Object3D): boolean {
	let cur: THREE.Object3D | null = object;
	while (cur) {
		if (cur.name === TERRAIN_MESH_NAME) return true;
		cur = cur.parent;
	}
	return false;
}

function hasMergedOutdoorMeshes(root: THREE.Object3D): boolean {
	let found = false;
	root.traverse((node) => {
		if (!found && node.name.startsWith(MERGED_MESH_PREFIX)) {
			found = true;
		}
	});
	return found;
}

export function collectWalkableTargets(root: THREE.Group): THREE.Object3D[] {
	let hasDedicated = false;
	for (const name of DEDICATED_WALKABLE_NAMES) {
		if (root.getObjectByName(name)) {
			hasDedicated = true;
			break;
		}
	}

	const targets: THREE.Object3D[] = [];
	root.traverse((node) => {
		if (!(node instanceof THREE.Mesh)) return;
		if (hasDedicated) {
			if (hasNamedAncestor(node, DEDICATED_WALKABLE_NAMES)) {
				targets.push(node);
			}
		} else if (!isWaterMeshObject(node)) {
			targets.push(node);
		}
	});
	return targets;
}

export function applyStageShadowPolicy(
	root: THREE.Group,
	shadowsEnabled: boolean,
	castEnvironmentProps: boolean
): void {
	const isMergedStage = hasMergedOutdoorMeshes(root);

	root.traverse((node) => {
		if (!(node instanceof THREE.Mesh)) return;
		if (!shadowsEnabled) {
			node.castShadow = false;
			node.receiveShadow = false;
			return;
		}

		const isWater = isWaterMeshObject(node);
		node.receiveShadow = !isWater;

		if (isWater || isTerrainMesh(node)) {
			node.castShadow = false;
		} else if (castEnvironmentProps || !isMergedStage) {
			node.castShadow = true;
		} else {
			node.castShadow = hasNamedAncestor(node, HERO_SHADOW_CAST_NAMES);
		}
	});
}

const loader = new GLTFLoader();
const cache = new Map<string, Promise<LoadedStageVisual>>();
const tempNormalMatrix = new THREE.Matrix3();
const tempWorldNormal = new THREE.Vector3();

function isMaterialWithMap(material: THREE.Material): material is THREE.Material & {
	map?: THREE.Texture | null;
} {
	return 'map' in material;
}

function collectStatsAndConfigure(root: THREE.Group): StageVisualStats {
	const geometries = new Set<THREE.BufferGeometry>();
	const materials = new Set<THREE.Material>();
	const textures = new Set<THREE.Texture>();

	let nodeCount = 0;
	let meshCount = 0;
	let vertexColorPrimitiveCount = 0;
	let nodesWithMetadata = 0;

	root.updateMatrixWorld(true);

	for (const child of root.children) {
		nodeCount++;
		if (child.userData && Object.keys(child.userData).length > 0) {
			nodesWithMetadata++;
		}
	}

	let hasDedicatedWalkableMeshes = false;
	for (const name of DEDICATED_WALKABLE_NAMES) {
		if (root.getObjectByName(name)) {
			hasDedicatedWalkableMeshes = true;
			break;
		}
	}
	const isMergedStage = hasMergedOutdoorMeshes(root);

	root.traverse((node) => {
		if (node instanceof THREE.Mesh) {
			meshCount++;
			node.receiveShadow = !isWaterMeshObject(node);
			node.castShadow = !isWaterMeshObject(node) && !isTerrainMesh(node);
			if (isMergedStage || hasNamedAncestor(node, DEDICATED_WALKABLE_NAMES) || isWaterMeshObject(node)) {
				node.frustumCulled = false;
			}
			if (hasDedicatedWalkableMeshes && !hasNamedAncestor(node, DEDICATED_WALKABLE_NAMES)) {
				node.raycast = noopRaycast;
			}

			const geometry = node.geometry;
			if (geometry instanceof THREE.BufferGeometry) {
				geometries.add(geometry);
				if (geometry.getAttribute('color')) {
					vertexColorPrimitiveCount++;
				}
			}

			const meshMaterials = Array.isArray(node.material) ? node.material : [node.material];
			for (const mat of meshMaterials) {
				if (!mat) continue;
				materials.add(mat);
				if (isMaterialWithMap(mat) && mat.map) {
					textures.add(mat.map);
				}
			}
		}
	});

	return {
		nodeCount,
		meshCount,
		uniqueGeometryCount: geometries.size,
		materialCount: materials.size,
		textureCount: textures.size,
		vertexColorPrimitiveCount,
		nodesWithMetadata
	};
}

export function loadStageVisualAsset(url: string): Promise<LoadedStageVisual> {
	const existing = cache.get(url);
	if (existing) {
		return existing;
	}

	const promise = new Promise<LoadedStageVisual>((resolve, reject) => {
		loader.load(
			url,
			(gltf: GLTF) => {
				const stats = collectStatsAndConfigure(gltf.scene);
				resolve({
					url,
					scene: gltf.scene,
					stats
				});
			},
			undefined,
			(err: unknown) => {
				cache.delete(url);
				reject(
					err instanceof Error
						? err
						: new Error(`Failed to load stage visual asset ${url}: ${String(err)}`)
				);
			}
		);
	});

	cache.set(url, promise);
	return promise;
}

export function clearStageVisualCache(): void {
	cache.clear();
}

/**
 * Lightweight client-side click filter so player clicks on the ocean plane or vertical
 * walls do not drop misleading move rings. The server remains strictly authoritative
 * for actual walkability and collision.
 */
export function isWalkableVisualClickHit(hit: {
	object: THREE.Object3D;
	face?: { normal: THREE.Vector3 } | null;
}): boolean {
	if (isWaterMeshObject(hit.object)) {
		return false;
	}
	if (hit.face?.normal) {
		hit.object.updateWorldMatrix(true, false);
		tempNormalMatrix.getNormalMatrix(hit.object.matrixWorld);
		tempWorldNormal.copy(hit.face.normal).applyMatrix3(tempNormalMatrix).normalize();
		if (tempWorldNormal.y < MIN_WALKABLE_NORMAL_Y) {
			return false;
		}
	}
	return true;
}
