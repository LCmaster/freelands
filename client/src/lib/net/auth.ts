export interface RegisterResponse {
	account_id: string;
	username: string;
}

export interface LoginResponse {
	token: string;
	expires_at: string;
	account_id: string;
	username: string;
}

export interface MeResponse {
	account_id: string;
	username: string;
}

export class AuthError extends Error {
	readonly status: number;

	constructor(message: string, status: number) {
		super(message);
		this.name = 'AuthError';
		this.status = status;
	}
}

function normalizeBaseUrl(apiUrl: string): string {
	return apiUrl.replace(/\/+$/, '');
}

async function readErrorMessage(res: Response): Promise<string> {
	try {
		const data = (await res.json()) as { error?: unknown };
		if (typeof data?.error === 'string' && data.error.trim().length > 0) {
			return data.error;
		}
	} catch {
		// Fall back to HTTP status text when error body is absent or non-JSON.
	}
	return res.statusText || `HTTP ${res.status}`;
}

export async function registerAccount(
	apiUrl: string,
	username: string,
	password: string,
	fetchFn: typeof fetch = fetch
): Promise<RegisterResponse> {
	const res = await fetchFn(`${normalizeBaseUrl(apiUrl)}/auth/register`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ username, password })
	});
	if (!res.ok) {
		throw new AuthError(await readErrorMessage(res), res.status);
	}
	return (await res.json()) as RegisterResponse;
}

export async function loginAccount(
	apiUrl: string,
	username: string,
	password: string,
	fetchFn: typeof fetch = fetch
): Promise<LoginResponse> {
	const res = await fetchFn(`${normalizeBaseUrl(apiUrl)}/auth/login`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ username, password })
	});
	if (!res.ok) {
		throw new AuthError(await readErrorMessage(res), res.status);
	}
	return (await res.json()) as LoginResponse;
}

export async function logoutAccount(
	apiUrl: string,
	token: string,
	fetchFn: typeof fetch = fetch
): Promise<void> {
	const res = await fetchFn(`${normalizeBaseUrl(apiUrl)}/auth/logout`, {
		method: 'POST',
		headers: { Authorization: `Bearer ${token}` }
	});
	if (!res.ok) {
		throw new AuthError(await readErrorMessage(res), res.status);
	}
}

export async function getCurrentAccount(
	apiUrl: string,
	token: string,
	fetchFn: typeof fetch = fetch
): Promise<MeResponse> {
	const res = await fetchFn(`${normalizeBaseUrl(apiUrl)}/auth/me`, {
		method: 'GET',
		headers: { Authorization: `Bearer ${token}` }
	});
	if (!res.ok) {
		throw new AuthError(await readErrorMessage(res), res.status);
	}
	return (await res.json()) as MeResponse;
}
