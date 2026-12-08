export const AUTH_STORAGE_KEY = 'freelands.auth.session.v1';

export interface StoredSession {
	token: string;
	account_id: string;
	username: string;
	expires_at: string;
}

export interface StorageLike {
	getItem(key: string): string | null;
	setItem(key: string, value: string): void;
	removeItem(key: string): void;
}

export interface SessionStorage {
	load(): StoredSession | null;
	save(session: StoredSession): void;
	clear(): void;
}

export interface StoredSessionRecord {
	session: StoredSession;
	rememberMe: boolean;
}

export interface DualSessionStorage {
	load(): StoredSessionRecord | null;
	save(session: StoredSession, rememberMe: boolean): void;
	clear(): void;
}

function isNonEmptyString(value: unknown): value is string {
	return typeof value === 'string' && value.trim().length > 0;
}

export function isSessionExpired(session: StoredSession, nowMs: number = Date.now()): boolean {
	const expiresMs = Date.parse(session.expires_at);
	if (!Number.isFinite(expiresMs)) {
		return true;
	}
	return expiresMs <= nowMs;
}

export function createSessionStorage(storage: StorageLike): SessionStorage {
	return {
		load(): StoredSession | null {
			try {
				const raw = storage.getItem(AUTH_STORAGE_KEY);
				if (!raw) return null;
				const parsed = JSON.parse(raw) as Record<string, unknown>;
				if (
					!parsed ||
					typeof parsed !== 'object' ||
					!isNonEmptyString(parsed.token) ||
					!isNonEmptyString(parsed.account_id) ||
					!isNonEmptyString(parsed.username) ||
					!isNonEmptyString(parsed.expires_at)
				) {
					return null;
				}
				return {
					token: parsed.token,
					account_id: parsed.account_id,
					username: parsed.username,
					expires_at: parsed.expires_at
				};
			} catch {
				return null;
			}
		},
		save(session: StoredSession): void {
			storage.setItem(AUTH_STORAGE_KEY, JSON.stringify(session));
		},
		clear(): void {
			storage.removeItem(AUTH_STORAGE_KEY);
		}
	};
}

export function createDualSessionStorage(
	persistent: StorageLike,
	ephemeral: StorageLike
): DualSessionStorage {
	const persistentStore = createSessionStorage(persistent);
	const ephemeralStore = createSessionStorage(ephemeral);

	return {
		load(): StoredSessionRecord | null {
			const remembered = persistentStore.load();
			if (remembered) {
				return { session: remembered, rememberMe: true };
			}
			const transient = ephemeralStore.load();
			if (transient) {
				return { session: transient, rememberMe: false };
			}
			return null;
		},
		save(session: StoredSession, rememberMe: boolean): void {
			if (rememberMe) {
				persistentStore.save(session);
				ephemeralStore.clear();
			} else {
				ephemeralStore.save(session);
				persistentStore.clear();
			}
		},
		clear(): void {
			persistentStore.clear();
			ephemeralStore.clear();
		}
	};
}
