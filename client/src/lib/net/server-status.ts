export type ServerStatus =
	| {
			online: true;
			name: string;
			version: string;
			protocolVersion: string;
			uptimeSeconds: number;
	  }
	| {
			online: false;
			error: string;
	  };

interface ServerInfoPayload {
	name: string;
	version: string;
	protocol: {
		version: string;
	};
}

interface ServerHealthPayload {
	status: string;
	uptime: number;
}

export async function fetchServerStatus(
	apiUrl: string,
	fetchFn: typeof fetch = fetch
): Promise<ServerStatus> {
	const baseUrl = apiUrl.replace(/\/+$/, '');
	try {
		const [infoRes, healthRes] = await Promise.all([
			fetchFn(`${baseUrl}/info`),
			fetchFn(`${baseUrl}/health`)
		]);

		if (!infoRes.ok) {
			return { online: false, error: `Server returned HTTP ${infoRes.status}` };
		}
		if (!healthRes.ok) {
			return { online: false, error: `Server returned HTTP ${healthRes.status}` };
		}

		const info = (await infoRes.json()) as ServerInfoPayload;
		const health = (await healthRes.json()) as ServerHealthPayload;

		return {
			online: true,
			name: info.name,
			version: info.version,
			protocolVersion: info.protocol.version,
			uptimeSeconds: health.uptime
		};
	} catch (err) {
		return {
			online: false,
			error: err instanceof Error ? err.message : 'Server unreachable'
		};
	}
}
