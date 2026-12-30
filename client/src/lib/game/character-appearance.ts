import type { CharacterAppearanceSnapshot } from '#lib/protocol/index.ts';

export type CharacterAppearance = CharacterAppearanceSnapshot;

export type BodyType = CharacterAppearance['body'];
export type SkinColorId = CharacterAppearance['skin_color'];
export type HairStyleId = CharacterAppearance['hair'];
export type HairColorId = CharacterAppearance['hair_color'];
export type OutfitId = CharacterAppearance['outfit'];
export type OutfitColorId = CharacterAppearance['outfit_color'];

export interface OptionMeta<T extends string> {
	id: T;
	label: string;
}

export interface ColorSwatchMeta<T extends string> {
	id: T;
	label: string;
	hex: string;
}

export const BODY_OPTIONS: readonly OptionMeta<BodyType>[] = [
	{ id: 'male', label: 'Male' },
	{ id: 'female', label: 'Female' }
];

export const OUTFIT_OPTIONS: readonly OptionMeta<OutfitId>[] = [
	{ id: 'peasant', label: 'Peasant' },
	{ id: 'ranger', label: 'Ranger' }
];

export const HAIR_OPTIONS: readonly OptionMeta<HairStyleId>[] = [
	{ id: 'none', label: 'Bald' },
	{ id: 'simple_parted', label: 'Parted' },
	{ id: 'long', label: 'Long' },
	{ id: 'buns', label: 'Buns' },
	{ id: 'buzzed', label: 'Buzzed' },
	{ id: 'buzzed_female', label: 'Short' }
];

export const SKIN_PALETTE: readonly ColorSwatchMeta<SkinColorId>[] = [
	{ id: 'fair', label: 'Fair', hex: '#ffe6d6' },
	{ id: 'warm', label: 'Warm', hex: '#f2c5a6' },
	{ id: 'olive', label: 'Olive', hex: '#d9a982' },
	{ id: 'tan', label: 'Tan', hex: '#b8825a' },
	{ id: 'brown', label: 'Brown', hex: '#8a5a3c' },
	{ id: 'deep', label: 'Deep', hex: '#5a3825' }
];

export const HAIR_PALETTE: readonly ColorSwatchMeta<HairColorId>[] = [
	{ id: 'chestnut', label: 'Chestnut', hex: '#6e3b1e' },
	{ id: 'dark_brown', label: 'Dark Brown', hex: '#362115' },
	{ id: 'black', label: 'Black', hex: '#1d1b1e' },
	{ id: 'golden_blonde', label: 'Blonde', hex: '#e6b65a' },
	{ id: 'auburn', label: 'Auburn', hex: '#96361b' },
	{ id: 'copper_red', label: 'Copper', hex: '#c45326' },
	{ id: 'silver_grey', label: 'Silver', hex: '#b3b8c2' },
	{ id: 'platinum', label: 'Platinum', hex: '#e2d8be' }
];

export const OUTFIT_PALETTE: readonly ColorSwatchMeta<OutfitColorId>[] = [
	{ id: 'forest', label: 'Forest', hex: '#3f6e44' },
	{ id: 'cobalt', label: 'Cobalt', hex: '#3d5f94' },
	{ id: 'crimson', label: 'Crimson', hex: '#8f3232' },
	{ id: 'slate', label: 'Slate', hex: '#555c66' },
	{ id: 'ochre', label: 'Ochre', hex: '#b88635' },
	{ id: 'umber', label: 'Umber', hex: '#6b4c35' },
	{ id: 'violet', label: 'Violet', hex: '#5e467a' },
	{ id: 'linen', label: 'Linen', hex: '#cfc2aa' }
];

export const SKIN_HEX: Record<SkinColorId, string> = {
	fair: '#ffe6d6',
	warm: '#f2c5a6',
	olive: '#d9a982',
	tan: '#b8825a',
	brown: '#8a5a3c',
	deep: '#5a3825'
};

export const HAIR_HEX: Record<HairColorId, string> = {
	chestnut: '#6e3b1e',
	dark_brown: '#362115',
	black: '#1d1b1e',
	golden_blonde: '#e6b65a',
	auburn: '#96361b',
	copper_red: '#c45326',
	silver_grey: '#b3b8c2',
	platinum: '#e2d8be'
};

export const OUTFIT_HEX: Record<OutfitColorId, string> = {
	forest: '#3f6e44',
	cobalt: '#3d5f94',
	crimson: '#8f3232',
	slate: '#555c66',
	ochre: '#b88635',
	umber: '#6b4c35',
	violet: '#5e467a',
	linen: '#cfc2aa'
};

const VALID_BODIES = new Set<string>(BODY_OPTIONS.map((o) => o.id));
const VALID_SKIN = new Set<string>(SKIN_PALETTE.map((o) => o.id));
const VALID_HAIR = new Set<string>(HAIR_OPTIONS.map((o) => o.id));
const VALID_HAIR_COLORS = new Set<string>(HAIR_PALETTE.map((o) => o.id));
const VALID_OUTFITS = new Set<string>(OUTFIT_OPTIONS.map((o) => o.id));
const VALID_OUTFIT_COLORS = new Set<string>(OUTFIT_PALETTE.map((o) => o.id));

export const DEFAULT_CHARACTER_APPEARANCE: CharacterAppearance = {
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
};

export function isValidAppearance(value: unknown): value is CharacterAppearance {
	if (typeof value !== 'object' || value === null || Array.isArray(value)) return false;
	const a = value as Record<string, unknown>;
	return (
		typeof a.body === 'string' &&
		VALID_BODIES.has(a.body) &&
		typeof a.skin_color === 'string' &&
		VALID_SKIN.has(a.skin_color) &&
		typeof a.hair === 'string' &&
		VALID_HAIR.has(a.hair) &&
		typeof a.hair_color === 'string' &&
		VALID_HAIR_COLORS.has(a.hair_color) &&
		typeof a.beard === 'boolean' &&
		typeof a.outfit === 'string' &&
		VALID_OUTFITS.has(a.outfit) &&
		typeof a.outfit_color === 'string' &&
		VALID_OUTFIT_COLORS.has(a.outfit_color) &&
		typeof a.accent_color === 'string' &&
		VALID_OUTFIT_COLORS.has(a.accent_color) &&
		typeof a.pauldron === 'boolean' &&
		typeof a.hood === 'boolean'
	);
}

export function normalizeAppearance(
	raw: Partial<CharacterAppearance> | null | undefined
): CharacterAppearance {
	const d = DEFAULT_CHARACTER_APPEARANCE;
	if (!raw || typeof raw !== 'object') return { ...d };
	return {
		body: raw.body && VALID_BODIES.has(raw.body) ? raw.body : d.body,
		skin_color: raw.skin_color && VALID_SKIN.has(raw.skin_color) ? raw.skin_color : d.skin_color,
		hair: raw.hair && VALID_HAIR.has(raw.hair) ? raw.hair : d.hair,
		hair_color:
			raw.hair_color && VALID_HAIR_COLORS.has(raw.hair_color) ? raw.hair_color : d.hair_color,
		beard: typeof raw.beard === 'boolean' ? raw.beard : d.beard,
		outfit: raw.outfit && VALID_OUTFITS.has(raw.outfit) ? raw.outfit : d.outfit,
		outfit_color:
			raw.outfit_color && VALID_OUTFIT_COLORS.has(raw.outfit_color)
				? raw.outfit_color
				: d.outfit_color,
		accent_color:
			raw.accent_color && VALID_OUTFIT_COLORS.has(raw.accent_color)
				? raw.accent_color
				: d.accent_color,
		pauldron: typeof raw.pauldron === 'boolean' ? raw.pauldron : d.pauldron,
		hood: typeof raw.hood === 'boolean' ? raw.hood : d.hood
	};
}

function pick<T>(items: readonly T[], rng: () => number): T {
	return items[Math.floor(rng() * items.length) % items.length];
}

export function randomizeAppearance(rng: () => number = Math.random): CharacterAppearance {
	const body = pick(BODY_OPTIONS, rng).id;
	const outfit = pick(OUTFIT_OPTIONS, rng).id;
	const hairPool: HairStyleId[] =
		body === 'male'
			? ['simple_parted', 'buzzed', 'long', 'none']
			: ['long', 'buns', 'buzzed_female', 'simple_parted'];
	return {
		body,
		skin_color: pick(SKIN_PALETTE, rng).id,
		hair: pick(hairPool, rng),
		hair_color: pick(HAIR_PALETTE, rng).id,
		beard: body === 'male' ? rng() > 0.55 : false,
		outfit,
		outfit_color: pick(OUTFIT_PALETTE, rng).id,
		accent_color: pick(OUTFIT_PALETTE, rng).id,
		pauldron: outfit === 'ranger' ? rng() > 0.3 : false,
		hood: outfit === 'ranger' ? rng() > 0.72 : false
	};
}

/** Key covering only geometry/mesh parts (color changes do NOT change this key). */
export function appearanceMeshKey(appearance: CharacterAppearance): string {
	const showPauldron = appearance.outfit === 'ranger' && appearance.pauldron;
	const showHood = appearance.outfit === 'ranger' && appearance.hood;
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

export function appearanceFullKey(appearance: CharacterAppearance): string {
	return [
		appearanceMeshKey(appearance),
		appearance.skin_color,
		appearance.hair_color,
		appearance.outfit_color,
		appearance.accent_color
	].join('|');
}

export function summarizeAppearance(raw: Partial<CharacterAppearance> | null | undefined): string {
	const a = normalizeAppearance(raw);
	const bodyLabel = BODY_OPTIONS.find((o) => o.id === a.body)?.label ?? 'Male';
	const outfitLabel = OUTFIT_OPTIONS.find((o) => o.id === a.outfit)?.label ?? 'Ranger';
	const hairLabel =
		a.outfit === 'ranger' && a.hood
			? 'Hooded'
			: (HAIR_OPTIONS.find((o) => o.id === a.hair)?.label ?? 'Parted');
	return `${bodyLabel} · ${outfitLabel} · ${hairLabel}`;
}
