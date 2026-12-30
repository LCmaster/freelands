import * as THREE from 'three';
import { GLTFLoader, type GLTF } from 'three/examples/jsm/loaders/GLTFLoader.js';
import { clone as cloneSkinned } from 'three/examples/jsm/utils/SkeletonUtils.js';
import {
	HAIR_HEX,
	OUTFIT_HEX,
	SKIN_HEX,
	type CharacterAppearance
} from './character-appearance';
import { resolveVisualAssetUrl } from './stage-registry';

const loader = new GLTFLoader();
const modelCache = new Map<string, Promise<THREE.Group>>();
const animCache = new Map<string, Promise<Map<string, THREE.AnimationClip>>>();

const ALLOWED_POSITION_BONES = new Set(['pelvis', 'root']);
const FINGER_BONE_RE = /(?:^|\.)(?:index|middle|pinky|ring|thumb)_/;

type AppearanceMaterialRole = 'skin' | 'hair' | 'outfit' | 'accent';

function noopRaycast(): void {
	// Character visual meshes must never run CPU software skinning raycasts;
	// pointer events are handled by the lightweight collider in EntityView.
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

function detectAppearanceRole(matName: string): AppearanceMaterialRole | null {
	if (matName.startsWith('MAT_MOD_Skin')) return 'skin';
	if (matName.startsWith('MAT_MOD_Hair')) return 'hair';
	if (matName.startsWith('MAT_MOD_Outfit')) return 'outfit';
	if (matName.startsWith('MAT_MOD_Accent')) return 'accent';
	return null;
}

function cloneMaterialsForTinting(mesh: THREE.Mesh): void {
	const tagOne = (mat: THREE.Material): THREE.Material => {
		const role = detectAppearanceRole(mat.name);
		if (!role) return mat;
		const cloned = mat.clone();
		cloned.userData.appearanceRole = role;
		cloned.userData.ownsModularClone = true;
		return cloned;
	};
	if (Array.isArray(mesh.material)) {
		mesh.material = mesh.material.map(tagOne);
	} else if (mesh.material) {
		mesh.material = tagOne(mesh.material);
	}
}

export function applyAppearanceColors(root: THREE.Group, appearance: CharacterAppearance): void {
	const skinHex = SKIN_HEX[appearance.skin_color] ?? SKIN_HEX.warm;
	const hairHex = HAIR_HEX[appearance.hair_color] ?? HAIR_HEX.chestnut;
	const outfitHex = OUTFIT_HEX[appearance.outfit_color] ?? OUTFIT_HEX.cobalt;
	const accentHex = OUTFIT_HEX[appearance.accent_color] ?? OUTFIT_HEX.umber;

	root.traverse((node) => {
		if (!(node instanceof THREE.Mesh)) return;
		const mats = Array.isArray(node.material) ? node.material : [node.material];
		for (const mat of mats) {
			if (!mat || !('color' in mat) || !(mat.color instanceof THREE.Color)) continue;
			const role = mat.userData?.appearanceRole as AppearanceMaterialRole | undefined;
			if (role === 'skin') {
				mat.color.set(skinHex);
			} else if (role === 'hair') {
				mat.color.set(hairHex);
			} else if (role === 'outfit') {
				mat.color.set(outfitHex);
			} else if (role === 'accent') {
				mat.color.set(accentHex);
			}
		}
	});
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
			node.frustumCulled = false;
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
	configureCharacterInstance(instance);
	return instance;
}

function resolveModUrl(slug: string, apiBaseUrl?: string): string {
	const raw = `/api/assets/characters/${slug}.glb`;
	return resolveVisualAssetUrl(raw, apiBaseUrl) ?? raw;
}

export async function instantiateModularCharacter(
	appearance: CharacterAppearance,
	apiBaseUrl?: string
): Promise<THREE.Group> {
	const partSlugs: string[] = [`mod_outfit_${appearance.body}_${appearance.outfit}`];

	if (appearance.outfit === 'ranger' && appearance.pauldron) {
		partSlugs.push(`mod_acc_${appearance.body}_pauldron`);
	}
	const showHood = appearance.outfit === 'ranger' && appearance.hood;
	if (showHood) {
		partSlugs.push(`mod_acc_${appearance.body}_hood`);
	} else if (appearance.hair !== 'none') {
		partSlugs.push(`mod_hair_${appearance.hair}`);
	}
	if (appearance.beard) {
		partSlugs.push('mod_hair_beard');
	}

	const baseUrl = resolveModUrl(`mod_base_${appearance.body}`, apiBaseUrl);
	const partUrls = partSlugs.map((slug) => resolveModUrl(slug, apiBaseUrl));

	const [baseTemplate, ...partTemplates] = await Promise.all([
		loadCharacterTemplate(baseUrl),
		...partUrls.map((url) => loadCharacterTemplate(url))
	]);

	const baseRoot = cloneSkinned(baseTemplate) as THREE.Group;
	const bonesByName = new Map<string, THREE.Bone>();
	baseRoot.traverse((node) => {
		if (node instanceof THREE.Bone && node.name && !bonesByName.has(node.name)) {
			bonesByName.set(node.name, node);
		}
		if (node instanceof THREE.Mesh) {
			cloneMaterialsForTinting(node);
			node.castShadow = true;
			node.receiveShadow = true;
			node.raycast = noopRaycast;
			if (node instanceof THREE.SkinnedMesh) {
				node.frustumCulled = false;
			}
		}
	});

	// Find common parent inside baseRoot for attaching skinned parts (sibling of base SkinnedMesh).
	let attachParent: THREE.Object3D = baseRoot;
	baseRoot.traverse((node) => {
		if (attachParent === baseRoot && node instanceof THREE.SkinnedMesh && node.parent) {
			attachParent = node.parent;
		}
	});

	for (const partTemplate of partTemplates) {
		partTemplate.traverse((node) => {
			if (!(node instanceof THREE.SkinnedMesh)) return;
			const partBones = node.skeleton.bones.map((b) => bonesByName.get(b.name) ?? b);
			const boneInverses = node.skeleton.boneInverses.map((m) => m.clone());
			const skeleton = new THREE.Skeleton(partBones, boneInverses);

			const attached = new THREE.SkinnedMesh(node.geometry, node.material);
			attached.name = node.name;
			attached.castShadow = true;
			attached.receiveShadow = true;
			attached.raycast = noopRaycast;
			attached.frustumCulled = false;
			cloneMaterialsForTinting(attached);
			attached.bind(skeleton, node.bindMatrix.clone());
			attachParent.add(attached);
		});
	}

	applyAppearanceColors(baseRoot, appearance);
	return baseRoot;
}

export function disposeModularCharacterMaterials(root: THREE.Group): void {
	root.traverse((node) => {
		if (!(node instanceof THREE.Mesh)) return;
		const mats = Array.isArray(node.material) ? node.material : [node.material];
		for (const mat of mats) {
			if (mat?.userData?.ownsModularClone) {
				mat.dispose();
			}
		}
	});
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
