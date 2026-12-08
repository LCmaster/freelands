import { describe, expect, it } from 'vitest';
import { fetchServerStatus } from './server-status';

describe('server status HTTP client', () => {
	it('returns online metadata when /info and /health succeed', async () => {
		const okFetch: typeof fetch = async (input) => {
			const url = String(input);
			if (url === 'http://localhost:4321/api/info') {
				return new Response(
					JSON.stringify({
						name: 'Freelands',
						version: '0.1.0',
						protocol: { version: '0.1.0', supported_versions: ['0.1.0'] },
						endpoints: { http: '/api', websocket: '/ws' }
					}),
					{ status: 200, headers: { 'Content-Type': 'application/json' } }
				);
			}
			if (url === 'http://localhost:4321/api/health') {
				return new Response(JSON.stringify({ status: 'ok', uptime: 42 }), {
					status: 200,
					headers: { 'Content-Type': 'application/json' }
				});
			}
			throw new Error(`unexpected url: ${url}`);
		};

		const status = await fetchServerStatus('http://localhost:4321/api/', okFetch);
		expect(status).toEqual({
			online: true,
			name: 'Freelands',
			version: '0.1.0',
			protocolVersion: '0.1.0',
			uptimeSeconds: 42
		});
	});

	it('returns offline status when an endpoint returns non-2xx or rejects', async () => {
		const errorFetch: typeof fetch = async () =>
			new Response('Service Unavailable', { status: 503, statusText: 'Service Unavailable' });

		const httpFail = await fetchServerStatus('http://localhost:4321/api', errorFetch);
		expect(httpFail).toEqual({
			online: false,
			error: 'Server returned HTTP 503'
		});

		const networkFailFetch: typeof fetch = async () => {
			throw new TypeError('Failed to fetch');
		};
		const netFail = await fetchServerStatus('http://localhost:4321/api', networkFailFetch);
		expect(netFail).toEqual({
			online: false,
			error: 'Failed to fetch'
		});
	});
});
