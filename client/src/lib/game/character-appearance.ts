import type { CharacterAppearanceSnapshot } from '#lib/protocol/index.ts';

export type CharacterAppearance = CharacterAppearanceSnapshot;

export type BodyType = string;
export type SkinColorId = string;
export type HairStyleId = string;
export type HairColorId = string;
export type OutfitId = string;
export type OutfitColorId = string;

export interface OptionMeta<T extends string = string> {
	id: T;
	label: string;
}

export interface OutfitOptionMeta<T extends string = string> extends OptionMeta<T> {
	supports_pauldron: boolean;
	supports_hood: boolean;
}

export interface ColorSwatchMeta<T extends string = string> {
	id: T;
	label: string;
	hex: string;
}

export interface AppearanceCatalog {
	version: number;
	default: CharacterAppearance;
	bodies: OptionMeta[];
	outfits: OutfitOptionMeta[];
	hairs: OptionMeta[];
	skin_colors: ColorSwatchMeta[];
	hair_colors: ColorSwatchMeta[];
	outfit_colors: ColorSwatchMeta[];
	presets?: Record<string, CharacterAppearance>;
}

/**
 * Bundled fallback matching `data/characters/appearance.json` for offline startup and unit tests.
 * The server catalog returned by `GET /api/characters/appearance-catalog` is authoritative at runtime.
 */
export const DEFAULT_APPEARANCE_CATALOG: AppearanceCatalog = {
	version: 1,
	default: {
		body: 'male',
		skin_color: 'warm',
		hair: 'simple_parted',
		hair_color: 'chestnut',
		beard: false,
		outfit: 'ranger',
		outfit_color: 'cobalt',
		accent_color: 'umber',
		pauldron: true,
		hood: false
	},
	bodies: [
		{ id: 'male', label: 'Male' },
		{ id: 'female', label: 'Female' }
	],
	outfits: [
		{ id: 'peasant', label: 'Peasant', supports_pauldron: false, supports_hood: false },
		{ id: 'ranger', label: 'Ranger', supports_pauldron: true, supports_hood: true }
	],
	hairs: [
		{ id: 'none', label: 'Bald' },
		{ id: 'simple_parted', label: 'Parted' },
		{ id: 'long', label: 'Long' },
		{ id: 'buns', label: 'Buns' },
		{ id: 'buzzed', label: 'Buzzed' },
		{ id: 'buzzed_female', label: 'Short' }
	],
	skin_colors: [
		{ id: 'fair', label: 'Fair', hex: '#ffe6d6' },
		{ id: 'warm', label: 'Warm', hex: '#f2c5a6' },
		{ id: 'olive', label: 'Olive', hex: '#d9a982' },
		{ id: 'tan', label: 'Tan', hex: '#b8825a' },
		{ id: 'brown', label: 'Brown', hex: '#8a5a3c' },
		{ id: 'deep', label: 'Deep', hex: '#5a3825' }
	],
	hair_colors: [
		{ id: 'chestnut', label: 'Chestnut', hex: '#6e3b1e' },
		{ id: 'dark_brown', label: 'Dark Brown', hex: '#362115' },
		{ id: 'black', label: 'Black', hex: '#1d1b1e' },
		{ id: 'golden_blonde', label: 'Blonde', hex: '#e6b65a' },
		{ id: 'auburn', label: 'Auburn', hex: '#96361b' },
		{ id: 'copper_red', label: 'Copper', hex: '#c45326' },
		{ id: 'silver_grey', label: 'Silver', hex: '#b3b8c2' },
		{ id: 'platinum', label: 'Platinum', hex: '#e2d8be' }
	],
	outfit_colors: [
		{ id: 'forest', label: 'Forest', hex: '#3f6e44' },
		{ id: 'cobalt', label: 'Cobalt', hex: '#3d5f94' },
		{ id: 'crimson', label: 'Crimson', hex: '#8f3232' },
		{ id: 'slate', label: 'Slate', hex: '#555c66' },
		{ id: 'ochre', label: 'Ochre', hex: '#b88635' },
		{ id: 'umber', label: 'Umber', hex: '#6b4c35' },
		{ id: 'violet', label: 'Violet', hex: '#5e467a' },
		{ id: 'linen', label: 'Linen', hex: '#cfc2aa' }
	],
	presets: {}
};

interface CatalogIndex {
	catalog: AppearanceCatalog;
	bodies: Set<string>;
	outfits: Map<string, OutfitOptionMeta>;
	hairs: Set<string>;
	skinColors: Map<string, ColorSwatchMeta>;
	hairColors: Map<string, ColorSwatchMeta>;
	outfitColors: Map<string, ColorSwatchMeta>;
}

function indexCatalog(catalog: AppearanceCatalog): CatalogIndex {
	return {
		catalog,
		bodies: new Set(catalog.bodies.map((o) => o.id)),
		outfits: new Map(catalog.outfits.map((o) => [o.id, o])),
		hairs: new Set(catalog.hairs.map((o) => o.id)),
		skinColors: new Map(catalog.skin_colors.map((s) => [s.id, s])),
		hairColors: new Map(catalog.hair_colors.map((s) => [s.id, s])),
		outfitColors: new Map(catalog.outfit_colors.map((s) => [s.id, s]))
	};
}

let activeIndex: CatalogIndex = indexCatalog(DEFAULT_APPEARANCE_CATALOG);

export function getAppearanceCatalog(): AppearanceCatalog {
	return activeIndex.catalog;
}

export function setAppearanceCatalog(catalog: AppearanceCatalog): void {
	if (
		!catalog ||
		typeof catalog !== 'object' ||
		!Array.isArray(catalog.bodies) ||
		catalog.bodies.length === 0 ||
		!Array.isArray(catalog.outfits) ||
		catalog.outfits.length === 0 ||
		!Array.isArray(catalog.hairs) ||
		catalog.hairs.length === 0 ||
		!Array.isArray(catalog.skin_colors) ||
		catalog.skin_colors.length === 0 ||
		!Array.isArray(catalog.hair_colors) ||
		catalog.hair_colors.length === 0 ||
		!Array.isArray(catalog.outfit_colors) ||
		catalog.outfit_colors.length === 0
	) {
		return;
	}
	activeIndex = indexCatalog(catalog);
}

export const DEFAULT_CHARACTER_APPEARANCE: CharacterAppearance = DEFAULT_APPEARANCE_CATALOG.default;

export function getOutfitMeta(
	outfitId: string,
	catalog: AppearanceCatalog = activeIndex.catalog
): OutfitOptionMeta | undefined {
	if (catalog === activeIndex.catalog) return activeIndex.outfits.get(outfitId);
	return catalog.outfits.find((o) => o.id === outfitId);
}

export function resolveSkinHex(
	skinId: string,
	catalog: AppearanceCatalog = activeIndex.catalog
): string {
	const map =
		catalog === activeIndex.catalog
			? activeIndex.skinColors
			: new Map(catalog.skin_colors.map((s) => [s.id, s]));
	return map.get(skinId)?.hex ?? map.get(catalog.default.skin_color)?.hex ?? '#f2c5a6';
}

export function resolveHairHex(
	hairId: string,
	catalog: AppearanceCatalog = activeIndex.catalog
): string {
	const map =
		catalog === activeIndex.catalog
			? activeIndex.hairColors
			: new Map(catalog.hair_colors.map((s) => [s.id, s]));
	return map.get(hairId)?.hex ?? map.get(catalog.default.hair_color)?.hex ?? '#6e3b1e';
}

export function resolveOutfitHex(
	colorId: string,
	fallbackId?: string,
	catalog: AppearanceCatalog = activeIndex.catalog
): string {
	const map =
		catalog === activeIndex.catalog
			? activeIndex.outfitColors
			: new Map(catalog.outfit_colors.map((s) => [s.id, s]));
	return (
		map.get(colorId)?.hex ??
		(fallbackId ? map.get(fallbackId)?.hex : undefined) ??
		map.get(catalog.default.outfit_color)?.hex ??
		'#3d5f94'
	);
}

export function isValidAppearance(
	value: unknown,
	catalog: AppearanceCatalog = activeIndex.catalog
): value is CharacterAppearance {
	if (typeof value !== 'object' || value === null || Array.isArray(value)) return false;
	const idx = catalog === activeIndex.catalog ? activeIndex : indexCatalog(catalog);
	const a = value as Record<string, unknown>;
	return (
		typeof a.body === 'string' &&
		idx.bodies.has(a.body) &&
		typeof a.skin_color === 'string' &&
		idx.skinColors.has(a.skin_color) &&
		typeof a.hair === 'string' &&
		idx.hairs.has(a.hair) &&
		typeof a.hair_color === 'string' &&
		idx.hairColors.has(a.hair_color) &&
		typeof a.beard === 'boolean' &&
		typeof a.outfit === 'string' &&
		idx.outfits.has(a.outfit) &&
		typeof a.outfit_color === 'string' &&
		idx.outfitColors.has(a.outfit_color) &&
		typeof a.accent_color === 'string' &&
		idx.outfitColors.has(a.accent_color) &&
		typeof a.pauldron === 'boolean' &&
		typeof a.hood === 'boolean'
	);
}

export function normalizeAppearance(
	raw: Partial<CharacterAppearance> | null | undefined,
	catalog: AppearanceCatalog = activeIndex.catalog
): CharacterAppearance {
	const idx = catalog === activeIndex.catalog ? activeIndex : indexCatalog(catalog);
	const d = idx.catalog.default;
	if (!raw || typeof raw !== 'object') return { ...d };
	return {
		body: raw.body && idx.bodies.has(raw.body) ? raw.body : d.body,
		skin_color: raw.skin_color && idx.skinColors.has(raw.skin_color) ? raw.skin_color : d.skin_color,
		hair: raw.hair && idx.hairs.has(raw.hair) ? raw.hair : d.hair,
		hair_color:
			raw.hair_color && idx.hairColors.has(raw.hair_color) ? raw.hair_color : d.hair_color,
		beard: typeof raw.beard === 'boolean' ? raw.beard : d.beard,
		outfit: raw.outfit && idx.outfits.has(raw.outfit) ? raw.outfit : d.outfit,
		outfit_color:
			raw.outfit_color && idx.outfitColors.has(raw.outfit_color)
				? raw.outfit_color
				: d.outfit_color,
		accent_color:
			raw.accent_color && idx.outfitColors.has(raw.accent_color)
				? raw.accent_color
				: d.accent_color,
		pauldron: typeof raw.pauldron === 'boolean' ? raw.pauldron : d.pauldron,
		hood: typeof raw.hood === 'boolean' ? raw.hood : d.hood
	};
}

function pick<T>(items: readonly T[], rng: () => number): T {
	return items[Math.floor(rng() * items.length) % items.length];
}

export function randomizeAppearance(
	rng: () => number = Math.random,
	catalog: AppearanceCatalog = activeIndex.catalog
): CharacterAppearance {
	const body = pick(catalog.bodies, rng).id;
	const outfitMeta = pick(catalog.outfits, rng);
	const preferredHairIds =
		body === 'male'
			? ['simple_parted', 'buzzed', 'long', 'none']
			: ['long', 'buns', 'buzzed_female', 'simple_parted'];
	const hairPool = catalog.hairs.filter((h) => preferredHairIds.includes(h.id));
	const hair = pick(hairPool.length > 0 ? hairPool : catalog.hairs, rng).id;
	return {
		body,
		skin_color: pick(catalog.skin_colors, rng).id,
		hair,
		hair_color: pick(catalog.hair_colors, rng).id,
		beard: body === 'male' ? rng() > 0.55 : false,
		outfit: outfitMeta.id,
		outfit_color: pick(catalog.outfit_colors, rng).id,
		accent_color: pick(catalog.outfit_colors, rng).id,
		pauldron: outfitMeta.supports_pauldron ? rng() > 0.3 : false,
		hood: outfitMeta.supports_hood ? rng() > 0.72 : false
	};
}

/** Key covering only geometry/mesh parts (color changes do NOT change this key). */
export function appearanceMeshKey(
	appearance: CharacterAppearance,
	catalog: AppearanceCatalog = activeIndex.catalog
): string {
	const outfitMeta = getOutfitMeta(appearance.outfit, catalog);
	const showPauldron = Boolean(outfitMeta?.supports_pauldron) && appearance.pauldron;
	const showHood = Boolean(outfitMeta?.supports_hood) && appearance.hood;
	const effectiveHair = showHood ? 'none' : appearance.hair;
	return [
		appearance.body,
		appearance.outfit,
		showPauldron ? 'p1' : 'p0',
		showHood ? 'h1' : 'h0',
		effectiveHair,
		appearance.beard ? 'b1' : 'b0'
	].join('|');
}

export function appearanceFullKey(
	appearance: CharacterAppearance,
	catalog: AppearanceCatalog = activeIndex.catalog
): string {
	return [
		appearanceMeshKey(appearance, catalog),
		appearance.skin_color,
		appearance.hair_color,
		appearance.outfit_color,
		appearance.accent_color
	].join('|');
}

export function summarizeAppearance(
	raw: Partial<CharacterAppearance> | null | undefined,
	catalog: AppearanceCatalog = activeIndex.catalog
): string {
	const a = normalizeAppearance(raw, catalog);
	const bodyLabel = catalog.bodies.find((o) => o.id === a.body)?.label ?? a.body;
	const outfitMeta = getOutfitMeta(a.outfit, catalog);
	const outfitLabel = outfitMeta?.label ?? a.outfit;
	const hairLabel =
		Boolean(outfitMeta?.supports_hood) && a.hood
			? 'Hooded'
			: (catalog.hairs.find((o) => o.id === a.hair)?.label ?? a.hair);
	return `${bodyLabel} · ${outfitLabel} · ${hairLabel}`;
}
