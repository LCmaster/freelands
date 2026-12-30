import { describe, expect, it } from 'vitest';
import {
	boundsCenter,
	boundsSpan,
	COASTAL_TOWN_SQUARE_CONFIG,
	COASTAL_TOWN_SQUARE_STAGE_ID,
	INN_STAGE_CONFIG,
	INN_STAGE_ID,
	resolveStagePresentation,
	resolveVisualAssetUrl
} from './stage-registry';

describe('stage-registry', () => {
	it('resolves Coastal Town Square by slug and ID with authored traversal bounds', () => {
		const bySlug = resolveStagePresentation({
			stage_id: COASTAL_TOWN_SQUARE_STAGE_ID,
			stage_name: 'Coastal Town Square',
			stage_slug: 'coastal_town_square'
		});
		const byId = resolveStagePresentation({
			stage_id: COASTAL_TOWN_SQUARE_STAGE_ID,
			stage_name: 'Coastal Town Square'
		});

		for (const cfg of [bySlug, byId]) {
			expect(cfg.visualAssetUrl).toBe('/api/stages/coastal_town_square/visual.glb');
			expect(cfg.hideAuthoredShells).toBe(true);
			// Exact traversal.glb Y-up AABB — NOT visual.glb's ocean plane.
			expect(cfg.bounds).toEqual({
				minX: -25.5,
				maxX: 39.5,
				minZ: -41.5,
				maxZ: 21.5
			});
			expect(cfg.camera.far).toBeGreaterThanOrEqual(600);
			expect(cfg.lighting?.directionalColor).toBe('#ffe4b8');
			expect(cfg.atmosphere?.bloom?.enabled).toBe(true);
			expect(cfg.atmosphere?.fog?.near).toBe(120);
			expect(cfg.atmosphere?.fog?.far).toBe(280);
		}

		expect(
			resolveVisualAssetUrl(
				'/api/stages/coastal_town_square/visual.glb',
				'http://localhost:4321/api'
			)
		).toBe('http://localhost:4321/api/stages/coastal_town_square/visual.glb');
		expect(
			resolveVisualAssetUrl('https://cdn.example.com/stage.glb', 'http://localhost:4321/api')
		).toBe('https://cdn.example.com/stage.glb');

		const resolved = resolveStagePresentation(
			{
				stage_id: COASTAL_TOWN_SQUARE_STAGE_ID,
				stage_name: 'Coastal Town Square',
				stage_slug: 'coastal_town_square'
			},
			'http://localhost:4321/api'
		);
		expect(resolved.visualAssetUrl).toBe(
			'http://localhost:4321/api/stages/coastal_town_square/visual.glb'
		);

		const center = boundsCenter(COASTAL_TOWN_SQUARE_CONFIG.bounds);
		expect(center.x).toBeCloseTo(7.0, 6);
		expect(center.z).toBeCloseTo(-10.0, 6);
		const span = boundsSpan(COASTAL_TOWN_SQUARE_CONFIG.bounds);
		expect(span.width).toBeCloseTo(65.0, 3);
		expect(span.depth).toBeCloseTo(63.0, 3);
		expect(span.maxSpan).toBeCloseTo(65.0, 3);
	});

	it('allows server-provided bounds and visual_asset to override registry defaults', () => {
		const cfg = resolveStagePresentation({
			stage_id: '99999999-9999-4999-8999-999999999999',
			stage_name: 'Future Authored Stage',
			stage_slug: 'future_stage',
			bounds: {
				min_x: -25,
				max_x: 35,
				min_z: -40,
				max_z: 20
			},
			visual_asset: '/stages/future_stage/visual.glb'
		});

		expect(cfg.bounds).toEqual({ minX: -25, maxX: 35, minZ: -40, maxZ: 20 });
		expect(cfg.visualAssetUrl).toBe('/stages/future_stage/visual.glb');
		expect(cfg.hideAuthoredShells).toBe(true);
		expect(cfg.camera.far).toBeGreaterThanOrEqual(600);
		expect(cfg.camera.shadowExtent).toBeGreaterThanOrEqual(36);
	});

	it('resolves The Inn by slug and ID with cutaway bounds and warm interior lighting', () => {
		const bySlug = resolveStagePresentation({
			stage_id: INN_STAGE_ID,
			stage_name: 'The Inn',
			stage_slug: 'inn'
		});
		const byId = resolveStagePresentation({
			stage_id: INN_STAGE_ID,
			stage_name: 'The Inn'
		});

		for (const cfg of [bySlug, byId]) {
			expect(cfg.visualAssetUrl).toBe('/api/stages/inn/visual.glb');
			expect(cfg.hideAuthoredShells).toBe(true);
			expect(cfg.backgroundColor).toBe('#1c1917');
			expect(cfg.bounds).toEqual({
				minX: -11.8,
				maxX: 11.8,
				minZ: -10.8,
				maxZ: 10.8
			});
			expect(cfg.lighting?.pointLights?.length).toBeGreaterThanOrEqual(6);
		}
		expect(INN_STAGE_CONFIG.camera.offset[0]).toBeLessThan(0);
		expect(INN_STAGE_CONFIG.camera.offset[2]).toBeGreaterThan(0);
	});

	it('preserves flat procedural presentation for all legacy stages and unknown IDs', () => {
		const legacyCases: Array<[string, string, number]> = [
			['11111111-1111-4111-8111-111111111111', 'town_square', 40],
			['55555555-5555-4555-8555-555555555555', 'outfitter', 20],
			['66666666-6666-4666-8666-666666666666', 'contemplation_hall', 24],
			['33333333-3333-4333-8333-333333333333', 'inn_cellar', 20],
			['a83e9f21-6d42-4b87-9c31-2f5e8a71d604', 'town_skirt_forest', 40],
			['44444444-4444-4444-8444-444444444444', 'forest', 40],
			['00000000-0000-4000-8000-000000000000', 'unknown_stage', 40]
		];

		for (const [id, name, size] of legacyCases) {
			const cfg = resolveStagePresentation({ stage_id: id, stage_name: name });
			expect(cfg.visualAssetUrl).toBeUndefined();
			expect(cfg.hideAuthoredShells).toBe(false);
			expect(cfg.bounds).toEqual({ minX: 0, maxX: size, minZ: 0, maxZ: size });
		}
	});
});
