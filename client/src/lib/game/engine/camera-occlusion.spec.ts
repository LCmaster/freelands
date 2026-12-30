import * as THREE from 'three';
import { describe, expect, it } from 'vitest';
import {
	computeOcclusionRadii,
	createCameraOcclusionUniforms,
	disableCameraOcclusion,
	evaluateOcclusionFactor,
	installCameraOcclusion,
	OCCLUSION_MAX_GHOST,
	OCCLUSION_MIN_FORWARD_DIST,
	OCCLUSION_MIN_HEIGHT_ABOVE_FEET,
	OCCLUSION_TORSO_OFFSET_Y,
	updateCameraOcclusionUniforms
} from './camera-occlusion';

describe('camera-occlusion', () => {
	const playerPos = { x: 0, y: 3 + OCCLUSION_TORSO_OFFSET_Y, z: 0 };
	const camLen = Math.hypot(-42, 46, 52);
	const camDir = { x: -42 / camLen, y: 46 / camLen, z: 52 / camLen };
	const params = {
		enabled: 1,
		innerRadius: 1.5,
		outerRadius: 3.0,
		maxGhost: OCCLUSION_MAX_GHOST
	};
	const depth = {
		minForwardDist: OCCLUSION_MIN_FORWARD_DIST,
		minWorldY: 3 + OCCLUSION_MIN_HEIGHT_ABOVE_FEET
	};

	it('ghosts geometry directly between camera and player and fades radially', () => {
		const blocker = {
			x: playerPos.x + camDir.x * 4,
			y: playerPos.y + camDir.y * 4,
			z: playerPos.z + camDir.z * 4
		};
		expect(evaluateOcclusionFactor(blocker, playerPos, camDir, params, depth)).toBeCloseTo(
			OCCLUSION_MAX_GHOST,
			5
		);

		// Lateral offset halfway between inner and outer radius (2.25m)
		const perp = { x: -camDir.z, y: 0, z: camDir.x };
		const pLen = Math.hypot(perp.x, perp.z);
		const edge = {
			x: blocker.x + (perp.x / pLen) * 2.25,
			y: blocker.y,
			z: blocker.z + (perp.z / pLen) * 2.25
		};
		const edgeFactor = evaluateOcclusionFactor(edge, playerPos, camDir, params, depth);
		expect(edgeFactor).toBeGreaterThan(0);
		expect(edgeFactor).toBeLessThan(OCCLUSION_MAX_GHOST);

		// Far outside outer radius -> solid
		const farSide = {
			x: blocker.x + (perp.x / pLen) * 4.5,
			y: blocker.y,
			z: blocker.z + (perp.z / pLen) * 4.5
		};
		expect(evaluateOcclusionFactor(farSide, playerPos, camDir, params, depth)).toBe(0);
	});

	it('never ghosts behind player, at feet level, or when disabled', () => {
		const behind = {
			x: playerPos.x - camDir.x * 4,
			y: playerPos.y + 2,
			z: playerPos.z - camDir.z * 4
		};
		expect(evaluateOcclusionFactor(behind, playerPos, camDir, params, depth)).toBe(0);

		const floor = {
			x: playerPos.x + camDir.x * 2,
			y: 3.1,
			z: playerPos.z + camDir.z * 2
		};
		expect(evaluateOcclusionFactor(floor, playerPos, camDir, params, depth)).toBe(0);

		const blocker = {
			x: playerPos.x + camDir.x * 4,
			y: playerPos.y + camDir.y * 4,
			z: playerPos.z + camDir.z * 4
		};
		expect(
			evaluateOcclusionFactor(blocker, playerPos, camDir, { ...params, enabled: 0 }, depth)
		).toBe(0);
	});

	it('scales radii smoothly with zoom and updates uniforms cleanly', () => {
		const far = computeOcclusionRadii(0);
		const close = computeOcclusionRadii(1);
		expect(close.innerRadius).toBeLessThan(far.innerRadius);
		expect(close.outerRadius).toBeLessThan(far.outerRadius);

		const u = createCameraOcclusionUniforms();
		updateCameraOcclusionUniforms(u, { x: 2, y: 3, z: -4 }, { x: -40, y: 49, z: 48 }, 0.5);
		expect(u.uOccParams.value.x).toBe(1);
		expect(u.uOccCamDir.value.length()).toBeCloseTo(1, 5);
		expect(u.uOccPlayerPos.value.y).toBeCloseTo(3 + OCCLUSION_TORSO_OFFSET_Y, 5);

		disableCameraOcclusion(u);
		expect(u.uOccParams.value.x).toBe(0);
	});

	it('patches standard materials once and skips water shaders', () => {
		const root = new THREE.Group();
		const wallMat = new THREE.MeshStandardMaterial({ color: '#999999' });
		const wallA = new THREE.Mesh(new THREE.BoxGeometry(1, 1, 1), wallMat);
		const wallB = new THREE.Mesh(new THREE.BoxGeometry(1, 1, 1), wallMat);
		const water = new THREE.Mesh(
			new THREE.PlaneGeometry(1, 1),
			new THREE.ShaderMaterial({ vertexShader: '', fragmentShader: '' })
		);
		water.name = 'VIS_Coastal_Water';
		root.add(wallA, wallB, water);

		const uniforms = createCameraOcclusionUniforms();
		expect(installCameraOcclusion(root, uniforms)).toBe(1);
		expect(installCameraOcclusion(root, uniforms)).toBe(0);
		expect(wallMat.customProgramCacheKey?.()).toContain('freelands-camera-occlusion-v1');
		expect((water.material as THREE.ShaderMaterial).userData.freelandsCameraOcclusionPatched).toBe(
			undefined
		);
	});
});
