import * as THREE from 'three';
import { isWaterMeshObject } from '../coastal-water';

export const OCCLUSION_MAX_GHOST = 0.82;
export const OCCLUSION_MIN_FORWARD_DIST = 0.55;
export const OCCLUSION_MIN_HEIGHT_ABOVE_FEET = 0.3;
export const OCCLUSION_TORSO_OFFSET_Y = 0.95;

const FAR_INNER_RADIUS = 1.65;
const FAR_OUTER_RADIUS = 3.25;
const CLOSE_INNER_RADIUS = 1.35;
const CLOSE_OUTER_RADIUS = 2.65;
const PATCH_CACHE_KEY = 'freelands-camera-occlusion-v1';

export interface CameraOcclusionUniforms {
	uOccPlayerPos: { value: THREE.Vector3 };
	uOccCamDir: { value: THREE.Vector3 };
	uOccParams: { value: THREE.Vector4 };
	uOccDepth: { value: THREE.Vector2 };
}

function clamp(v: number, min: number, max: number): number {
	return Math.min(max, Math.max(min, v));
}

function smoothstep(edge0: number, edge1: number, x: number): number {
	const span = edge1 - edge0;
	if (span === 0) return x >= edge1 ? 1 : 0;
	const t = clamp((x - edge0) / span, 0, 1);
	return t * t * (3 - 2 * t);
}

export function createCameraOcclusionUniforms(): CameraOcclusionUniforms {
	return {
		uOccPlayerPos: { value: new THREE.Vector3() },
		uOccCamDir: { value: new THREE.Vector3(0, 0.7071, 0.7071) },
		uOccParams: { value: new THREE.Vector4(0, FAR_INNER_RADIUS, FAR_OUTER_RADIUS, OCCLUSION_MAX_GHOST) },
		uOccDepth: { value: new THREE.Vector2(OCCLUSION_MIN_FORWARD_DIST, 0) }
	};
}

let sharedUniforms: CameraOcclusionUniforms | null = null;

/**
 * Shared singleton uniforms so cached GLB materials from `loadStageVisualAsset`
 * never hold stale references to a disposed `StageEngine` across transitions.
 */
export function getSharedCameraOcclusionUniforms(): CameraOcclusionUniforms {
	if (!sharedUniforms) {
		sharedUniforms = createCameraOcclusionUniforms();
	}
	return sharedUniforms;
}

export function computeOcclusionRadii(zoomProgress: number): {
	innerRadius: number;
	outerRadius: number;
} {
	const t = clamp(zoomProgress, 0, 1);
	return {
		innerRadius: FAR_INNER_RADIUS + (CLOSE_INNER_RADIUS - FAR_INNER_RADIUS) * t,
		outerRadius: FAR_OUTER_RADIUS + (CLOSE_OUTER_RADIUS - FAR_OUTER_RADIUS) * t
	};
}

const tempDir = new THREE.Vector3();

export function updateCameraOcclusionUniforms(
	uniforms: CameraOcclusionUniforms,
	playerFeetPos: { x: number; y: number; z: number },
	cameraPos: { x: number; y: number; z: number },
	zoomProgress: number
): void {
	const torsoY = playerFeetPos.y + OCCLUSION_TORSO_OFFSET_Y;
	uniforms.uOccPlayerPos.value.set(playerFeetPos.x, torsoY, playerFeetPos.z);

	tempDir.set(
		cameraPos.x - playerFeetPos.x,
		cameraPos.y - torsoY,
		cameraPos.z - playerFeetPos.z
	);
	const lenSq = tempDir.lengthSq();
	if (lenSq > 1e-8) {
		tempDir.multiplyScalar(1 / Math.sqrt(lenSq));
		uniforms.uOccCamDir.value.copy(tempDir);
	}

	const { innerRadius, outerRadius } = computeOcclusionRadii(zoomProgress);
	uniforms.uOccParams.value.set(1, innerRadius, outerRadius, OCCLUSION_MAX_GHOST);
	uniforms.uOccDepth.value.set(
		OCCLUSION_MIN_FORWARD_DIST,
		playerFeetPos.y + OCCLUSION_MIN_HEIGHT_ABOVE_FEET
	);
}

export function disableCameraOcclusion(uniforms: CameraOcclusionUniforms): void {
	uniforms.uOccParams.value.x = 0;
}

/**
 * Pure TypeScript twin of the GLSL `occComputeGhost` shader function for unit testing.
 */
export function evaluateOcclusionFactor(
	fragPos: { x: number; y: number; z: number },
	playerPos: { x: number; y: number; z: number },
	camDir: { x: number; y: number; z: number },
	params: { enabled: number; innerRadius: number; outerRadius: number; maxGhost: number },
	depth: { minForwardDist: number; minWorldY: number }
): number {
	if (params.enabled < 0.5) return 0;

	const dx = fragPos.x - playerPos.x;
	const dy = fragPos.y - playerPos.y;
	const dz = fragPos.z - playerPos.z;
	const forward = dx * camDir.x + dy * camDir.y + dz * camDir.z;
	if (forward <= depth.minForwardDist) return 0;

	const hMask = smoothstep(depth.minWorldY, depth.minWorldY + 0.35, fragPos.y);
	if (hMask <= 0) return 0;

	const rx = dx - camDir.x * forward;
	const ry = dy - camDir.y * forward;
	const rz = dz - camDir.z * forward;
	const radial = Math.hypot(rx, ry, rz);

	const rMask = 1 - smoothstep(params.innerRadius, params.outerRadius, radial);
	const fMask = smoothstep(depth.minForwardDist, depth.minForwardDist + 0.45, forward);
	return rMask * fMask * hMask * params.maxGhost;
}

function isPatchableMaterial(mat: THREE.Material): boolean {
	return (
		mat instanceof THREE.MeshStandardMaterial ||
		mat instanceof THREE.MeshPhysicalMaterial ||
		mat instanceof THREE.MeshLambertMaterial ||
		mat instanceof THREE.MeshPhongMaterial
	);
}

const VERT_OCC_COMPUTE = `
	#include <worldpos_vertex>
	vec4 occWorldPos = vec4( transformed, 1.0 );
	#ifdef USE_BATCHING
		occWorldPos = batchingMatrix * occWorldPos;
	#endif
	#ifdef USE_INSTANCING
		occWorldPos = instanceMatrix * occWorldPos;
	#endif
	occWorldPos = modelMatrix * occWorldPos;
	vOccWorldPos = occWorldPos.xyz;
`;

const FRAG_OCC_HELPERS = `
#include <common>
uniform vec3 uOccPlayerPos;
uniform vec3 uOccCamDir;
uniform vec4 uOccParams;
uniform vec2 uOccDepth;
varying vec3 vOccWorldPos;

float occBayer4x4(vec2 coord) {
	vec2 p = mod(floor(coord), 4.0);
	float i = p.x + p.y * 4.0;
	if (i < 0.5) return 0.0 / 16.0;
	if (i < 1.5) return 8.0 / 16.0;
	if (i < 2.5) return 2.0 / 16.0;
	if (i < 3.5) return 10.0 / 16.0;
	if (i < 4.5) return 12.0 / 16.0;
	if (i < 5.5) return 4.0 / 16.0;
	if (i < 6.5) return 14.0 / 16.0;
	if (i < 7.5) return 6.0 / 16.0;
	if (i < 8.5) return 3.0 / 16.0;
	if (i < 9.5) return 11.0 / 16.0;
	if (i < 10.5) return 1.0 / 16.0;
	if (i < 11.5) return 9.0 / 16.0;
	if (i < 12.5) return 15.0 / 16.0;
	if (i < 13.5) return 7.0 / 16.0;
	if (i < 14.5) return 13.0 / 16.0;
	return 5.0 / 16.0;
}

float occComputeGhost(vec3 worldPos) {
	if (uOccParams.x < 0.5) return 0.0;
	vec3 rel = worldPos - uOccPlayerPos;
	float forward = dot(rel, uOccCamDir);
	if (forward <= uOccDepth.x) return 0.0;
	float hMask = smoothstep(uOccDepth.y, uOccDepth.y + 0.35, worldPos.y);
	if (hMask <= 0.0) return 0.0;
	float radial = length(rel - uOccCamDir * forward);
	float rMask = 1.0 - smoothstep(uOccParams.y, uOccParams.z, radial);
	float fMask = smoothstep(uOccDepth.x, uOccDepth.x + 0.45, forward);
	return rMask * fMask * hMask * uOccParams.w;
}
`;

const FRAG_OCC_DISCARD = `
	#include <clipping_planes_fragment>
	float occGhost = occComputeGhost(vOccWorldPos);
	if (occGhost > 0.001 && occGhost > occBayer4x4(gl_FragCoord.xy)) {
		discard;
	}
`;

const FRAG_OCC_TINT = `
	gl_FragColor.rgb = mix(gl_FragColor.rgb, vec3(0.76, 0.86, 0.96), occGhost * 0.28);
	#include <dithering_fragment>
`;

/**
 * Patches standard PBR/Lambert/Phong materials under `root` to dither-fade
 * geometry positioned between the orthographic camera and the local player.
 * Safe to call repeatedly on cached stage meshes.
 */
export function installCameraOcclusion(
	root: THREE.Object3D,
	uniforms: CameraOcclusionUniforms = getSharedCameraOcclusionUniforms()
): number {
	const seen = new Set<THREE.Material>();
	let patchedCount = 0;

	root.traverse((node) => {
		if (!(node instanceof THREE.Mesh)) return;
		if (isWaterMeshObject(node)) return;

		const mats = Array.isArray(node.material) ? node.material : [node.material];
		for (const mat of mats) {
			if (!mat || seen.has(mat)) continue;
			seen.add(mat);
			if (!isPatchableMaterial(mat)) continue;
			if (mat.userData.freelandsCameraOcclusionPatched) continue;

			mat.userData.freelandsCameraOcclusionPatched = true;
			const prevCacheKey = mat.customProgramCacheKey?.bind(mat);
			mat.customProgramCacheKey = () =>
				prevCacheKey ? `${prevCacheKey()}|${PATCH_CACHE_KEY}` : PATCH_CACHE_KEY;

			const prevOnBeforeCompile = mat.onBeforeCompile;
			mat.onBeforeCompile = (
				shader: THREE.WebGLProgramParametersWithUniforms,
				renderer: THREE.WebGLRenderer
			) => {
				if (prevOnBeforeCompile) {
					prevOnBeforeCompile(shader, renderer);
				}
				shader.uniforms.uOccPlayerPos = uniforms.uOccPlayerPos;
				shader.uniforms.uOccCamDir = uniforms.uOccCamDir;
				shader.uniforms.uOccParams = uniforms.uOccParams;
				shader.uniforms.uOccDepth = uniforms.uOccDepth;

				shader.vertexShader = shader.vertexShader
					.replace('#include <common>', '#include <common>\nvarying vec3 vOccWorldPos;')
					.replace('#include <worldpos_vertex>', VERT_OCC_COMPUTE);

				shader.fragmentShader = shader.fragmentShader
					.replace('#include <common>', FRAG_OCC_HELPERS)
					.replace('#include <clipping_planes_fragment>', FRAG_OCC_DISCARD)
					.replace('#include <dithering_fragment>', FRAG_OCC_TINT);
			};

			mat.needsUpdate = true;
			patchedCount++;
		}
	});

	return patchedCount;
}
