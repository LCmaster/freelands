import {
	AuthError,
	type LoginResponse,
	type MeResponse,
	type RegisterResponse
} from '#lib/net/auth.ts';
import {
	isSessionExpired,
	type DualSessionStorage,
	type SessionStorage,
	type StoredSession
} from './storage.ts';

export type AuthStatus = 'initializing' | 'unauthenticated' | 'authenticated' | 'offline_error';

export interface AuthNotice {
	tone: 'success' | 'warning' | 'info';
	message: string;
	prefillUsername?: string;
}

export interface AuthSnapshot {
	status: AuthStatus;
	session: StoredSession | null;
	offlineError: string | null;
	notice: AuthNotice | null;
}

export interface AuthApiClient {
	register(username: string, password: string): Promise<RegisterResponse>;
	login(username: string, password: string): Promise<LoginResponse>;
	logout(token: string): Promise<void>;
	getCurrentAccount(token: string): Promise<MeResponse>;
}

export interface AuthSessionDeps {
	api: AuthApiClient;
	storage: DualSessionStorage | SessionStorage;
	now?: () => number;
	onChange?: (snapshot: AuthSnapshot) => void;
}

export interface AuthSessionController {
	snapshot(): AuthSnapshot;
	init(): Promise<void>;
	retryInit(): Promise<void>;
	login(username: string, password: string, rememberMe?: boolean): Promise<StoredSession>;
	register(username: string, password: string): Promise<RegisterResponse>;
	logout(): Promise<void>;
	invalidateSession(reason?: string): void;
	consumeNotice(): AuthNotice | null;
	syncFromStorage(): Promise<void>;
}

function asDualStorage(raw: DualSessionStorage | SessionStorage): DualSessionStorage {
	const maybeDual = raw as DualSessionStorage;
	const testLoad = maybeDual.load();
	if (testLoad !== null && typeof testLoad === 'object' && 'session' in testLoad) {
		return maybeDual;
	}
	// Detect dual vs single storage by checking save arity / normalized wrapper.
	const single = raw as SessionStorage;
	if (raw.save.length >= 2) {
		return maybeDual;
	}
	return {
		load() {
			const session = single.load();
			return session ? { session, rememberMe: true } : null;
		},
		save(session) {
			single.save(session);
		},
		clear() {
			single.clear();
		}
	};
}

export function createAuthSessionController(deps: AuthSessionDeps): AuthSessionController {
	const nowFn = deps.now ?? (() => Date.now());
	const storage = asDualStorage(deps.storage);
	let state: AuthSnapshot = {
		status: 'initializing',
		session: null,
		offlineError: null,
		notice: null
	};
	let initPromise: Promise<void> | null = null;

	function publish(next: AuthSnapshot) {
		state = next;
		deps.onChange?.(next);
	}

	async function verifyStoredSession(): Promise<void> {
		const record = storage.load();
		if (!record) {
			publish({
				...state,
				status: 'unauthenticated',
				session: null,
				offlineError: null
			});
			return;
		}

		const { session: stored, rememberMe } = record;
		if (isSessionExpired(stored, nowFn())) {
			storage.clear();
			publish({
				...state,
				status: 'unauthenticated',
				session: null,
				offlineError: null
			});
			return;
		}

		try {
			const me = await deps.api.getCurrentAccount(stored.token);
			const refreshed: StoredSession = {
				...stored,
				account_id: me.account_id,
				username: me.username
			};
			storage.save(refreshed, rememberMe);
			publish({
				...state,
				status: 'authenticated',
				session: refreshed,
				offlineError: null
			});
		} catch (err) {
			if (err instanceof AuthError && err.status === 401) {
				storage.clear();
				publish({
					status: 'unauthenticated',
					session: null,
					offlineError: null,
					notice: {
						tone: 'warning',
						message: 'Your previous session expired. Please sign in again.'
					}
				});
				return;
			}

			publish({
				...state,
				status: 'offline_error',
				session: stored,
				offlineError:
					err instanceof Error ? err.message : 'Unable to reach the authentication server.'
			});
		}
	}

	async function init(): Promise<void> {
		if (!initPromise) {
			initPromise = verifyStoredSession().finally(() => {
				initPromise = null;
			});
		}
		return initPromise;
	}

	return {
		snapshot: () => state,
		init,
		async retryInit(): Promise<void> {
			publish({
				...state,
				status: 'initializing',
				offlineError: null
			});
			return init();
		},
		async login(username: string, password: string, rememberMe = true): Promise<StoredSession> {
			const res = await deps.api.login(username.trim(), password);
			const session: StoredSession = {
				token: res.token,
				account_id: res.account_id,
				username: res.username,
				expires_at: res.expires_at
			};
			storage.save(session, rememberMe);
			publish({
				status: 'authenticated',
				session,
				offlineError: null,
				notice: null
			});
			return session;
		},
		async register(username: string, password: string): Promise<RegisterResponse> {
			const res = await deps.api.register(username.trim(), password);
			publish({
				...state,
				notice: {
					tone: 'success',
					message: 'Account created. Sign in to enter Freelands.',
					prefillUsername: res.username
				}
			});
			return res;
		},
		async logout(): Promise<void> {
			const token = state.session?.token ?? storage.load()?.session.token;
			storage.clear();
			publish({
				status: 'unauthenticated',
				session: null,
				offlineError: null,
				notice: null
			});
			if (token) {
				try {
					await deps.api.logout(token);
				} catch {
					// Local session is already cleared; ignore network or 401 failures on logout.
				}
			}
		},
		invalidateSession(reason?: string): void {
			storage.clear();
			publish({
				status: 'unauthenticated',
				session: null,
				offlineError: null,
				notice: reason
					? {
							tone: 'warning',
							message: reason
						}
					: null
			});
		},
		consumeNotice(): AuthNotice | null {
			const notice = state.notice;
			if (!notice) return null;
			publish({
				...state,
				notice: null
			});
			return notice;
		},
		async syncFromStorage(): Promise<void> {
			const record = storage.load();
			if (!record) {
				if (state.status !== 'unauthenticated' || state.session !== null) {
					publish({
						status: 'unauthenticated',
						session: null,
						offlineError: null,
						notice: null
					});
				}
				return;
			}
			if (record.session.token !== state.session?.token || state.status !== 'authenticated') {
				await init();
			}
		}
	};
}
