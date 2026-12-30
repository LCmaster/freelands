import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import type { LoadStagePayload } from '#lib/protocol/index.ts';
import {
	boundsCenter,
	boundsSpan,
	COASTAL_TOWN_SQUARE_STAGE_ID,
	INN_STAGE_ID,
	resolveStagePresentation,
	resolveVisualAssetUrl
} from './stage-registry';

function loadStageFileAsPayload(slug: string): LoadStagePayload {
	const raw = readFileSync(resolve(process.cwd(), `../data/stages/${slug}/stage.json`), 'utf8');
	const parsed = JSON.parse(raw) as {
		id: string;
		slug: string;
		name: string;
		bounds: LoadStagePayload['bounds'];
		visual_asset: string;
		presentation: LoadStagePayload['presentation'];
	};
	return {
		stage_id: parsed.id,
		stage_name: parsed.name,
		stage_slug: parsed.slug,
		bounds: parsed.bounds,
		visual_asset: parsed.visual_asset,
		presentation: parsed.presentation
	};
}

describe('stage-registry', () => {
	it('resolves Coastal Town Square directly from stage.json presentation metadata', () => {
		const payload = loadStageFileAsPayload('coastal_town_square');
		const cfg = resolveStagePresentation(payload, 'http://localhost:4321/api');

		expect(cfg.id).toBe(COASTAL_TOWN_SQUARE_STAGE_ID);
		expect(cfg.visualAssetUrl).toBe(
			'http://localhost:4321/api/stages/coastal_town_square/visual.glb'
		);
		expect(cfg.hideAuthoredShells).toBe(true);
		expect(cfg.backgroundColor).toBe('#a9d2ee');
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

		expect(
			resolveVisualAssetUrl(
				'/api/stages/coastal_town_square/visual.glb',
				'http://localhost:4321/api'
			)
		).toBe('http://localhost:4321/api/stages/coastal_town_square/visual.glb');
		expect(
			resolveVisualAssetUrl('https://cdn.example.com/stage.glb', 'http://localhost:4321/api')
		).toBe('https://cdn.example.com/stage.glb');

		const center = boundsCenter(cfg.bounds);
		expect(center.x).toBeCloseTo(7.0, 6);
		expect(center.z).toBeCloseTo(-10.0, 6);
		const span = boundsSpan(cfg.bounds);
		expect(span.width).toBeCloseTo(65.0, 3);
		expect(span.depth).toBeCloseTo(63.0, 3);
		expect(span.maxSpan).toBeCloseTo(65.0, 3);
	});

	it('resolves The Inn directly from stage.json presentation metadata', () => {
		const payload = loadStageFileAsPayload('inn');
		const cfg = resolveStagePresentation(payload);

		expect(cfg.id).toBe(INN_STAGE_ID);
		expect(cfg.visualAssetUrl).toBe('/api/stages/inn/visual.glb');
		expect(cfg.hideAuthoredShells).toBe(true);
		expect(cfg.backgroundColor).toBe('#1c1917');
		expect(cfg.bounds).toEqual({
			minX: -11.8,
			maxX: 11.8,
			minZ: -10.8,
			maxZ: 10.8
		});
		expect(cfg.lighting?.pointLights?.length).toBe(8);
		expect(cfg.camera.offset[0]).toBeLessThan(0);
		expect(cfg.camera.offset[2]).toBeGreaterThan(0);
	});

	it('uses generic defaults when an authored stage omits presentation metadata', () => {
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

	it('preserves flat procedural fallback bounds for legacy stages and unknown IDs', () => {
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
