import { describe, expect, it } from 'vitest';
import { Action } from '#lib/protocol/index.ts';
import {
	getActionCursor,
	getActionVisualKind,
	getEntityActions,
	resolveEntityLeftClick,
	updateHoveredInteractable,
	type EntityActionOption
} from './interaction-ui';
import type { EntitySnapshot } from './types';

function makeEntity(overrides: Partial<EntitySnapshot> = {}): EntitySnapshot {
	return {
		id: 'entity-1',
		kind: 'npc',
		name: 'NPC',
		position: { x: 0, y: 0, z: 0 },
		rotation: { x: 0, y: 0, z: 0, w: 1 },
		...overrides
	};
}

describe('getActionVisualKind', () => {
	it('maps all InteractAction values to the expected visual kinds', () => {
		expect(getActionVisualKind(Action.TargetAttack)).toBe('attack');
		expect(getActionVisualKind(Action.NPCTalk)).toBe('talk');
		expect(getActionVisualKind(Action.ItemPickup)).toBe('pickup');
		expect(getActionVisualKind(Action.ContainerOpen)).toBe('loot');
		expect(getActionVisualKind(Action.MerchantOpen)).toBe('trade');
		expect(getActionVisualKind(Action.DoorOpen)).toBe('door');
		expect(getActionVisualKind(Action.DoorClose)).toBe('door');
		expect(getActionVisualKind(Action.ContemplationOpen)).toBe('contemplate');
	});

	it('falls back to default for missing or unknown actions', () => {
		expect(getActionVisualKind(null)).toBe('default');
		expect(getActionVisualKind(undefined)).toBe('default');
		expect(getActionVisualKind('unknown.action')).toBe('default');
	});
});

describe('getActionCursor', () => {
	it('returns default when not interactive', () => {
		expect(getActionCursor(Action.TargetAttack, false)).toBe('default');
		expect(getActionCursor(null, false)).toBe('default');
	});

	it('returns crosshair when interactive with no hovered action', () => {
		expect(getActionCursor(null, true)).toBe('crosshair');
		expect(getActionCursor(undefined, true)).toBe('crosshair');
	});

	it('returns pointer for unknown interactive actions', () => {
		expect(getActionCursor('unknown.action', true)).toBe('pointer');
	});

	it('returns encoded SVG data-URI cursors with pointer fallback for all known actions', () => {
		const actions = [
			Action.TargetAttack,
			Action.NPCTalk,
			Action.ItemPickup,
			Action.ContainerOpen,
			Action.MerchantOpen,
			Action.DoorOpen,
			Action.DoorClose,
			Action.ContemplationOpen
		];

		for (const action of actions) {
			const cursor = getActionCursor(action, true);
			expect(cursor).toMatch(/^url\("data:image\/svg\+xml,.+"\) \d+ \d+, pointer$/);
			expect(cursor).not.toContain('#');
		}
	});
});

describe('updateHoveredInteractable', () => {
	it('sets hovered entity and reuses reference when unchanged', () => {
		const first = updateHoveredInteractable(null, 'a', Action.NPCTalk, true);
		expect(first).toEqual({ id: 'a', action: Action.NPCTalk });

		const same = updateHoveredInteractable(first, 'a', Action.NPCTalk, true);
		expect(same).toBe(first);

		const updatedAction = updateHoveredInteractable(first, 'a', Action.MerchantOpen, true);
		expect(updatedAction).toEqual({ id: 'a', action: Action.MerchantOpen });
	});

	it('does not clear B when a delayed leave arrives for A', () => {
		const hoveringA = updateHoveredInteractable(null, 'a', Action.TargetAttack, true);
		const hoveringB = updateHoveredInteractable(hoveringA, 'b', Action.ItemPickup, true);
		const afterALeave = updateHoveredInteractable(hoveringB, 'a', Action.TargetAttack, false);

		expect(afterALeave).toBe(hoveringB);
		expect(afterALeave).toEqual({ id: 'b', action: Action.ItemPickup });

		const afterBLeave = updateHoveredInteractable(afterALeave, 'b', Action.ItemPickup, false);
		expect(afterBLeave).toBeNull();
	});
});

describe('getEntityActions and resolveEntityLeftClick', () => {
	it('returns none for non-interactable entities', () => {
		const actions = getEntityActions(makeEntity());
		expect(actions).toEqual([]);
		expect(resolveEntityLeftClick(actions)).toEqual({ mode: 'none' });
	});

	it('executes immediately for single-action entities', () => {
		const option: EntityActionOption = {
			action: Action.ContainerOpen,
			label: 'Loot',
			range: 2.5
		};
		const actions = getEntityActions(makeEntity({ interactable: option }));
		expect(resolveEntityLeftClick(actions)).toEqual({ mode: 'execute', option });
	});

	it('returns choose mode when multiple actions exist', () => {
		const options: EntityActionOption[] = [
			{ action: Action.NPCTalk, label: 'Talk', range: 2.5 },
			{ action: Action.MerchantOpen, label: 'Trade', range: 2.5 }
		];
		expect(resolveEntityLeftClick(options)).toEqual({ mode: 'choose', options });
	});
});
