export const SELECTED_CHARACTER_KEY = 'freelands.selectedCharacter.v1';

export interface SelectedCharacter {
	id: string;
	name: string;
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
			return { id: data.id, name: data.name };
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
