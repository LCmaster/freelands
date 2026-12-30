export type GraphicsQuality = 'low' | 'medium' | 'high';

export const DEFAULT_GRAPHICS_QUALITY: GraphicsQuality = 'medium';
export const GRAPHICS_QUALITY_STORAGE_KEY = 'freelands:graphics-quality';

export interface GraphicsPresetConfig {
	quality: GraphicsQuality;
	label: string;
	maxDpr: number;
	shadowsEnabled: boolean;
	shadowMapSize: number;
	shadowExtent: number;
	bloomEnabled: boolean;
	shadowCastEnvironmentProps: boolean;
	maxAnimDistance: number;
}

export const GRAPHICS_PRESETS: Record<GraphicsQuality, GraphicsPresetConfig> = {
	low: {
		quality: 'low',
		label: 'Low',
		maxDpr: 1.0,
		shadowsEnabled: false,
		shadowMapSize: 512,
		shadowExtent: 24,
		bloomEnabled: false,
		shadowCastEnvironmentProps: false,
		maxAnimDistance: 26
	},
	medium: {
		quality: 'medium',
		label: 'Medium',
		maxDpr: 1.25,
		shadowsEnabled: true,
		shadowMapSize: 1024,
		shadowExtent: 30,
		bloomEnabled: false,
		shadowCastEnvironmentProps: false,
		maxAnimDistance: 45
	},
	high: {
		quality: 'high',
		label: 'High',
		maxDpr: 1.5,
		shadowsEnabled: true,
		shadowMapSize: 2048,
		shadowExtent: 42,
		bloomEnabled: true,
		shadowCastEnvironmentProps: true,
		maxAnimDistance: 80
	}
};

export const GRAPHICS_QUALITY_ORDER: readonly GraphicsQuality[] = ['low', 'medium', 'high'];

export function isGraphicsQuality(value: unknown): value is GraphicsQuality {
	return value === 'low' || value === 'medium' || value === 'high';
}

export function getGraphicsPreset(quality: GraphicsQuality): GraphicsPresetConfig {
	return GRAPHICS_PRESETS[quality] ?? GRAPHICS_PRESETS[DEFAULT_GRAPHICS_QUALITY];
}

export function loadGraphicsQuality(): GraphicsQuality {
	if (typeof window === 'undefined' || !window.localStorage) {
		return DEFAULT_GRAPHICS_QUALITY;
	}
	try {
		const raw = window.localStorage.getItem(GRAPHICS_QUALITY_STORAGE_KEY);
		return isGraphicsQuality(raw) ? raw : DEFAULT_GRAPHICS_QUALITY;
	} catch {
		return DEFAULT_GRAPHICS_QUALITY;
	}
}

export function saveGraphicsQuality(quality: GraphicsQuality): void {
	if (typeof window === 'undefined' || !window.localStorage) {
		return;
	}
	try {
		window.localStorage.setItem(GRAPHICS_QUALITY_STORAGE_KEY, quality);
	} catch {
		// Ignore storage quota / private-mode errors.
	}
}
