import * as THREE from 'three';

export const WATER_MESH_NAMES = ['VIS_Coastal_Water', 'VIS_Coastal_Water_Plane'] as const;

export interface WaterFogOptions {
	color: string;
	near: number;
	far: number;
}

export interface CoastalWaterOptions {
	shallowColor?: string;
	deepColor?: string;
	foamColor?: string;
	sunDirection?: [number, number, number];
	fog?: WaterFogOptions;
}

export function isWaterMeshObject(object: THREE.Object3D): boolean {
	let current: THREE.Object3D | null = object;
	while (current) {
		if ((WATER_MESH_NAMES as readonly string[]).includes(current.name)) {
			return true;
		}
		current = current.parent;
	}
	return false;
}

const VERTEX_SHADER = /* glsl */ `
uniform float uTime;
varying vec3 vWorldPos;
varying float vViewDist;
varying float vWaveHeight;

void main() {
	vec4 worldPos = modelMatrix * vec4(position, 1.0);
	float w1 = sin(worldPos.x * 0.24 + uTime * 1.15) * cos(worldPos.z * 0.19 + uTime * 0.85);
	float w2 = sin(worldPos.x * 0.52 - worldPos.z * 0.44 + uTime * 1.6) * 0.35;
	float wave = (w1 + w2) * 0.08;
	worldPos.y += wave;

	vec4 mvPos = viewMatrix * worldPos;
	vWorldPos = worldPos.xyz;
	vViewDist = -mvPos.z;
	vWaveHeight = wave;

	gl_Position = projectionMatrix * mvPos;
}
`;

const FRAGMENT_SHADER = /* glsl */ `
uniform float uTime;
uniform vec3 uSunDir;
uniform vec3 uShallowColor;
uniform vec3 uDeepColor;
uniform vec3 uFoamColor;
uniform vec3 uFogColor;
uniform float uFogNear;
uniform float uFogFar;

varying vec3 vWorldPos;
varying float vViewDist;
varying float vWaveHeight;

float hash21(vec2 p) {
	p = fract(p * vec2(123.34, 456.21));
	p += dot(p, p + 45.32);
	return fract(p.x * p.y);
}

float noise2d(vec2 p) {
	vec2 i = floor(p);
	vec2 f = fract(p);
	f = f * f * (3.0 - 2.0 * f);
	float a = hash21(i);
	float b = hash21(i + vec2(1.0, 0.0));
	float c = hash21(i + vec2(0.0, 1.0));
	float d = hash21(i + vec2(1.0, 1.0));
	return mix(mix(a, b, f.x), mix(c, d, f.x), f.y);
}

void main() {
	vec2 p = vWorldPos.xz;

	// Approximate signed distance from the coastal town headland (Y-up: town spans X [-26, 40], Z [-42, 26])
	vec2 boxCenter = vec2(7.0, -8.0);
	vec2 boxHalf = vec2(36.0, 34.0);
	vec2 q = abs(p - boxCenter) - boxHalf;
	float distFromTown = length(max(q, 0.0)) + min(max(q.x, q.y), 0.0);

	float depthT = smoothstep(-2.0, 38.0, distFromTown);
	vec3 baseCol = mix(uShallowColor, uDeepColor, depthT);

	// Layered stylized ripple pattern
	float n1 = noise2d(p * 0.14 + vec2(uTime * 0.12, -uTime * 0.08));
	float n2 = noise2d(p * 0.30 - vec2(uTime * 0.18, uTime * 0.14));
	float ripple = (n1 * 0.6 + n2 * 0.4);

	// Brighten shallow crests slightly for sunlit turquoise water
	baseCol = mix(baseCol, uShallowColor * 1.18, smoothstep(0.55, 0.85, ripple) * (1.0 - depthT * 0.55));

	// Moving coastal shoreline foam rings + open-water crest sparkles
	float shoreBand = 1.0 - smoothstep(0.0, 8.5, max(distFromTown, 0.0));
	float foamWave = sin(distFromTown * 1.4 - uTime * 1.9 + n1 * 4.2);
	float shoreFoam = smoothstep(0.45, 0.88, foamWave) * shoreBand * 0.72;
	float crestFoam = smoothstep(0.76, 0.92, ripple) * 0.28;
	float foam = clamp(shoreFoam + crestFoam, 0.0, 1.0);
	vec3 col = mix(baseCol, uFoamColor, foam);

	// Perturbed normal for warm sun specular glint
	float eps = 0.25;
	float hx = noise2d((p + vec2(eps, 0.0)) * 0.28 + vec2(uTime * 0.16, -uTime * 0.11));
	float hz = noise2d((p + vec2(0.0, eps)) * 0.28 - vec2(uTime * 0.14, uTime * 0.12));
	vec3 normal = normalize(vec3((ripple - hx) * 0.9, 1.0, (ripple - hz) * 0.9));

	vec3 viewDir = normalize(cameraPosition - vWorldPos);
	vec3 sunDir = normalize(uSunDir);
	vec3 halfDir = normalize(sunDir + viewDir);
	float spec = pow(max(dot(normal, halfDir), 0.0), 42.0);
	col += vec3(1.0, 0.92, 0.74) * spec * 0.55;

	// Subtle Fresnel sky lift
	float fresnel = pow(1.0 - max(dot(viewDir, normal), 0.0), 3.0);
	col = mix(col, uFogColor, fresnel * 0.22);

	// Smooth linear horizon fog matching scene.fog
	float fogFactor = smoothstep(uFogNear, uFogFar, vViewDist);
	col = mix(col, uFogColor, fogFactor);

	gl_FragColor = vec4(col, 1.0);
	#include <tonemapping_fragment>
	#include <colorspace_fragment>
}
`;

export function createStylizedCoastalWaterMaterial(
	options: CoastalWaterOptions = {}
): THREE.ShaderMaterial {
	const fog = options.fog ?? { color: '#bddcf0', near: 120, far: 280 };
	const sun = options.sunDirection ?? [-40, 38, 34];

	const material = new THREE.ShaderMaterial({
		vertexShader: VERTEX_SHADER,
		fragmentShader: FRAGMENT_SHADER,
		uniforms: {
			uTime: { value: 0 },
			uSunDir: { value: new THREE.Vector3(sun[0], sun[1], sun[2]).normalize() },
			uShallowColor: { value: new THREE.Color(options.shallowColor ?? '#1d9aa8') },
			uDeepColor: { value: new THREE.Color(options.deepColor ?? '#0a4868') },
			uFoamColor: { value: new THREE.Color(options.foamColor ?? '#e8f8fb') },
			uFogColor: { value: new THREE.Color(fog.color) },
			uFogNear: { value: fog.near },
			uFogFar: { value: fog.far }
		},
		fog: false
	});
	material.userData.isStylizedCoastalWater = true;
	return material;
}

/**
 * Replaces coastal water mesh materials inside a loaded GLTF scene with the animated
 * stylized shader. Cached scenes are safe to pass repeatedly: existing stylized
 * materials are reused and their fog uniforms updated.
 */
export function upgradeCoastalWaterMaterials(
	root: THREE.Object3D,
	fog?: WaterFogOptions
): THREE.ShaderMaterial[] {
	const upgraded: THREE.ShaderMaterial[] = [];

	root.traverse((node) => {
		if (!(node instanceof THREE.Mesh)) return;
		if (!isWaterMeshObject(node)) return;

		const current = node.material;
		if (current instanceof THREE.ShaderMaterial && current.userData.isStylizedCoastalWater) {
			if (fog) {
				current.uniforms.uFogColor.value.set(fog.color);
				current.uniforms.uFogNear.value = fog.near;
				current.uniforms.uFogFar.value = fog.far;
			}
			upgraded.push(current);
			return;
		}

		const mat = createStylizedCoastalWaterMaterial({ fog });
		node.material = mat;
		node.castShadow = false;
		node.receiveShadow = false;
		upgraded.push(mat);
	});

	return upgraded;
}
