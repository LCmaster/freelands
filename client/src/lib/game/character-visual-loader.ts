import * as THREE from 'three';
import { GLTFLoader, type GLTF } from 'three/examples/jsm/loaders/GLTFLoader.js';
import { clone as cloneSkinned } from 'three/examples/jsm/utils/SkeletonUtils.js';

const loader = new GLTFLoader();
const modelCache = new Map<string, Promise<THREE.Group>>();
const animCache = new Map<string, Promise<Map<string, THREE.AnimationClip>>>();

const ALLOWED_POSITION_BONES = new Set(['pelvis', 'root']);

function sanitizeAnimationClip(clip: THREE.AnimationClip): THREE.AnimationClip {
	const tracks = clip.tracks.filter((track) => {
		if (track.name.endsWith('.scale')) {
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
						if (node instanceof THREE.SkinnedMesh) {
							node.frustumCulled = false;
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
	instance.traverse((node) => {
		if (node instanceof THREE.Mesh) {
			node.castShadow = true;
			node.receiveShadow = true;
			if (node instanceof THREE.SkinnedMesh) {
				node.frustumCulled = false;
			}
		}
	});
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
