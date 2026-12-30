/**
 * Polar angle (radians from +Y vertical) reached at maximum zoom-in.
 * ~75.6° from vertical => ~14.4° above horizontal for a hero-level close view.
 */
export const CLOSE_ZOOM_POLAR_ANGLE = 1.32;

/**
 * Additional vertical focus offset (meters) applied at maximum zoom-in so the
 * character remains comfortably framed as the camera tilts toward horizontal.
 */
export const CLOSE_ZOOM_FOCUS_LIFT = 0.22;

const FALLBACK_BASE_POLAR = 0.955;

function clamp(v: number, min: number, max: number): number {
	return Math.min(max, Math.max(min, v));
}

export function computeCameraBasePolar(offset: readonly [number, number, number]): number {
	const len = Math.hypot(offset[0], offset[1], offset[2]);
	if (!Number.isFinite(len) || len <= 1e-6) {
		return FALLBACK_BASE_POLAR;
	}
	return Math.acos(clamp(offset[1] / len, -1, 1));
}

export function computeZoomProgress(zoom: number, minZoom: number, maxZoom: number): number {
	const span = maxZoom - minZoom;
	if (!Number.isFinite(span) || span <= 1e-6) {
		return 0;
	}
	return clamp((zoom - minZoom) / span, 0, 1);
}

export function smoothstepZoom(t: number): number {
	const u = clamp(t, 0, 1);
	return u * u * (3 - 2 * u);
}

export function computeZoomCurvePolar(
	basePolar: number,
	zoom: number,
	minZoom: number,
	maxZoom: number,
	closePolar: number = CLOSE_ZOOM_POLAR_ANGLE
): number {
	const targetClose = Math.max(basePolar, closePolar);
	const eased = smoothstepZoom(computeZoomProgress(zoom, minZoom, maxZoom));
	return basePolar + (targetClose - basePolar) * eased;
}

export function computeZoomFocusLift(zoom: number, minZoom: number, maxZoom: number): number {
	return CLOSE_ZOOM_FOCUS_LIFT * smoothstepZoom(computeZoomProgress(zoom, minZoom, maxZoom));
}
