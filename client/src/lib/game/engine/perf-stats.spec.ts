import { describe, expect, it } from 'vitest';
import { PerfMonitor } from './perf-stats';

describe('PerfMonitor', () => {
	it('throttles snapshot emission to 250ms and computes smoothed fps', () => {
		const monitor = new PerfMonitor();
		const emitted: number[] = [];

		const first = monitor.recordFrame(
			{
				frameMs: 16.6,
				drawCalls: 42,
				triangles: 120000,
				activeAnimators: 4,
				totalCharacters: 13,
				nowMs: 100
			},
			(s) => emitted.push(s.fps)
		);
		expect(first).not.toBeNull();
		expect(first!.fps).toBe(60);

		const throttled = monitor.recordFrame(
			{
				frameMs: 33.3,
				drawCalls: 42,
				triangles: 120000,
				activeAnimators: 4,
				totalCharacters: 13,
				nowMs: 200
			},
			(s) => emitted.push(s.fps)
		);
		expect(throttled).toBeNull();

		const second = monitor.recordFrame(
			{
				frameMs: 16.6,
				drawCalls: 45,
				triangles: 125000,
				activeAnimators: 5,
				totalCharacters: 13,
				nowMs: 360
			},
			(s) => emitted.push(s.fps)
		);
		expect(second).not.toBeNull();
		expect(emitted).toHaveLength(2);
	});

	it('measures click-to-move latency on first movement past threshold', () => {
		const monitor = new PerfMonitor();
		monitor.markMoveClick({ x: 0, z: 0 }, 1000);
		monitor.checkPlayerMoved({ x: 0.01, z: 0.01 }, 1050);
		expect(monitor.clickToMoveRttMs).toBeNull();

		monitor.checkPlayerMoved({ x: 0.12, z: 0 }, 1140);
		expect(monitor.clickToMoveRttMs).toBe(140);
	});

	it('expires stale move click timestamps after timeout', () => {
		const monitor = new PerfMonitor();
		monitor.markMoveClick({ x: 0, z: 0 }, 1000);
		monitor.checkPlayerMoved({ x: 5, z: 5 }, 7000);
		expect(monitor.clickToMoveRttMs).toBeNull();
	});
});
