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

export interface StagePresentationConfig {
	id: string;
	slug: string;
	bounds: StageBounds;
	visualAssetUrl?: string;
	hideAuthoredShells: boolean;
	backgroundColor: string;
	camera: StageCameraConfig;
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

/**
 * Authored Coastal Town Square presentation config.
 * Bounds match the authored `traversal.glb` Y-up AABB (not `visual.glb`'s oversized
 * [-400, 400] water plane).
 */
export const COASTAL_TOWN_SQUARE_CONFIG: StagePresentationConfig = {
	id: COASTAL_TOWN_SQUARE_STAGE_ID,
	slug: 'coastal_town_square',
	bounds: {
		minX: -51.3,
		maxX: 86.4,
		minZ: -75.6,
		maxZ: 47.86
	},
	visualAssetUrl: '/api/stages/coastal_town_square/visual.glb',
	hideAuthoredShells: true,
	backgroundColor: '#c8e2f5',
	camera: {
		offset: [-42, 46, 52],
		viewSpan: 44,
		near: 0.5,
		far: 600,
		minZoom: 4,
		maxZoom: 45,
		shadowExtent: 75
	}
};

const REGISTERED_STAGES: StagePresentationConfig[] = [
	COASTAL_TOWN_SQUARE_CONFIG,
	makeLegacyStageConfig('11111111-1111-4111-8111-111111111111', 'town_square', 40),
	makeLegacyStageConfig('22222222-2222-4222-8222-222222222222', 'inn', 20),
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
		camera
	};
}
