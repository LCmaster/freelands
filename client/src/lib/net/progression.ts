import type { ProgressionCatalogSnapshot } from '#lib/protocol/index.ts';

export async function fetchProgressionCatalog(apiUrl: string): Promise<ProgressionCatalogSnapshot> {
	const base = apiUrl.replace(/\/+$/, '');
	const res = await fetch(`${base}/progression/catalog`);
	if (!res.ok) {
		throw new Error(`Failed to fetch progression catalog (HTTP ${res.status})`);
	}
	return (await res.json()) as ProgressionCatalogSnapshot;
}
