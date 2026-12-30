import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import {
	appearanceMeshKey,
	DEFAULT_APPEARANCE_CATALOG,
	DEFAULT_CHARACTER_APPEARANCE,
	isValidAppearance,
	normalizeAppearance,
	randomizeAppearance,
	summarizeAppearance,
	type AppearanceCatalog
} from './character-appearance';

describe('character-appearance', () => {
	it('keeps bundled fallback catalog in exact parity with data/characters/appearance.json', () => {
		const raw = readFileSync(
			resolve(process.cwd(), '../data/characters/appearance.json'),
			'utf8'
		);
		const diskCatalog = JSON.parse(raw) as AppearanceCatalog;
		expect(DEFAULT_APPEARANCE_CATALOG).toEqual(diskCatalog);
	});

	it('validates and normalizes appearance values with safe defaults', () => {
		expect(isValidAppearance(DEFAULT_CHARACTER_APPEARANCE)).toBe(true);
		expect(isValidAppearance({ ...DEFAULT_CHARACTER_APPEARANCE, body: 'elf' })).toBe(false);
		expect(isValidAppearance(null)).toBe(false);

		const normalized = normalizeAppearance({
			body: 'female',
			skin_color: 'invalid',
			outfit: 'peasant'
		});
		expect(normalized.body).toBe('female');
		expect(normalized.skin_color).toBe(DEFAULT_CHARACTER_APPEARANCE.skin_color);
		expect(normalized.outfit).toBe('peasant');
	});

	it('keeps mesh key stable across color-only changes and hides hair under hood', () => {
		const base = { ...DEFAULT_CHARACTER_APPEARANCE, outfit: 'ranger', hood: false };
		const recolored = {
			...base,
			skin_color: 'deep',
			hair_color: 'platinum',
			outfit_color: 'crimson',
			accent_color: 'ochre'
		};
		expect(appearanceMeshKey(base)).toBe(appearanceMeshKey(recolored));

		const hoodedA = { ...base, hood: true, hair: 'long' };
		const hoodedB = { ...base, hood: true, hair: 'buns' };
		expect(appearanceMeshKey(hoodedA)).toBe(appearanceMeshKey(hoodedB));
		expect(summarizeAppearance(hoodedA)).toBe('Male · Ranger · Hooded');
	});

	it('generates valid randomized appearances deterministically', () => {
		let seed = 0.25;
		const rng = () => {
			seed = (seed * 9301 + 49297) % 233280;
			return seed / 233280;
		};
		for (let i = 0; i < 10; i++) {
			expect(isValidAppearance(randomizeAppearance(rng))).toBe(true);
		}
	});
});
