import { describe, expect, it } from 'vitest';
import {
	DEFAULT_GRAPHICS_QUALITY,
	getGraphicsPreset,
	isGraphicsQuality,
	loadGraphicsQuality
} from './graphics-settings';

describe('graphics-settings', () => {
	it('returns expected presets for low, medium, and high', () => {
		expect(DEFAULT_GRAPHICS_QUALITY).toBe('medium');

		const low = getGraphicsPreset('low');
		expect(low.maxDpr).toBe(1.0);
		expect(low.shadowsEnabled).toBe(false);
		expect(low.bloomEnabled).toBe(false);

		const medium = getGraphicsPreset('medium');
		expect(medium.maxDpr).toBe(1.25);
		expect(medium.shadowsEnabled).toBe(true);
		expect(medium.shadowMapSize).toBe(1024);
		expect(medium.bloomEnabled).toBe(false);
		expect(medium.shadowCastEnvironmentProps).toBe(false);

		const high = getGraphicsPreset('high');
		expect(high.maxDpr).toBe(1.5);
		expect(high.shadowsEnabled).toBe(true);
		expect(high.shadowMapSize).toBe(2048);
		expect(high.bloomEnabled).toBe(true);
		expect(high.shadowCastEnvironmentProps).toBe(true);
	});

	it('validates quality strings and falls back safely in node environment', () => {
		expect(isGraphicsQuality('low')).toBe(true);
		expect(isGraphicsQuality('medium')).toBe(true);
		expect(isGraphicsQuality('high')).toBe(true);
		expect(isGraphicsQuality('ultra')).toBe(false);
		expect(loadGraphicsQuality()).toBe('medium');
	});
});
