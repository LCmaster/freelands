import { describe, expect, it } from 'vitest';
import {
	AUTH_STORAGE_KEY,
	createDualSessionStorage,
	createSessionStorage,
	isSessionExpired,
	type StorageLike,
	type StoredSession
} from './storage';

function createMemoryStorage(): StorageLike & { raw: Map<string, string> } {
	const raw = new Map<string, string>();
	return {
		raw,
		getItem: (key) => raw.get(key) ?? null,
		setItem: (key, value) => {
			raw.set(key, value);
		},
		removeItem: (key) => {
			raw.delete(key);
		}
	};
}

describe('auth session storage', () => {
	const sample: StoredSession = {
		token: 'tok-abc',
		account_id: 'acc-1',
		username: 'Aldric',
		expires_at: '2026-12-08T12:00:00Z'
	};

	it('saves, loads, and clears a valid stored session', () => {
		const backing = createMemoryStorage();
		const storage = createSessionStorage(backing);

		expect(storage.load()).toBeNull();

		storage.save(sample);
		expect(backing.raw.has(AUTH_STORAGE_KEY)).toBe(true);
		expect(storage.load()).toEqual(sample);

		storage.clear();
		expect(storage.load()).toBeNull();
	});

	it('returns null on corrupted JSON or missing required fields', () => {
		const backing = createMemoryStorage();
		const storage = createSessionStorage(backing);

		backing.setItem(AUTH_STORAGE_KEY, '{not-json');
		expect(storage.load()).toBeNull();

		backing.setItem(AUTH_STORAGE_KEY, JSON.stringify({ token: '', account_id: 'acc-1' }));
		expect(storage.load()).toBeNull();

		backing.setItem(
			AUTH_STORAGE_KEY,
			JSON.stringify({ token: 'tok', account_id: 'acc-1', username: 'Aldric' })
		);
		expect(storage.load()).toBeNull();
	});

	it('checks expiration deterministically against a provided clock', () => {
		const now = new Date('2026-12-07T12:00:00Z').getTime();
		expect(isSessionExpired({ ...sample, expires_at: '2026-12-07T12:00:01Z' }, now)).toBe(false);
		expect(isSessionExpired({ ...sample, expires_at: '2026-12-07T12:00:00Z' }, now)).toBe(true);
		expect(isSessionExpired({ ...sample, expires_at: 'not-a-date' }, now)).toBe(true);
	});

	it('switches cleanly between persistent and ephemeral storage based on rememberMe', () => {
		const persistent = createMemoryStorage();
		const ephemeral = createMemoryStorage();
		const dual = createDualSessionStorage(persistent, ephemeral);

		dual.save(sample, true);
		expect(persistent.raw.has(AUTH_STORAGE_KEY)).toBe(true);
		expect(ephemeral.raw.has(AUTH_STORAGE_KEY)).toBe(false);
		expect(dual.load()).toEqual({ session: sample, rememberMe: true });

		dual.save(sample, false);
		expect(persistent.raw.has(AUTH_STORAGE_KEY)).toBe(false);
		expect(ephemeral.raw.has(AUTH_STORAGE_KEY)).toBe(true);
		expect(dual.load()).toEqual({ session: sample, rememberMe: false });

		dual.clear();
		expect(dual.load()).toBeNull();
	});
});
