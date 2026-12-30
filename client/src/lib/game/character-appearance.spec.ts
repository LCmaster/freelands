import { describe, expect, it } from 'vitest';
import {
	appearanceMeshKey,
	DEFAULT_CHARACTER_APPEARANCE,
	isValidAppearance,
	normalizeAppearance,
	randomizeAppearance,
	summarizeAppearance
} from './character-appearance';

describe('character-appearance', () => {
	it('validates and normalizes appearance values with safe defaults', () => {
		expect(isValidAppearance(DEFAULT_CHARACTER_APPEARANCE)).toBe(true);
		expect(isValidAppearance({ ...DEFAULT_CHARACTER_APPEARANCE, body: 'elf' })).toBe(false);
		expect(isValidAppearance(null)).toBe(false);

		const normalized = normalizeAppearance({
			body: 'female',
			skin_color: 'invalid' as 'warm',
			outfit: 'peasant'
		});
		expect(normalized.body).toBe('female');
		expect(normalized.skin_color).toBe(DEFAULT_CHARACTER_APPEARANCE.skin_color);
		expect(normalized.outfit).toBe('peasant');
	});

	it('keeps mesh key stable across color-only changes and hides hair under hood', () => {
		const base = { ...DEFAULT_CHARACTER_APPEARANCE, outfit: 'ranger' as const, hood: false };
		const recolored = {
			...base,
			skin_color: 'deep' as const,
			hair_color: 'platinum' as const,
			outfit_color: 'crimson' as const,
			accent_color: 'ochre' as const
		};
		expect(appearanceMeshKey(base)).toBe(appearanceMeshKey(recolored));

		const hoodedA = { ...base, hood: true, hair: 'long' as const };
		const hoodedB = { ...base, hood: true, hair: 'buns' as const };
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
