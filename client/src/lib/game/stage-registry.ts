import type { LoadStagePayload } from '#lib/protocol/index.ts';

export interface StageBounds {
	minX: number;
	maxX: number;
	minZ: number;
	maxZ: number;
}

export interface StageCameraConfig {
	offset: [number, number, number];
	viewSpan: number;
	near: number;
	far: number;
	minZoom: number;
	maxZoom: number;
	shadowExtent: number;
}

export interface StagePointLightConfig {
	position: [number, number, number];
	color: string;
	intensity: number;
	distance?: number;
	decay?: number;
}

export interface StageLightingConfig {
	hemisphereSky?: string;
	hemisphereGround?: string;
	hemisphereIntensity?: number;
	directionalColor?: string;
	directionalIntensity?: number;
	directionalOffset?: [number, number, number];
	pointLights?: StagePointLightConfig[];
}

export interface StageBloomConfig {
	enabled: boolean;
	threshold: number;
	strength: number;
	radius: number;
}

export interface StageFogConfig {
	color: string;
	near: number;
	far: number;
}

export interface StageAtmosphereConfig {
	toneMappingExposure?: number;
	environmentIntensity?: number;
	fog?: StageFogConfig;
	bloom?: StageBloomConfig;
}

export interface StagePresentationConfig {
	id: string;
	slug: string;
	bounds: StageBounds;
	visualAssetUrl?: string;
	hideAuthoredShells: boolean;
	backgroundColor: string;
	camera: StageCameraConfig;
	lighting?: StageLightingConfig;
	atmosphere?: StageAtmosphereConfig;
}

export function stageBoundsFromSize(size: number): StageBounds {
	return {
		minX: 0,
		maxX: size,
		minZ: 0,
		maxZ: size
	};
}

export function normalizeStageBounds(boundsOrSize: StageBounds | number): StageBounds {
	return typeof boundsOrSize === 'number' ? stageBoundsFromSize(boundsOrSize) : boundsOrSize;
}

export function boundsCenter(bounds: StageBounds): { x: number; z: number } {
	return {
		x: (bounds.minX + bounds.maxX) * 0.5,
		z: (bounds.minZ + bounds.maxZ) * 0.5
	};
}

export function boundsSpan(bounds: StageBounds): {
	width: number;
	depth: number;
	maxSpan: number;
} {
	const width = bounds.maxX - bounds.minX;
	const depth = bounds.maxZ - bounds.minZ;
	return {
		width,
		depth,
		maxSpan: Math.max(width, depth)
	};
}

function legacyCameraFor(size: number): StageCameraConfig {
	return {
		offset: [35, 35, 35],
		viewSpan: size * 0.85,
		near: 0.1,
		far: 250,
		minZoom: 6,
		maxZoom: 45,
		shadowExtent: size
	};
}

function makeLegacyStageConfig(id: string, slug: string, size: number): StagePresentationConfig {
	return {
		id,
		slug,
		bounds: stageBoundsFromSize(size),
		visualAssetUrl: undefined,
		hideAuthoredShells: false,
		backgroundColor: '#dbeafe',
		camera: legacyCameraFor(size)
	};
}

export const DEFAULT_STAGE_CONFIG: StagePresentationConfig = makeLegacyStageConfig(
	'',
	'default',
	40
);

export const COASTAL_TOWN_SQUARE_STAGE_ID = '11111111-1111-4111-8111-111111111112';
export const INN_STAGE_ID = '22222222-2222-4222-8222-222222222222';

/**
 * Authored Coastal Town Square presentation config.
 * Bounds match the authored `traversal.glb` Y-up AABB (not `visual.glb`'s ocean plane).
 */
export const COASTAL_TOWN_SQUARE_CONFIG: StagePresentationConfig = {
	id: COASTAL_TOWN_SQUARE_STAGE_ID,
	slug: 'coastal_town_square',
	bounds: {
		minX: -25.5,
		maxX: 39.5,
		minZ: -41.5,
		maxZ: 21.5
	},
	visualAssetUrl: '/api/stages/coastal_town_square/visual.glb',
	hideAuthoredShells: true,
	backgroundColor: '#a9d2ee',
	camera: {
		offset: [-42, 46, 52],
		viewSpan: 46,
		near: 0.5,
		far: 600,
		minZoom: 5,
		maxZoom: 48,
		shadowExtent: 72
	},
	lighting: {
		hemisphereSky: '#cbe6ff',
		hemisphereGround: '#596b3b',
		hemisphereIntensity: 0.72,
		directionalColor: '#ffe4b8',
		directionalIntensity: 2.15,
		directionalOffset: [-40, 38, 34],
		pointLights: [
			{ position: [0.0, 5.2, -6.0], color: '#ffbb66', intensity: 10, distance: 16, decay: 1.5 },
			{ position: [-16.5, 5.4, -6.2], color: '#ffaa4d', intensity: 9, distance: 14, decay: 1.5 },
			{ position: [0.0, 3.0, 19.5], color: '#ffb45c', intensity: 9, distance: 14, decay: 1.5 },
			{ position: [37.5, 3.0, -2.0], color: '#ffb45c', intensity: 9, distance: 14, decay: 1.5 }
		]
	},
	atmosphere: {
		toneMappingExposure: 1.06,
		environmentIntensity: 0.42,
		fog: {
			color: '#bddcf0',
			near: 120,
			far: 280
		},
		bloom: {
			enabled: true,
			threshold: 1.05,
			strength: 0.32,
			radius: 0.42
		}
	}
};

/**
 * Authored stylized cutaway Inn interior presentation config.
 * Uses a dark warm diorama void, SW isometric camera matching the cutaway opening,
 * and warm practical point lights for the hearth, chandelier, bar, cellar arch, and mezzanine.
 */
export const INN_STAGE_CONFIG: StagePresentationConfig = {
	id: INN_STAGE_ID,
	slug: 'inn',
	bounds: {
		minX: -11.8,
		maxX: 11.8,
		minZ: -10.8,
		maxZ: 10.8
	},
	visualAssetUrl: '/api/stages/inn/visual.glb',
	hideAuthoredShells: true,
	backgroundColor: '#1c1917',
	camera: {
		offset: [-26, 28, 30],
		viewSpan: 26,
		near: 0.5,
		far: 300,
		minZoom: 6,
		maxZoom: 48,
		shadowExtent: 26
	},
	lighting: {
		hemisphereSky: '#fde8cc',
		hemisphereGround: '#3d281c',
		hemisphereIntensity: 0.65,
		directionalColor: '#dbeafe',
		directionalIntensity: 0.72,
		directionalOffset: [-18, 28, 20],
		pointLights: [
			{ position: [-7.8, 1.6, -9.0], color: '#ff7b1c', intensity: 28, distance: 18, decay: 1.4 },
			{ position: [-5.5, 2.5, -5.2], color: '#ff9e3d', intensity: 12, distance: 15, decay: 1.4 },
			{ position: [-1.6, 5.0, 1.0], color: '#ffb85c', intensity: 22, distance: 22, decay: 1.4 },
			{ position: [0.9, 2.5, -6.4], color: '#ffa63b', intensity: 14, distance: 14, decay: 1.4 },
			{ position: [10.2, 2.4, 5.8], color: '#ff9633', intensity: 11, distance: 12, decay: 1.4 },
			{ position: [1.6, 5.0, -9.2], color: '#ffaa44', intensity: 11, distance: 14, decay: 1.4 },
			{ position: [10.2, 5.0, -5.0], color: '#ffaa44', intensity: 11, distance: 14, decay: 1.4 },
			{ position: [0.0, 2.6, 9.8], color: '#ffb04d', intensity: 9, distance: 12, decay: 1.4 }
		]
	},
	atmosphere: {
		toneMappingExposure: 1.05,
		environmentIntensity: 0.22,
		bloom: {
			enabled: true,
			threshold: 1.05,
			strength: 0.28,
			radius: 0.38
		}
	}
};

const REGISTERED_STAGES: StagePresentationConfig[] = [
	COASTAL_TOWN_SQUARE_CONFIG,
	INN_STAGE_CONFIG,
	makeLegacyStageConfig('11111111-1111-4111-8111-111111111111', 'town_square', 40),
	makeLegacyStageConfig('55555555-5555-4555-8555-555555555555', 'outfitter', 20),
	makeLegacyStageConfig('66666666-6666-4666-8666-666666666666', 'contemplation_hall', 24),
	makeLegacyStageConfig('33333333-3333-4333-8333-333333333333', 'inn_cellar', 20),
	makeLegacyStageConfig('a83e9f21-6d42-4b87-9c31-2f5e8a71d604', 'town_skirt_forest', 40),
	makeLegacyStageConfig('44444444-4444-4444-8444-444444444444', 'forest', 40)
];

const stagesBySlug = new Map<string, StagePresentationConfig>();
const stagesById = new Map<string, StagePresentationConfig>();

for (const cfg of REGISTERED_STAGES) {
	stagesBySlug.set(cfg.slug, cfg);
	stagesById.set(cfg.id, cfg);
}

export function resolveVisualAssetUrl(
	raw: string | undefined,
	apiBaseUrl?: string
): string | undefined {
	if (!raw) return undefined;
	if (raw.startsWith('/api/') && apiBaseUrl) {
		try {
			return new URL(raw, new URL(apiBaseUrl).origin).toString();
		} catch {
			return raw;
		}
	}
	return raw;
}

export function resolveStagePresentation(
	payload: LoadStagePayload,
	apiBaseUrl?: string
): StagePresentationConfig {
	const base =
		(payload.stage_slug ? stagesBySlug.get(payload.stage_slug) : undefined) ??
		stagesById.get(payload.stage_id) ??
		DEFAULT_STAGE_CONFIG;

	const bounds: StageBounds = payload.bounds
		? {
				minX: payload.bounds.min_x,
				maxX: payload.bounds.max_x,
				minZ: payload.bounds.min_z,
				maxZ: payload.bounds.max_z
			}
		: base.bounds;

	const visualAssetUrl = resolveVisualAssetUrl(
		payload.visual_asset ?? base.visualAssetUrl,
		apiBaseUrl
	);
	const hasOverrideVisual = Boolean(payload.visual_asset);
	const hideAuthoredShells = hasOverrideVisual ? true : base.hideAuthoredShells;

	const { maxSpan } = boundsSpan(bounds);
	const camera: StageCameraConfig =
		hasOverrideVisual && !base.visualAssetUrl
			? {
					...base.camera,
					far: Math.max(base.camera.far, maxSpan * 4, 600),
					shadowExtent: Math.max(base.camera.shadowExtent, Math.ceil(maxSpan * 0.6))
				}
			: base.camera;

	return {
		id: payload.stage_id,
		slug: payload.stage_slug ?? base.slug,
		bounds,
		visualAssetUrl,
		hideAuthoredShells,
		backgroundColor: base.backgroundColor,
		camera,
		lighting: base.lighting,
		atmosphere: base.atmosphere
	};
}
