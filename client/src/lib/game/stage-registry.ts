import type { LoadStagePayload, StagePresentationPayload } from '#lib/protocol/index.ts';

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

function defaultCameraFor(size: number): StageCameraConfig {
	return {
		offset: [35, 35, 35],
		viewSpan: size * 0.85,
		near: 0.1,
		far: 250,
		minZoom: 48,
		maxZoom: 96,
		shadowExtent: size
	};
}

function makeDefaultStageConfig(id: string, slug: string, size: number): StagePresentationConfig {
	return {
		id,
		slug,
		bounds: stageBoundsFromSize(size),
		visualAssetUrl: undefined,
		hideAuthoredShells: false,
		backgroundColor: '#dbeafe',
		camera: defaultCameraFor(size)
	};
}

export const DEFAULT_STAGE_CONFIG: StagePresentationConfig = makeDefaultStageConfig(
	'',
	'default',
	40
);

export const COASTAL_TOWN_SQUARE_STAGE_ID = '11111111-1111-4111-8111-111111111112';
export const INN_STAGE_ID = '22222222-2222-4222-8222-222222222222';

/**
 * Minimal fallback bounds for legacy procedural stages that do not yet carry
 * authored `presentation` or `bounds` metadata in `stage.json`.
 * Authored stages define all camera, lighting, atmosphere, and background settings in `stage.json`.
 */
const LEGACY_FALLBACK_STAGES: StagePresentationConfig[] = [
	makeDefaultStageConfig('11111111-1111-4111-8111-111111111111', 'town_square', 40),
	makeDefaultStageConfig('55555555-5555-4555-8555-555555555555', 'outfitter', 20),
	makeDefaultStageConfig('66666666-6666-4666-8666-666666666666', 'contemplation_hall', 24),
	makeDefaultStageConfig('33333333-3333-4333-8333-333333333333', 'inn_cellar', 20),
	makeDefaultStageConfig('a83e9f21-6d42-4b87-9c31-2f5e8a71d604', 'town_skirt_forest', 40),
	makeDefaultStageConfig('44444444-4444-4444-8444-444444444444', 'forest', 40)
];

const stagesBySlug = new Map<string, StagePresentationConfig>();
const stagesById = new Map<string, StagePresentationConfig>();

for (const cfg of LEGACY_FALLBACK_STAGES) {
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

function mapLighting(
	raw: StagePresentationPayload['lighting']
): StageLightingConfig | undefined {
	if (!raw) return undefined;
	return {
		...(raw.hemisphere_sky !== undefined ? { hemisphereSky: raw.hemisphere_sky } : {}),
		...(raw.hemisphere_ground !== undefined ? { hemisphereGround: raw.hemisphere_ground } : {}),
		...(raw.hemisphere_intensity !== undefined
			? { hemisphereIntensity: raw.hemisphere_intensity }
			: {}),
		...(raw.directional_color !== undefined ? { directionalColor: raw.directional_color } : {}),
		...(raw.directional_intensity !== undefined
			? { directionalIntensity: raw.directional_intensity }
			: {}),
		...(raw.directional_offset !== undefined ? { directionalOffset: raw.directional_offset } : {}),
		...(raw.point_lights !== undefined
			? {
					pointLights: raw.point_lights.map((pl) => ({
						position: pl.position,
						color: pl.color,
						intensity: pl.intensity,
						...(pl.distance !== undefined ? { distance: pl.distance } : {}),
						...(pl.decay !== undefined ? { decay: pl.decay } : {})
					}))
				}
			: {})
	};
}

function mapAtmosphere(
	raw: StagePresentationPayload['atmosphere']
): StageAtmosphereConfig | undefined {
	if (!raw) return undefined;
	return {
		...(raw.tone_mapping_exposure !== undefined
			? { toneMappingExposure: raw.tone_mapping_exposure }
			: {}),
		...(raw.environment_intensity !== undefined
			? { environmentIntensity: raw.environment_intensity }
			: {}),
		...(raw.fog !== undefined ? { fog: { ...raw.fog } } : {}),
		...(raw.bloom !== undefined ? { bloom: { ...raw.bloom } } : {})
	};
}

export function resolveStagePresentation(
	payload: LoadStagePayload,
	apiBaseUrl?: string
): StagePresentationConfig {
	const base =
		(payload.stage_slug ? stagesBySlug.get(payload.stage_slug) : undefined) ??
		stagesById.get(payload.stage_id) ??
		DEFAULT_STAGE_CONFIG;
	const p = payload.presentation;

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
	const hideAuthoredShells =
		p?.hide_authored_shells ?? (hasOverrideVisual ? true : base.hideAuthoredShells);

	const { maxSpan } = boundsSpan(bounds);
	const fallbackCamera: StageCameraConfig =
		hasOverrideVisual && !base.visualAssetUrl
			? {
					...base.camera,
					far: Math.max(base.camera.far, maxSpan * 4, 600),
					shadowExtent: Math.max(base.camera.shadowExtent, Math.ceil(maxSpan * 0.6))
				}
			: base.camera;

	const camera: StageCameraConfig = p?.camera
		? {
				offset: p.camera.offset ?? fallbackCamera.offset,
				viewSpan: p.camera.view_span ?? fallbackCamera.viewSpan,
				near: p.camera.near ?? fallbackCamera.near,
				far: p.camera.far ?? fallbackCamera.far,
				minZoom: p.camera.min_zoom ?? fallbackCamera.minZoom,
				maxZoom: p.camera.max_zoom ?? fallbackCamera.maxZoom,
				shadowExtent: p.camera.shadow_extent ?? fallbackCamera.shadowExtent
			}
		: fallbackCamera;

	return {
		id: payload.stage_id,
		slug: payload.stage_slug ?? base.slug,
		bounds,
		visualAssetUrl,
		hideAuthoredShells,
		backgroundColor: p?.background_color ?? base.backgroundColor,
		camera,
		lighting: mapLighting(p?.lighting) ?? base.lighting,
		atmosphere: mapAtmosphere(p?.atmosphere) ?? base.atmosphere
	};
}
