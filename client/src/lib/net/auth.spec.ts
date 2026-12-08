import { describe, expect, it } from 'vitest';
import { AuthError, getCurrentAccount, loginAccount, logoutAccount, registerAccount } from './auth';

describe('HTTP auth client', () => {
	it('registers an account and maps 400/409 errors to AuthError', async () => {
		let capturedUrl = '';
		let capturedBody = '';
		const okFetch: typeof fetch = async (input, init) => {
			capturedUrl = String(input);
			capturedBody = String(init?.body ?? '');
			return new Response(JSON.stringify({ account_id: 'acc-1', username: 'Aldric' }), {
				status: 201,
				headers: { 'Content-Type': 'application/json' }
			});
		};

		const created = await registerAccount(
			'http://localhost:4321/api/',
			'Aldric',
			'secretpass1',
			okFetch
		);
		expect(capturedUrl).toBe('http://localhost:4321/api/auth/register');
		expect(JSON.parse(capturedBody)).toEqual({ username: 'Aldric', password: 'secretpass1' });
		expect(created).toEqual({ account_id: 'acc-1', username: 'Aldric' });

		const conflictFetch: typeof fetch = async () =>
			new Response(JSON.stringify({ error: 'username already taken' }), {
				status: 409,
				headers: { 'Content-Type': 'application/json' }
			});
		await expect(
			registerAccount('http://localhost:4321/api', 'Aldric', 'secretpass1', conflictFetch)
		).rejects.toMatchObject({
			name: 'AuthError',
			status: 409,
			message: 'username already taken'
		} satisfies Partial<AuthError>);
	});

	it('logs in and handles invalid credentials', async () => {
		const okFetch: typeof fetch = async (input) => {
			expect(String(input)).toBe('http://localhost:4321/api/auth/login');
			return new Response(
				JSON.stringify({
					token: 'tok-123',
					expires_at: '2026-12-07T00:00:00Z',
					account_id: 'acc-1',
					username: 'Aldric'
				}),
				{ status: 200, headers: { 'Content-Type': 'application/json' } }
			);
		};

		const session = await loginAccount(
			'http://localhost:4321/api',
			'Aldric',
			'secretpass1',
			okFetch
		);
		expect(session.token).toBe('tok-123');
		expect(session.username).toBe('Aldric');

		const unauthFetch: typeof fetch = async () =>
			new Response(JSON.stringify({ error: 'invalid username or password' }), {
				status: 401,
				headers: { 'Content-Type': 'application/json' }
			});
		await expect(
			loginAccount('http://localhost:4321/api', 'Aldric', 'wrong', unauthFetch)
		).rejects.toMatchObject({
			status: 401,
			message: 'invalid username or password'
		});
	});

	it('logs out with Bearer token and throws AuthError on 401', async () => {
		let capturedAuthHeader = '';
		const okFetch: typeof fetch = async (input, init) => {
			expect(String(input)).toBe('http://localhost:4321/api/auth/logout');
			capturedAuthHeader = new Headers(init?.headers).get('Authorization') ?? '';
			return new Response(null, { status: 204 });
		};

		await logoutAccount('http://localhost:4321/api', 'tok-123', okFetch);
		expect(capturedAuthHeader).toBe('Bearer tok-123');

		const unauthFetch: typeof fetch = async () =>
			new Response(JSON.stringify({ error: 'invalid token' }), {
				status: 401,
				headers: { 'Content-Type': 'application/json' }
			});
		await expect(
			logoutAccount('http://localhost:4321/api', 'bad-tok', unauthFetch)
		).rejects.toMatchObject({
			status: 401,
			message: 'invalid token'
		});
	});

	it('fetches current account via GET /auth/me and throws AuthError on 401', async () => {
		let capturedAuthHeader = '';
		const okFetch: typeof fetch = async (input, init) => {
			expect(String(input)).toBe('http://localhost:4321/api/auth/me');
			expect(init?.method ?? 'GET').toBe('GET');
			capturedAuthHeader = new Headers(init?.headers).get('Authorization') ?? '';
			return new Response(JSON.stringify({ account_id: 'acc-1', username: 'Aldric' }), {
				status: 200,
				headers: { 'Content-Type': 'application/json' }
			});
		};

		const me = await getCurrentAccount('http://localhost:4321/api/', 'tok-123', okFetch);
		expect(capturedAuthHeader).toBe('Bearer tok-123');
		expect(me).toEqual({ account_id: 'acc-1', username: 'Aldric' });

		const unauthFetch: typeof fetch = async () =>
			new Response(JSON.stringify({ error: 'token expired' }), {
				status: 401,
				headers: { 'Content-Type': 'application/json' }
			});
		await expect(
			getCurrentAccount('http://localhost:4321/api', 'expired-tok', unauthFetch)
		).rejects.toMatchObject({
			name: 'AuthError',
			status: 401,
			message: 'token expired'
		});
	});
});
