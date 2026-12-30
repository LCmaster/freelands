import { describe, expect, it } from 'vitest';
import {
	CLOSE_ZOOM_FOCUS_LIFT,
	CLOSE_ZOOM_POLAR_ANGLE,
	computeCameraBasePolar,
	computeZoomCurvePolar,
	computeZoomFocusLift,
	computeZoomProgress,
	smoothstepZoom
} from './camera-zoom-curve';

describe('camera-zoom-curve', () => {
	it('computes base polar angles accurately for authored stage camera offsets', () => {
		const coastalPolar = computeCameraBasePolar([-42, 46, 52]);
		expect(coastalPolar).toBeCloseTo(Math.acos(46 / Math.hypot(-42, 46, 52)), 6);
		expect(coastalPolar).toBeGreaterThan(0.85);
		expect(coastalPolar).toBeLessThan(1.05);

		const innPolar = computeCameraBasePolar([-26, 28, 30]);
		expect(innPolar).toBeCloseTo(Math.acos(28 / Math.hypot(-26, 28, 30)), 6);

		expect(computeCameraBasePolar([0, 0, 0])).toBeCloseTo(0.955, 6);
	});

	it('curves polar angle smoothly and monotonically from isometric to horizontal across zoom', () => {
		const basePolar = computeCameraBasePolar([-42, 46, 52]);
		const minZoom = 48;
		const maxZoom = 96;

		const atMin = computeZoomCurvePolar(basePolar, minZoom, minZoom, maxZoom);
		const atQuarter = computeZoomCurvePolar(basePolar, 60, minZoom, maxZoom);
		const atMid = computeZoomCurvePolar(basePolar, 72, minZoom, maxZoom);
		const atThreeQuarter = computeZoomCurvePolar(basePolar, 84, minZoom, maxZoom);
		const atMax = computeZoomCurvePolar(basePolar, maxZoom, minZoom, maxZoom);

		expect(atMin).toBeCloseTo(basePolar, 6);
		expect(atMax).toBeCloseTo(CLOSE_ZOOM_POLAR_ANGLE, 6);
		expect(atMid).toBeCloseTo(basePolar + (CLOSE_ZOOM_POLAR_ANGLE - basePolar) * 0.5, 6);

		// Monotonic increase toward horizontal
		expect(atMin).toBeLessThan(atQuarter);
		expect(atQuarter).toBeLessThan(atMid);
		expect(atMid).toBeLessThan(atThreeQuarter);
		expect(atThreeQuarter).toBeLessThan(atMax);

		// Smoothstep eases out near endpoints: first quarter moves less than middle quarter
		expect(atQuarter - atMin).toBeLessThan(atMid - atQuarter);
		expect(atMax - atThreeQuarter).toBeLessThan(atThreeQuarter - atMid);

		// Clamps outside [minZoom, maxZoom] and handles degenerate ranges
		expect(computeZoomCurvePolar(basePolar, 10, minZoom, maxZoom)).toBeCloseTo(basePolar, 6);
		expect(computeZoomCurvePolar(basePolar, 200, minZoom, maxZoom)).toBeCloseTo(
			CLOSE_ZOOM_POLAR_ANGLE,
			6
		);
		expect(computeZoomProgress(50, 48, 48)).toBe(0);
		expect(smoothstepZoom(-1)).toBe(0);
		expect(smoothstepZoom(2)).toBe(1);
	});

	it('lifts focus slightly only as the camera zooms in', () => {
		expect(computeZoomFocusLift(48, 48, 96)).toBeCloseTo(0, 6);
		expect(computeZoomFocusLift(72, 48, 96)).toBeCloseTo(CLOSE_ZOOM_FOCUS_LIFT * 0.5, 6);
		expect(computeZoomFocusLift(96, 48, 96)).toBeCloseTo(CLOSE_ZOOM_FOCUS_LIFT, 6);
	});
});
