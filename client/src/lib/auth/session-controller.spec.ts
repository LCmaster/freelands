import { describe, expect, it, vi } from 'vitest';
import { AuthError } from '#lib/net/auth.ts';
import {
	createAuthSessionController,
	type AuthApiClient,
	type AuthSnapshot
} from './session-controller';
import { AUTH_STORAGE_KEY, createDualSessionStorage, type StorageLike } from './storage';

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

function createHarness(overrides?: { api?: Partial<AuthApiClient>; nowMs?: number }) {
	const backing = createMemoryStorage();
	const ephemeral = createMemoryStorage();
	const storage = createDualSessionStorage(backing, ephemeral);
	let nowMs = overrides?.nowMs ?? new Date('2026-12-07T12:00:00Z').getTime();

	const api: AuthApiClient = {
		register: vi.fn(async (username: string) => ({
			account_id: 'acc-1',
			username
		})),
		login: vi.fn(async (username: string) => ({
			token: 'tok-fresh',
			expires_at: '2026-12-08T12:00:00Z',
			account_id: 'acc-1',
			username
		})),
		logout: vi.fn(async () => {}),
		getCurrentAccount: vi.fn(async () => ({
			account_id: 'acc-1',
			username: 'Aldric'
		})),
		...overrides?.api
	};

	const snapshots: AuthSnapshot[] = [];
	const controller = createAuthSessionController({
		api,
		storage,
		now: () => nowMs,
		onChange: (snap) => {
			snapshots.push(snap);
		}
	});

	return {
		controller,
		api,
		storage,
		backing,
		ephemeral,
		snapshots,
		setNow: (ms: number) => (nowMs = ms)
	};
}

describe('auth session controller', () => {
	it('initializes as unauthenticated when storage is empty', async () => {
		const { controller, api } = createHarness();
		await controller.init();

		expect(api.getCurrentAccount).not.toHaveBeenCalled();
		expect(controller.snapshot().status).toBe('unauthenticated');
		expect(controller.snapshot().session).toBeNull();
	});

	it('clears locally expired stored sessions without calling /auth/me', async () => {
		const { controller, api, storage } = createHarness({
			nowMs: new Date('2026-12-08T12:00:00Z').getTime()
		});
		storage.save(
			{
				token: 'tok-old',
				account_id: 'acc-1',
				username: 'Aldric',
				expires_at: '2026-12-07T12:00:00Z'
			},
			true
		);

		await controller.init();
		expect(api.getCurrentAccount).not.toHaveBeenCalled();
		expect(storage.load()).toBeNull();
		expect(controller.snapshot().status).toBe('unauthenticated');
	});

	it('validates stored session via /auth/me and updates identity on 200', async () => {
		const { controller, api, storage, backing } = createHarness({
			api: {
				getCurrentAccount: vi.fn(async () => ({
					account_id: 'acc-1',
					username: 'AldricRenamed'
				}))
			}
		});
		storage.save(
			{
				token: 'tok-valid',
				account_id: 'acc-1',
				username: 'Aldric',
				expires_at: '2026-12-08T12:00:00Z'
			},
			false
		);

		await controller.init();
		expect(api.getCurrentAccount).toHaveBeenCalledWith('tok-valid');
		expect(controller.snapshot().status).toBe('authenticated');
		expect(controller.snapshot().session?.username).toBe('AldricRenamed');
		expect(storage.load()?.session.username).toBe('AldricRenamed');
		expect(storage.load()?.rememberMe).toBe(false);
		expect(backing.raw.has(AUTH_STORAGE_KEY)).toBe(false);
	});

	it('clears storage and sets a one-time notice when /auth/me returns 401', async () => {
		const { controller, storage } = createHarness({
			api: {
				getCurrentAccount: vi.fn(async () => {
					throw new AuthError('invalid token', 401);
				})
			}
		});
		storage.save(
			{
				token: 'tok-revoked',
				account_id: 'acc-1',
				username: 'Aldric',
				expires_at: '2026-12-08T12:00:00Z'
			},
			true
		);

		await controller.init();
		expect(storage.load()).toBeNull();
		expect(controller.snapshot().status).toBe('unauthenticated');

		const notice = controller.consumeNotice();
		expect(notice?.tone).toBe('warning');
		expect(notice?.message).toContain('expired');
		expect(controller.consumeNotice()).toBeNull();
	});

	it('preserves stored token on network error and recovers on retryInit()', async () => {
		let shouldFail = true;
		const { controller, storage } = createHarness({
			api: {
				getCurrentAccount: vi.fn(async () => {
					if (shouldFail) {
						throw new TypeError('Failed to fetch');
					}
					return { account_id: 'acc-1', username: 'Aldric' };
				})
			}
		});
		storage.save(
			{
				token: 'tok-keep',
				account_id: 'acc-1',
				username: 'Aldric',
				expires_at: '2026-12-08T12:00:00Z'
			},
			true
		);

		await controller.init();
		expect(controller.snapshot().status).toBe('offline_error');
		expect(controller.snapshot().offlineError).toContain('Failed to fetch');
		expect(storage.load()?.session.token).toBe('tok-keep');

		shouldFail = false;
		await controller.retryInit();
		expect(controller.snapshot().status).toBe('authenticated');
		expect(controller.snapshot().offlineError).toBeNull();
	});

	it('registers without auto-login and exposes prefilled login notice', async () => {
		const { controller, api, storage } = createHarness();
		await controller.init();

		const res = await controller.register('  Aldric  ', 'secretpass1');
		expect(res).toEqual({ account_id: 'acc-1', username: 'Aldric' });
		expect(api.login).not.toHaveBeenCalled();
		expect(storage.load()).toBeNull();
		expect(controller.snapshot().status).toBe('unauthenticated');

		const notice = controller.consumeNotice();
		expect(notice).toEqual({
			tone: 'success',
			message: 'Account created. Sign in to enter Freelands.',
			prefillUsername: 'Aldric'
		});
	});

	it('logs in with persistent default or ephemeral when rememberMe=false, and logs out resiliently', async () => {
		const { controller, storage, backing, ephemeral } = createHarness({
			api: {
				logout: vi.fn(async () => {
					throw new AuthError('invalid token', 401);
				})
			}
		});
		await controller.init();

		await controller.login('Aldric', 'secretpass1', false);
		expect(controller.snapshot().status).toBe('authenticated');
		expect(storage.load()?.rememberMe).toBe(false);
		expect(backing.raw.has(AUTH_STORAGE_KEY)).toBe(false);
		expect(ephemeral.raw.has(AUTH_STORAGE_KEY)).toBe(true);

		await controller.login('Aldric', 'secretpass1');
		expect(storage.load()?.rememberMe).toBe(true);
		expect(storage.load()?.session.token).toBe('tok-fresh');
		expect(backing.raw.has(AUTH_STORAGE_KEY)).toBe(true);
		expect(ephemeral.raw.has(AUTH_STORAGE_KEY)).toBe(false);

		await controller.logout();
		expect(controller.snapshot().status).toBe('unauthenticated');
		expect(controller.snapshot().session).toBeNull();
		expect(storage.load()).toBeNull();
	});

	it('supports manual invalidation and cross-tab storage synchronization', async () => {
		const { controller, api, backing } = createHarness();
		await controller.init();
		await controller.login('Aldric', 'secretpass1');

		controller.invalidateSession('Session revoked elsewhere.');
		expect(controller.snapshot().status).toBe('unauthenticated');
		expect(controller.consumeNotice()?.message).toBe('Session revoked elsewhere.');

		// Simulate another tab signing in by updating backing storage directly.
		backing.setItem(
			AUTH_STORAGE_KEY,
			JSON.stringify({
				token: 'tok-other-tab',
				account_id: 'acc-2',
				username: 'Lyra',
				expires_at: '2026-12-08T12:00:00Z'
			})
		);
		await controller.syncFromStorage();
		expect(api.getCurrentAccount).toHaveBeenCalledWith('tok-other-tab');
		expect(controller.snapshot().status).toBe('authenticated');

		// Simulate another tab logging out.
		backing.removeItem(AUTH_STORAGE_KEY);
		await controller.syncFromStorage();
		expect(controller.snapshot().status).toBe('unauthenticated');
		expect(controller.snapshot().session).toBeNull();
	});
});
