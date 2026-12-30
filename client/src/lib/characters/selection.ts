import { isValidAppearance, type CharacterAppearance } from '#lib/game/character-appearance.ts';
import type { CharacterAttributes } from '#lib/net/characters.ts';

export const SELECTED_CHARACTER_KEY = 'freelands.selectedCharacter.v1';

export interface SelectedCharacter {
	id: string;
	name: string;
	attributes?: CharacterAttributes;
	appearance?: CharacterAppearance;
}

function isValidAttributes(value: unknown): value is CharacterAttributes {
	if (typeof value !== 'object' || value === null || Array.isArray(value)) return false;
	const attrs = value as Record<string, unknown>;
	return (
		typeof attrs.vigor === 'number' &&
		Number.isFinite(attrs.vigor) &&
		typeof attrs.might === 'number' &&
		Number.isFinite(attrs.might) &&
		typeof attrs.quickness === 'number' &&
		Number.isFinite(attrs.quickness) &&
		typeof attrs.acuity === 'number' &&
		Number.isFinite(attrs.acuity) &&
		typeof attrs.resolve === 'number' &&
		Number.isFinite(attrs.resolve)
	);
}

function storage(): Storage | null {
	return typeof window === 'undefined' ? null : window.sessionStorage;
}

export function loadSelectedCharacter(store: Storage | null = storage()): SelectedCharacter | null {
	const raw = store?.getItem(SELECTED_CHARACTER_KEY);
	if (!raw) return null;
	try {
		const data = JSON.parse(raw) as Partial<SelectedCharacter> | null;
		if (typeof data?.id === 'string' && data.id && typeof data.name === 'string') {
			return {
				id: data.id,
				name: data.name,
				...(isValidAttributes(data.attributes) ? { attributes: data.attributes } : {}),
				...(isValidAppearance(data.appearance) ? { appearance: data.appearance } : {})
			};
		}
	} catch {
		// Corrupt entry; treat as no selection.
	}
	return null;
}

export function saveSelectedCharacter(
	character: SelectedCharacter,
	store: Storage | null = storage()
): void {
	store?.setItem(SELECTED_CHARACTER_KEY, JSON.stringify(character));
}

export function clearSelectedCharacter(store: Storage | null = storage()): void {
	store?.removeItem(SELECTED_CHARACTER_KEY);
}
