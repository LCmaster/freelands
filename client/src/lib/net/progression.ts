import type { ProgressionCatalogSnapshot } from '#lib/protocol/index.ts';

export async function fetchProgressionCatalog(apiUrl: string): Promise<ProgressionCatalogSnapshot> {
	const base = apiUrl.replace(/\/+$/, '');
	const res = await fetch(`${base}/progression/catalog`, { cache: 'no-store' });
	if (!res.ok) {
		throw new Error(`Failed to fetch progression catalog (HTTP ${res.status})`);
	}
	return (await res.json()) as ProgressionCatalogSnapshot;
}
