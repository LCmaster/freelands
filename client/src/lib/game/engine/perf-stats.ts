export interface PerfStatsSnapshot {
	fps: number;
	frameMs: number;
	drawCalls: number;
	triangles: number;
	activeAnimators: number;
	totalCharacters: number;
	clickToMoveRttMs: number | null;
}

export interface PerfFrameInput {
	frameMs: number;
	drawCalls: number;
	triangles: number;
	activeAnimators: number;
	totalCharacters: number;
	nowMs?: number;
}

const EMIT_INTERVAL_MS = 250;
const MOVE_DETECT_DIST_SQ = 0.04 * 0.04;
const MOVE_CLICK_TIMEOUT_MS = 5000;

export class PerfMonitor {
	private emaFrameMs = 0;
	private lastEmitMs = -Infinity;
	private pendingClickAtMs: number | null = null;
	private pendingClickPos: { x: number; z: number } | null = null;
	private lastClickToMoveRttMs: number | null = null;

	get clickToMoveRttMs(): number | null {
		return this.lastClickToMoveRttMs;
	}

	reset(): void {
		this.emaFrameMs = 0;
		this.lastEmitMs = -Infinity;
		this.pendingClickAtMs = null;
		this.pendingClickPos = null;
		this.lastClickToMoveRttMs = null;
	}

	markMoveClick(pos: { x: number; z: number } | null, nowMs = performance.now()): void {
		if (!pos) return;
		this.pendingClickAtMs = nowMs;
		this.pendingClickPos = { x: pos.x, z: pos.z };
	}

	checkPlayerMoved(
		pos: { x: number; z: number } | null | undefined,
		nowMs = performance.now()
	): void {
		if (this.pendingClickAtMs === null || !this.pendingClickPos) return;
		const elapsed = nowMs - this.pendingClickAtMs;
		if (elapsed > MOVE_CLICK_TIMEOUT_MS) {
			this.pendingClickAtMs = null;
			this.pendingClickPos = null;
			return;
		}
		if (!pos) return;
		const dx = pos.x - this.pendingClickPos.x;
		const dz = pos.z - this.pendingClickPos.z;
		if (dx * dx + dz * dz >= MOVE_DETECT_DIST_SQ) {
			this.lastClickToMoveRttMs = Math.round(elapsed);
			this.pendingClickAtMs = null;
			this.pendingClickPos = null;
		}
	}

	recordFrame(
		input: PerfFrameInput,
		onSnapshot?: (snapshot: PerfStatsSnapshot) => void
	): PerfStatsSnapshot | null {
		const clampedMs = Math.max(0.1, Math.min(250, input.frameMs));
		this.emaFrameMs = this.emaFrameMs === 0 ? clampedMs : this.emaFrameMs * 0.88 + clampedMs * 0.12;
		const nowMs = input.nowMs ?? performance.now();

		if (nowMs - this.lastEmitMs < EMIT_INTERVAL_MS) {
			return null;
		}
		this.lastEmitMs = nowMs;

		const snapshot: PerfStatsSnapshot = {
			fps: Math.round(1000 / this.emaFrameMs),
			frameMs: Number(this.emaFrameMs.toFixed(1)),
			drawCalls: input.drawCalls,
			triangles: input.triangles,
			activeAnimators: input.activeAnimators,
			totalCharacters: input.totalCharacters,
			clickToMoveRttMs: this.lastClickToMoveRttMs
		};
		onSnapshot?.(snapshot);
		return snapshot;
	}
}
