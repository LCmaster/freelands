import { describe, expect, it } from 'vitest';
import { ApproachController, distanceXZ, triggerRangeFor } from './approach';
import type { EntitySnapshot } from './types';

function makeEntity(
	id: string,
	x: number,
	z: number,
	opts: {
		action?: string;
		label?: string;
		range?: number;
		health?: { current: number; maximum: number };
	} = {}
): EntitySnapshot {
	return {
		id,
		kind: opts.action ? 'npc' : 'player',
		position: { x, y: 0, z },
		rotation: { x: 0, y: 0, z: 0, w: 1 },
		...(opts.health ? { health: opts.health } : {}),
		...(opts.action
			? {
					interactable: {
						action: opts.action,
						label: opts.label ?? 'Interact',
						range: opts.range ?? 3.5
					}
				}
			: {})
	};
}

describe('ApproachController', () => {
	const stageSize = 40;

	it('interacts immediately when target is already within range', () => {
		const controller = new ApproachController();
		const player = makeEntity('player-1', 10, 10);
		const npc = makeEntity('npc-1', 12, 10, { action: 'npc.talk', range: 3.5 });

		const cmd = controller.startOrInteract(player, npc, stageSize, 1000);

		expect(cmd).toEqual({
			type: 'interact',
			action: 'npc.talk',
			targetId: 'npc-1'
		});
		expect(controller.targetId).toBe('');
	});

	it('starts approach move clamped to stage bounds when target is out of range', () => {
		const controller = new ApproachController();
		const player = makeEntity('player-1', 10, 10);
		const door = makeEntity('door-1', 20, 10, { action: 'door.open', range: 3.5 });

		const cmd = controller.startOrInteract(player, door, stageSize, 1000);

		// stopDist = 3.5 * 0.65 = 2.275 -> 20 - 2.275 = 17.725 -> 17.73
		expect(cmd).toEqual({
			type: 'move',
			x: 17.73,
			z: 10
		});
		expect(controller.targetId).toBe('door-1');

		// Clamps out-of-bounds target edge cases to [0, stageSize].
		const edgePlayer = makeEntity('player-1', 1, 1);
		const edgeTarget = makeEntity('npc-edge', 45, -5, { action: 'npc.talk', range: 2 });
		const clampedCmd = controller.startOrInteract(edgePlayer, edgeTarget, stageSize, 1000);
		expect(clampedCmd.type).toBe('move');
		if (clampedCmd.type === 'move') {
			expect(clampedCmd.x).toBeGreaterThanOrEqual(0);
			expect(clampedCmd.x).toBeLessThanOrEqual(stageSize);
			expect(clampedCmd.z).toBeGreaterThanOrEqual(0);
			expect(clampedCmd.z).toBeLessThanOrEqual(stageSize);
		}
	});

	it('waits until player reaches triggerRange then fires interact exactly once', () => {
		const controller = new ApproachController();
		const door = makeEntity('door-1', 20, 10, { action: 'door.open', range: 3.5 });
		let player = makeEntity('player-1', 10, 10);

		const startCmd = controller.startOrInteract(player, door, stageSize, 1000);
		expect(startCmd.type).toBe('move');

		// Still outside triggerRange (~3.15).
		player = makeEntity('player-1', 16.5, 10);
		expect(controller.evaluate(player, [player, door], true, stageSize, 1100)).toEqual({
			type: 'none'
		});
		expect(controller.targetId).toBe('door-1');

		// Inside triggerRange (<= 3.15).
		const arrivalX = 20 - triggerRangeFor(3.5) + 0.1;
		player = makeEntity('player-1', arrivalX, 10);
		expect(controller.evaluate(player, [player, door], true, stageSize, 1200)).toEqual({
			type: 'interact',
			action: 'door.open',
			targetId: 'door-1'
		});
		expect(controller.targetId).toBe('');

		// Subsequent snapshots do not re-fire.
		expect(controller.evaluate(player, [player, door], true, stageSize, 1300)).toEqual({
			type: 'none'
		});
	});

	it('re-paths toward a moving target with 250ms throttle when it drifts away', () => {
		const controller = new ApproachController();
		const player = makeEntity('player-1', 10, 10);
		let rat = makeEntity('rat-1', 20, 10, {
			action: 'target.attack',
			range: 3.5,
			health: { current: 15, maximum: 15 }
		});

		const startCmd = controller.startOrInteract(player, rat, stageSize, 1000);
		expect(startCmd).toEqual({ type: 'move', x: 17.73, z: 10 });

		// Rat moves > 3.5 * 0.8 (2.8) from lastDest (17.73, 10) -> e.g. to (22, 10).
		rat = makeEntity('rat-1', 22, 10, {
			action: 'target.attack',
			range: 3.5,
			health: { current: 15, maximum: 15 }
		});

		// Throttled before 250ms.
		expect(controller.evaluate(player, [player, rat], true, stageSize, 1200)).toEqual({
			type: 'none'
		});

		// Re-paths at >= 250ms.
		const repathCmd = controller.evaluate(player, [player, rat], true, stageSize, 1260);
		expect(repathCmd.type).toBe('move');
		if (repathCmd.type === 'move') {
			expect(distanceXZ(repathCmd, rat.position)).toBeCloseTo(3.5 * 0.65, 1);
		}
	});

	it('does not trigger interaction after explicit cancel()', () => {
		const controller = new ApproachController();
		const door = makeEntity('door-1', 20, 10, { action: 'door.open', range: 3.5 });
		let player = makeEntity('player-1', 10, 10);

		controller.startOrInteract(player, door, stageSize, 1000);
		controller.cancel();
		expect(controller.targetId).toBe('');

		player = makeEntity('player-1', 19, 10);
		expect(controller.evaluate(player, [player, door], true, stageSize, 1200)).toEqual({
			type: 'none'
		});
	});

	it('cancels automatically when target becomes invalid, dies, changes action, or scene becomes non-interactive', () => {
		const controller = new ApproachController();
		const player = makeEntity('player-1', 10, 10);
		const closePlayer = makeEntity('player-1', 19, 10);

		const start = (target: EntitySnapshot) => {
			controller.startOrInteract(player, target, stageSize, 1000);
			expect(controller.targetId).toBe(target.id);
		};

		// 1. Non-interactive (e.g. player died or disconnected).
		const door = makeEntity('door-1', 20, 10, { action: 'door.open', range: 3.5 });
		start(door);
		expect(controller.evaluate(closePlayer, [closePlayer, door], false, stageSize, 1100)).toEqual({
			type: 'none'
		});
		expect(controller.targetId).toBe('');

		// 2. Local entity missing.
		start(door);
		expect(controller.evaluate(undefined, [door], true, stageSize, 1100)).toEqual({
			type: 'none'
		});
		expect(controller.targetId).toBe('');

		// 3. Target disappeared.
		start(door);
		expect(controller.evaluate(closePlayer, [closePlayer], true, stageSize, 1100)).toEqual({
			type: 'none'
		});
		expect(controller.targetId).toBe('');

		// 4. Target died before arrival.
		const rat = makeEntity('rat-1', 20, 10, {
			action: 'target.attack',
			range: 3.5,
			health: { current: 15, maximum: 15 }
		});
		start(rat);
		const deadRat = makeEntity('rat-1', 20, 10, {
			action: 'target.attack',
			range: 3.5,
			health: { current: 0, maximum: 15 }
		});
		expect(controller.evaluate(closePlayer, [closePlayer, deadRat], true, stageSize, 1100)).toEqual(
			{ type: 'none' }
		);
		expect(controller.targetId).toBe('');

		// 5. Target lost interactable component.
		start(door);
		const plainEntity = makeEntity('door-1', 20, 10);
		expect(
			controller.evaluate(closePlayer, [closePlayer, plainEntity], true, stageSize, 1100)
		).toEqual({ type: 'none' });
		expect(controller.targetId).toBe('');

		// 6. Target action changed (e.g. someone else opened the door).
		start(door);
		const openedDoor = makeEntity('door-1', 20, 10, { action: 'door.close', range: 3.5 });
		expect(
			controller.evaluate(closePlayer, [closePlayer, openedDoor], true, stageSize, 1100)
		).toEqual({ type: 'none' });
		expect(controller.targetId).toBe('');
	});

	it('preserves negative and asymmetric bounds for authored stages', () => {
		const controller = new ApproachController();
		const coastalBounds = { minX: -51.3, maxX: 86.4, minZ: -75.6, maxZ: 47.86 };

		// Player on Tier 2 plaza approaching Inn Door at (-16.37, 3, -10.88).
		const player = makeEntity('player-1', 0, -0.5);
		const innDoor = makeEntity('inn-door', -16.37, -10.88, { action: 'door.open', range: 3.5 });
		const innCmd = controller.startOrInteract(player, innDoor, coastalBounds, 1000);
		expect(innCmd.type).toBe('move');
		if (innCmd.type === 'move') {
			expect(innCmd.x).toBeLessThan(0);
			expect(innCmd.z).toBeLessThan(0);
			expect(innCmd.x).toBeGreaterThanOrEqual(coastalBounds.minX);
			expect(innCmd.z).toBeGreaterThanOrEqual(coastalBounds.minZ);
			expect(distanceXZ(innCmd, innDoor.position)).toBeCloseTo(3.5 * 0.65, 1);
		}

		// Player on Tier 2 plaza approaching Hall of Contemplation Door at (8.8, 6, -27.73).
		const hallDoor = makeEntity('hall-door', 8.8, -27.73, { action: 'door.open', range: 3.5 });
		const hallCmd = controller.startOrInteract(player, hallDoor, coastalBounds, 1100);
		expect(hallCmd.type).toBe('move');
		if (hallCmd.type === 'move') {
			expect(hallCmd.x).toBeGreaterThan(0);
			expect(hallCmd.z).toBeLessThan(-20);
			expect(distanceXZ(hallCmd, hallDoor.position)).toBeCloseTo(3.5 * 0.65, 1);
		}

		// Clamps out-of-bounds target to [minX, maxX] x [minZ, maxZ].
		const farTarget = makeEntity('far-npc', -120, -120, { action: 'npc.talk', range: 2 });
		const clampedCmd = controller.startOrInteract(player, farTarget, coastalBounds, 1200);
		expect(clampedCmd).toEqual({
			type: 'move',
			x: coastalBounds.minX,
			z: coastalBounds.minZ
		});
	});
});
