import { normalizeStageBounds, type StageBounds } from './stage-registry';
import type { EntitySnapshot } from './types';

export interface PendingApproach {
	targetId: string;
	action: string;
	lastDest: { x: number; z: number };
	lastMoveAt: number;
}

export type ApproachCommand =
	| { type: 'none' }
	| { type: 'move'; x: number; z: number }
	| { type: 'interact'; action: string; targetId: string };

const STOP_DISTANCE_FACTOR = 0.65;
const REPATH_DISTANCE_FACTOR = 0.8;
const REPATH_THROTTLE_MS = 250;

export function distanceXZ(a: { x: number; z: number }, b: { x: number; z: number }): number {
	return Math.hypot(a.x - b.x, a.z - b.z);
}

export function triggerRangeFor(range: number): number {
	return Math.min(range * 0.9, Math.max(range * 0.5, range - 0.25));
}

function roundCoord(value: number, min: number, max: number): number {
	return Number(Math.max(min, Math.min(max, value)).toFixed(2));
}

export function computeApproachPoint(
	localPos: { x: number; z: number },
	targetPos: { x: number; z: number },
	range: number,
	stageBounds: StageBounds | number
): { x: number; z: number } {
	const bounds = normalizeStageBounds(stageBounds);
	const dx = targetPos.x - localPos.x;
	const dz = targetPos.z - localPos.z;
	const dist = Math.hypot(dx, dz);
	const stopDist = range * STOP_DISTANCE_FACTOR;

	let destX = targetPos.x;
	let destZ = targetPos.z;
	if (dist > stopDist && dist > 0.001) {
		const scale = (dist - stopDist) / dist;
		destX = localPos.x + dx * scale;
		destZ = localPos.z + dz * scale;
	}

	return {
		x: roundCoord(destX, bounds.minX, bounds.maxX),
		z: roundCoord(destZ, bounds.minZ, bounds.maxZ)
	};
}

export class ApproachController {
	private pending: PendingApproach | null = null;

	get targetId(): string {
		return this.pending?.targetId ?? '';
	}

	cancel(): void {
		this.pending = null;
	}

	startOrInteract(
		localEntity: EntitySnapshot | undefined,
		target: EntitySnapshot,
		stageBounds: StageBounds | number,
		now = performance.now()
	): ApproachCommand {
		if (!target.interactable || (target.health && target.health.current <= 0)) {
			return { type: 'none' };
		}
		if (!localEntity) {
			this.pending = null;
			return { type: 'none' };
		}

		if (distanceXZ(localEntity.position, target.position) <= target.interactable.range) {
			this.pending = null;
			return {
				type: 'interact',
				action: target.interactable.action,
				targetId: target.id
			};
		}

		const dest = computeApproachPoint(
			localEntity.position,
			target.position,
			target.interactable.range,
			stageBounds
		);
		this.pending = {
			targetId: target.id,
			action: target.interactable.action,
			lastDest: dest,
			lastMoveAt: now
		};
		return { type: 'move', x: dest.x, z: dest.z };
	}

	evaluate(
		localEntity: EntitySnapshot | undefined,
		entities: EntitySnapshot[],
		interactive: boolean,
		stageBounds: StageBounds | number,
		now = performance.now()
	): ApproachCommand {
		if (!this.pending) {
			return { type: 'none' };
		}
		if (!interactive || !localEntity) {
			this.pending = null;
			return { type: 'none' };
		}

		const target = entities.find((e) => e.id === this.pending!.targetId);
		if (
			!target ||
			!target.interactable ||
			(target.health && target.health.current <= 0) ||
			target.interactable.action !== this.pending.action
		) {
			this.pending = null;
			return { type: 'none' };
		}

		const dist = distanceXZ(localEntity.position, target.position);
		if (dist <= triggerRangeFor(target.interactable.range)) {
			const { action, targetId } = this.pending;
			this.pending = null;
			return { type: 'interact', action, targetId };
		}

		const drift = distanceXZ(this.pending.lastDest, target.position);
		if (
			drift > target.interactable.range * REPATH_DISTANCE_FACTOR &&
			now - this.pending.lastMoveAt >= REPATH_THROTTLE_MS
		) {
			const dest = computeApproachPoint(
				localEntity.position,
				target.position,
				target.interactable.range,
				stageBounds
			);
			this.pending.lastDest = dest;
			this.pending.lastMoveAt = now;
			return { type: 'move', x: dest.x, z: dest.z };
		}

		return { type: 'none' };
	}
}
