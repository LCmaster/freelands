import { PUBLIC_API_URL } from '$app/env/public';
import { getCurrentAccount, loginAccount, logoutAccount, registerAccount } from '#lib/net/auth.ts';
import {
	createAuthSessionController,
	type AuthNotice,
	type AuthSnapshot,
	type AuthStatus
} from './session-controller.ts';
import {
	AUTH_STORAGE_KEY,
	createDualSessionStorage,
	type StorageLike,
	type StoredSession
} from './storage.ts';

function wrapBrowserStorage(select: () => Storage): StorageLike {
	return {
		getItem: (key) => (typeof window === 'undefined' ? null : select().getItem(key)),
		setItem: (key, value) => {
			if (typeof window !== 'undefined') {
				select().setItem(key, value);
			}
		},
		removeItem: (key) => {
			if (typeof window !== 'undefined') {
				select().removeItem(key);
			}
		}
	};
}

function createAuthSessionStore() {
	let snapshot = $state<AuthSnapshot>({
		status: 'initializing',
		session: null,
		offlineError: null,
		notice: null
	});
	let initialized = false;
	let storageListenerAttached = false;

	const storage = createDualSessionStorage(
		wrapBrowserStorage(() => window.localStorage),
		wrapBrowserStorage(() => window.sessionStorage)
	);

	const controller = createAuthSessionController({
		api: {
			register: (username, password) => registerAccount(PUBLIC_API_URL, username, password),
			login: (username, password) => loginAccount(PUBLIC_API_URL, username, password),
			logout: (token) => logoutAccount(PUBLIC_API_URL, token),
			getCurrentAccount: (token) => getCurrentAccount(PUBLIC_API_URL, token)
		},
		storage,
		onChange: (next) => {
			snapshot = next;
		}
	});

	function attachStorageListener() {
		if (storageListenerAttached || typeof window === 'undefined') return;
		storageListenerAttached = true;
		window.addEventListener('storage', (event: StorageEvent) => {
			if (event.key === null || event.key === AUTH_STORAGE_KEY) {
				void controller.syncFromStorage();
			}
		});
	}

	return {
		get status(): AuthStatus {
			return snapshot.status;
		},
		get session(): StoredSession | null {
			return snapshot.session;
		},
		get isAuthenticated(): boolean {
			return snapshot.status === 'authenticated' && snapshot.session !== null;
		},
		get offlineError(): string | null {
			return snapshot.offlineError;
		},
		get notice(): AuthNotice | null {
			return snapshot.notice;
		},
		async init(): Promise<void> {
			attachStorageListener();
			if (initialized) return;
			initialized = true;
			await controller.init();
		},
		retryInit: () => controller.retryInit(),
		login: (username: string, password: string, rememberMe = true) =>
			controller.login(username, password, rememberMe),
		register: (username: string, password: string) => controller.register(username, password),
		logout: () => controller.logout(),
		invalidateSession: (reason?: string) => controller.invalidateSession(reason),
		consumeNotice: () => controller.consumeNotice()
	};
}

export const authSession = createAuthSessionStore();
