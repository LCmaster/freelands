import { Action } from '#lib/protocol/index.ts';
import type { EntitySnapshot } from './types';

export interface HoveredInteractable {
	id: string;
	action: string;
}

export type ActionVisualKind =
	'attack' | 'talk' | 'pickup' | 'loot' | 'trade' | 'door' | 'contemplate' | 'default';

export interface EntityActionOption {
	action: string;
	label: string;
	range: number;
}

export type LeftClickResolution =
	| { mode: 'none' }
	| { mode: 'execute'; option: EntityActionOption }
	| { mode: 'choose'; options: EntityActionOption[] };

export function getActionVisualKind(action: string | null | undefined): ActionVisualKind {
	switch (action) {
		case Action.TargetAttack:
			return 'attack';
		case Action.NPCTalk:
			return 'talk';
		case Action.ItemPickup:
			return 'pickup';
		case Action.ContainerOpen:
			return 'loot';
		case Action.MerchantOpen:
			return 'trade';
		case Action.DoorOpen:
		case Action.DoorClose:
			return 'door';
		case Action.ContemplationOpen:
			return 'contemplate';
		default:
			return 'default';
	}
}

interface CursorDef {
	svg: string;
	hotspotX: number;
	hotspotY: number;
}

const CURSOR_DEFS: Record<Exclude<ActionVisualKind, 'default'>, CursorDef> = {
	attack: {
		hotspotX: 3,
		hotspotY: 3,
		svg: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="M3 3l5 1 9 9-4 4-9-9-1-5z" fill="#e2e8f0" stroke="#7f1d1d" stroke-width="1.6" stroke-linejoin="round"/><path d="M4.5 4.5l10 10" stroke="#ef4444" stroke-width="1.4" stroke-linecap="round"/><path d="M12.5 16.5l4-4 2 2-1.2 1.2 2.8 2.8-1.6 1.6-2.8-2.8-1.2 1.2-2-2z" fill="#d4a74a" stroke="#1f2937" stroke-width="1.4" stroke-linejoin="round"/></svg>`
	},
	talk: {
		hotspotX: 4,
		hotspotY: 4,
		svg: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="M4 5.5A2.5 2.5 0 0 1 6.5 3h11A2.5 2.5 0 0 1 20 5.5v8a2.5 2.5 0 0 1-2.5 2.5H10l-4.5 4v-4H6.5A2.5 2.5 0 0 1 4 13.5v-8z" fill="#f5e6c8" stroke="#1c1917" stroke-width="1.7" stroke-linejoin="round"/><circle cx="9" cy="9.5" r="1.15" fill="#44403c"/><circle cx="12" cy="9.5" r="1.15" fill="#44403c"/><circle cx="15" cy="9.5" r="1.15" fill="#44403c"/></svg>`
	},
	pickup: {
		hotspotX: 10,
		hotspotY: 4,
		svg: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="M8.5 11V5.5a1.5 1.5 0 0 1 3 0V10h1V4.5a1.5 1.5 0 0 1 3 0V10h1V6.5a1.5 1.5 0 0 1 3 0V14c0 3.6-2.5 6.5-6 6.5h-1.8c-2.2 0-4.2-1.1-5.3-3l-2.1-3.6a1.5 1.5 0 0 1 2.4-1.7L8.5 14v-3z" fill="#f1d3b3" stroke="#1c1917" stroke-width="1.6" stroke-linejoin="round"/></svg>`
	},
	loot: {
		hotspotX: 12,
		hotspotY: 12,
		svg: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="M9 4h6l-1.5 3.5h-3L9 4z" fill="#b45309" stroke="#1c1917" stroke-width="1.5" stroke-linejoin="round"/><path d="M8.5 8.5c-2.7 1.4-4 4.1-4 7.2 0 2.9 2.3 4.8 7.5 4.8s7.5-1.9 7.5-4.8c0-3.1-1.3-5.8-4-7.2h-7z" fill="#92400e" stroke="#1c1917" stroke-width="1.6" stroke-linejoin="round"/><rect x="8" y="6.8" width="8" height="2.4" rx="1" fill="#eab308" stroke="#1c1917" stroke-width="1.3"/></svg>`
	},
	trade: {
		hotspotX: 12,
		hotspotY: 12,
		svg: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><circle cx="12" cy="12" r="8.5" fill="#eab308" stroke="#1c1917" stroke-width="1.7"/><circle cx="12" cy="12" r="5.6" fill="#facc15" stroke="#92400e" stroke-width="1.2"/><path d="M12 8v8M14 9.8c-.4-.6-1.1-.9-2-.9-1.2 0-2 .6-2 1.5s.8 1.3 2 1.6 2 .7 2 1.6-.8 1.5-2 1.5c-1 0-1.7-.4-2.1-1" fill="none" stroke="#713f12" stroke-width="1.4" stroke-linecap="round"/></svg>`
	},
	door: {
		hotspotX: 12,
		hotspotY: 12,
		svg: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="M6 20V9a6 6 0 0 1 12 0v11H6z" fill="#92400e" stroke="#1c1917" stroke-width="1.7" stroke-linejoin="round"/><path d="M12 3.2V20" stroke="#451a03" stroke-width="1.2"/><path d="M4 20h16" stroke="#1c1917" stroke-width="1.8" stroke-linecap="round"/><circle cx="15" cy="12.5" r="1.2" fill="#facc15"/></svg>`
	},
	contemplate: {
		hotspotX: 12,
		hotspotY: 12,
		svg: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><circle cx="12" cy="12" r="8.5" fill="none" stroke="#d4a74a" stroke-width="2"/><ellipse cx="12" cy="12" rx="8.5" ry="3.8" fill="none" stroke="#f5d380" stroke-width="1.4" transform="rotate(-35 12 12)"/><ellipse cx="12" cy="12" rx="8.5" ry="3.8" fill="none" stroke="#b88934" stroke-width="1.4" transform="rotate(35 12 12)"/><circle cx="12" cy="12" r="2.2" fill="#fde68a" stroke="#451a03" stroke-width="1"/></svg>`
	}
};

function buildCursorValue(def: CursorDef): string {
	return `url("data:image/svg+xml,${encodeURIComponent(def.svg)}") ${def.hotspotX} ${def.hotspotY}, pointer`;
}

const CURSOR_VALUES: Record<Exclude<ActionVisualKind, 'default'>, string> = {
	attack: buildCursorValue(CURSOR_DEFS.attack),
	talk: buildCursorValue(CURSOR_DEFS.talk),
	pickup: buildCursorValue(CURSOR_DEFS.pickup),
	loot: buildCursorValue(CURSOR_DEFS.loot),
	trade: buildCursorValue(CURSOR_DEFS.trade),
	door: buildCursorValue(CURSOR_DEFS.door),
	contemplate: buildCursorValue(CURSOR_DEFS.contemplate)
};

export function getActionCursor(action: string | null | undefined, interactive: boolean): string {
	if (!interactive) return 'default';
	if (!action) return 'crosshair';
	const kind = getActionVisualKind(action);
	if (kind === 'default') return 'pointer';
	return CURSOR_VALUES[kind];
}

export function updateHoveredInteractable(
	current: HoveredInteractable | null,
	entityId: string,
	action: string,
	hovering: boolean
): HoveredInteractable | null {
	if (hovering) {
		if (current && current.id === entityId && current.action === action) {
			return current;
		}
		return { id: entityId, action };
	}
	if (current && current.id === entityId) {
		return null;
	}
	return current;
}

export function getEntityActions(entity: EntitySnapshot): EntityActionOption[] {
	return entity.interactable ? [entity.interactable] : [];
}

export function resolveEntityLeftClick(actions: EntityActionOption[]): LeftClickResolution {
	if (actions.length === 0) {
		return { mode: 'none' };
	}
	if (actions.length === 1) {
		return { mode: 'execute', option: actions[0] };
	}
	return { mode: 'choose', options: actions };
}
