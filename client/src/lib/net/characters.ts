import type { AppearanceCatalog } from '#lib/game/character-appearance.ts';
import type { CharacterAppearanceSnapshot } from '#lib/protocol/index.ts';

export interface CharacterAttributes {
	vigor: number;
	might: number;
	quickness: number;
	acuity: number;
	resolve: number;
}

export interface Character {
	id: string;
	owner: string;
	name: string;
	attributes: CharacterAttributes;
	appearance?: CharacterAppearanceSnapshot;
	wait_period: number;
	last_respecialized_at: string;
	created_at: string;
}

export class CharacterError extends Error {
	readonly status: number;

	constructor(message: string, status: number) {
		super(message);
		this.name = 'CharacterError';
		this.status = status;
	}
}

export async function fetchCharacters(
	apiUrl: string,
	token: string,
	fetchFn: typeof fetch = fetch
): Promise<Character[]> {
	const res = await fetchFn(`${apiUrl.replace(/\/+$/, '')}/characters`, {
		method: 'GET',
		headers: { Authorization: `Bearer ${token}` }
	});
	if (!res.ok) {
		let message = res.statusText || `HTTP ${res.status}`;
		try {
			const data = (await res.json()) as { error?: unknown };
			if (typeof data?.error === 'string' && data.error.trim()) message = data.error;
		} catch {
			// non-JSON body; keep fallback message
		}
		throw new CharacterError(message, res.status);
	}
	const data = (await res.json()) as Character[] | null;
	return data ?? [];
}

export const ATTRIBUTE_KEYS = ['vigor', 'might', 'quickness', 'acuity', 'resolve'] as const;
export type AttributeKey = (typeof ATTRIBUTE_KEYS)[number];

export const ATTRIBUTE_MIN = 10;
export const ATTRIBUTE_MAX = 25;
export const ATTRIBUTE_TOTAL = 75;
export const MAX_CHARACTER_SLOTS = 3;

export function pointsRemaining(attrs: CharacterAttributes): number {
	return ATTRIBUTE_TOTAL - ATTRIBUTE_KEYS.reduce((sum, key) => sum + attrs[key], 0);
}

/** Returns the first validation problem for a draft, or null when it can be submitted. */
export function validateCharacterDraft(name: string, attrs: CharacterAttributes): string | null {
	if (name.trim().length === 0) return 'Character name cannot be empty.';
	for (const key of ATTRIBUTE_KEYS) {
		if (attrs[key] < ATTRIBUTE_MIN || attrs[key] > ATTRIBUTE_MAX) {
			return `Each attribute must be between ${ATTRIBUTE_MIN} and ${ATTRIBUTE_MAX}.`;
		}
	}
	const remaining = pointsRemaining(attrs);
	if (remaining > 0) return `Spend all attribute points (${remaining} remaining).`;
	if (remaining < 0) return `You have spent ${-remaining} points too many.`;
	return null;
}

export async function createCharacter(
	apiUrl: string,
	token: string,
	name: string,
	attributes: CharacterAttributes,
	appearance?: CharacterAppearanceSnapshot,
	fetchFn: typeof fetch = fetch
): Promise<Character> {
	const res = await fetchFn(`${apiUrl.replace(/\/+$/, '')}/characters`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
		body: JSON.stringify({
			name: name.trim(),
			attributes,
			...(appearance ? { appearance } : {})
		})
	});
	if (!res.ok) {
		let message = res.statusText || `HTTP ${res.status}`;
		try {
			const data = (await res.json()) as { error?: unknown };
			if (typeof data?.error === 'string' && data.error.trim()) message = data.error;
		} catch {
			// non-JSON body; keep fallback message
		}
		throw new CharacterError(message, res.status);
	}
	return (await res.json()) as Character;
}

export async function fetchAppearanceCatalog(
	apiUrl: string,
	fetchFn: typeof fetch = fetch
): Promise<AppearanceCatalog> {
	const res = await fetchFn(`${apiUrl.replace(/\/+$/, '')}/characters/appearance-catalog`, {
		method: 'GET'
	});
	if (!res.ok) {
		throw new CharacterError(res.statusText || `HTTP ${res.status}`, res.status);
	}
	return (await res.json()) as AppearanceCatalog;
}

export async function deleteCharacter(
	apiUrl: string,
	token: string,
	characterId: string,
	fetchFn: typeof fetch = fetch
): Promise<void> {
	const res = await fetchFn(
		`${apiUrl.replace(/\/+$/, '')}/characters/${encodeURIComponent(characterId)}`,
		{
			method: 'DELETE',
			headers: { Authorization: `Bearer ${token}` }
		}
	);
	if (!res.ok) {
		let message = res.statusText || `HTTP ${res.status}`;
		try {
			const data = (await res.json()) as { error?: unknown };
			if (typeof data?.error === 'string' && data.error.trim()) message = data.error;
		} catch {
			// non-JSON body; keep fallback message
		}
		throw new CharacterError(message, res.status);
	}
}
