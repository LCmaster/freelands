import * as THREE from 'three';
import { GLTFLoader, type GLTF } from 'three/examples/jsm/loaders/GLTFLoader.js';
import { clone as cloneSkinned } from 'three/examples/jsm/utils/SkeletonUtils.js';

const loader = new GLTFLoader();
const modelCache = new Map<string, Promise<THREE.Group>>();
const animCache = new Map<string, Promise<Map<string, THREE.AnimationClip>>>();

const ALLOWED_POSITION_BONES = new Set(['pelvis', 'root']);
const FINGER_BONE_RE = /(?:^|\.)(?:index|middle|pinky|ring|thumb)_/;
const CHARACTER_BOUNDING_SPHERE = new THREE.Sphere(new THREE.Vector3(0, 1.0, 0), 2.2);

function noopRaycast(): void {
	// Character visual meshes must never run CPU software skinning raycasts;
	// pointer events are handled by the lightweight collider in Interactable.svelte.
}

function sanitizeAnimationClip(clip: THREE.AnimationClip): THREE.AnimationClip {
	const tracks = clip.tracks.filter((track) => {
		if (track.name.endsWith('.scale')) {
			return false;
		}
		if (FINGER_BONE_RE.test(track.name)) {
			return false;
		}
		if (track.name.endsWith('.position')) {
			const dot = track.name.lastIndexOf('.');
			const boneName = dot >= 0 ? track.name.slice(0, dot) : track.name;
			return ALLOWED_POSITION_BONES.has(boneName);
		}
		return true;
	});
	return new THREE.AnimationClip(clip.name, clip.duration, tracks, clip.blendMode);
}

function configureCharacterInstance(root: THREE.Group): void {
	let sharedSkeleton: THREE.Skeleton | null = null;

	root.traverse((node) => {
		if (!(node instanceof THREE.Mesh)) return;
		node.castShadow = true;
		node.receiveShadow = true;
		node.raycast = noopRaycast;

		if (node instanceof THREE.SkinnedMesh) {
			if (!sharedSkeleton) {
				sharedSkeleton = node.skeleton;
			} else if (
				node.skeleton !== sharedSkeleton &&
				node.skeleton.bones.length === sharedSkeleton.bones.length
			) {
				node.bind(sharedSkeleton, node.bindMatrix);
			}
			node.boundingSphere = CHARACTER_BOUNDING_SPHERE.clone();
			node.frustumCulled = true;
		}
	});
}

export function loadCharacterTemplate(url: string): Promise<THREE.Group> {
	const existing = modelCache.get(url);
	if (existing) return existing;

	const promise = new Promise<THREE.Group>((resolve, reject) => {
		loader.load(
			url,
			(gltf: GLTF) => {
				gltf.scene.traverse((node) => {
					if (node instanceof THREE.Mesh) {
						node.castShadow = true;
						node.receiveShadow = true;
						node.raycast = noopRaycast;
						if (node instanceof THREE.SkinnedMesh) {
							node.boundingSphere = CHARACTER_BOUNDING_SPHERE.clone();
							node.frustumCulled = true;
						}
					}
				});
				resolve(gltf.scene);
			},
			undefined,
			(err: unknown) => {
				modelCache.delete(url);
				reject(
					err instanceof Error
						? err
						: new Error(`Failed to load character asset ${url}: ${String(err)}`)
				);
			}
		);
	});

	modelCache.set(url, promise);
	return promise;
}

export async function instantiateCharacterModel(url: string): Promise<THREE.Group> {
	const template = await loadCharacterTemplate(url);
	const instance = cloneSkinned(template) as THREE.Group;
	configureCharacterInstance(instance);
	return instance;
}

export function loadCharacterAnimations(url: string): Promise<Map<string, THREE.AnimationClip>> {
	const existing = animCache.get(url);
	if (existing) return existing;

	const promise = new Promise<Map<string, THREE.AnimationClip>>((resolve, reject) => {
		loader.load(
			url,
			(gltf: GLTF) => {
				const clips = new Map<string, THREE.AnimationClip>();
				for (const rawClip of gltf.animations) {
					clips.set(rawClip.name, sanitizeAnimationClip(rawClip));
				}
				resolve(clips);
			},
			undefined,
			(err: unknown) => {
				animCache.delete(url);
				reject(
					err instanceof Error
						? err
						: new Error(`Failed to load character animations ${url}: ${String(err)}`)
				);
			}
		);
	});

	animCache.set(url, promise);
	return promise;
}

export function clearCharacterVisualCache(): void {
	modelCache.clear();
	animCache.clear();
}
