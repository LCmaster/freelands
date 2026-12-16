import type { CharacterAttributes } from '#lib/net/characters.ts';
import type {
	InventorySlotSnapshot,
	ItemSummarySnapshot,
	MerchantOfferSnapshot
} from '#lib/protocol/index.ts';
import type { EntitySnapshot } from './types';

export const UNARMED_PROFILE = {
	baseDamage: 7.5,
	mightScaling: 0.5,
	attackIntervalMs: 1500,
	range: 2.0
} as const;

export type ItemCategoryFilter = 'all' | 'weapons' | 'armor' | 'consumables' | 'materials';

export const SHOPKEEPER_ARCHETYPE_ID = '/characters/humanoids/merchants/shopkeeper';
export const INNKEEPER_ARCHETYPE_ID = '/characters/humanoids/inn/innkeeper';

export const EQUIPMENT_SLOT_ORDER = [
	'head',
	'main_hand',
	'off_hand',
	'body',
	'shoulders',
	'arms',
	'hands',
	'legs',
	'feet',
	'cape'
] as const;

export function isMerchantEntity(entity: EntitySnapshot | undefined): boolean {
	return Boolean(
		entity &&
		(entity.archetype_id === SHOPKEEPER_ARCHETYPE_ID ||
			entity.archetype_id === INNKEEPER_ARCHETYPE_ID)
	);
}

export function formatPrice(price: number): string {
	return price <= 0 ? 'Free' : `${price}g`;
}

export function formatWeightGrams(grams: number): string {
	if (!Number.isFinite(grams) || grams <= 0) {
		return '0 g';
	}
	if (grams < 1000) {
		return `${Math.round(grams)} g`;
	}
	const kg = grams / 1000;
	const formatted = Number.isInteger(kg) ? String(kg) : kg.toFixed(2).replace(/\.?0+$/, '');
	return `${formatted} kg`;
}

export function formatSlot(slot: string, type?: string): string {
	if (type === 'currency') {
		return 'Currency';
	}
	if (type === 'consumable') {
		return 'Consumable';
	}
	switch (slot) {
		case 'main_hand':
			return 'Main Hand';
		case 'off_hand':
			return 'Off Hand';
		case 'head':
			return 'Head';
		case 'body':
			return 'Body';
		case 'arms':
			return 'Arms';
		case 'shoulders':
			return 'Shoulders';
		case 'hands':
			return 'Hands';
		case 'legs':
			return 'Legs';
		case 'feet':
			return 'Feet';
		case 'cape':
			return 'Cape';
		case 'none':
			return 'Material';
		default:
			return slot;
	}
}

export function itemIcon(item: Pick<ItemSummarySnapshot, 'category' | 'slot' | 'type'>): string {
	if (item.type === 'currency' || item.category === 'currency') return '🪙';
	if (item.type === 'consumable' || item.category === 'consumables') return '🧪';
	if (item.category === 'weapons' || item.slot === 'main_hand') return '⚔';
	if (item.slot === 'head') return '🪖';
	if (item.category === 'armor' || item.slot === 'body') return '🛡';
	if (item.type === 'material' || item.category === 'materials') return '🐾';
	return '🎒';
}

export function formatCooldownMs(ms?: number): string {
	if (!Number.isFinite(ms) || !ms || ms <= 0) {
		return '';
	}
	const sec = ms / 1000;
	return Number.isInteger(sec) ? `${sec}s` : `${sec.toFixed(1).replace(/\.0$/, '')}s`;
}

export function sellUnitPrice(item: Pick<ItemSummarySnapshot, 'value'>): number {
	if (!Number.isFinite(item.value) || item.value <= 1) {
		return 1;
	}
	return Math.max(1, Math.floor(item.value / 2));
}

export function totalCurrencyGold(slots: readonly InventorySlotSnapshot[]): number {
	let total = 0;
	for (const entry of slots) {
		if (entry.item.type === 'currency') {
			const unitValue = entry.item.value > 0 ? entry.item.value : 1;
			total += unitValue * entry.item.quantity;
		}
	}
	return total;
}

export function totalInventoryCount(slots: readonly InventorySlotSnapshot[]): number {
	let count = 0;
	for (const entry of slots) {
		count += entry.item.quantity;
	}
	return count;
}

export function totalInventoryWeightGrams(slots: readonly InventorySlotSnapshot[]): number {
	let total = 0;
	for (const entry of slots) {
		total += entry.item.weight * entry.item.quantity;
	}
	return total;
}

export function totalEquippedMitigation(equipment: Record<string, ItemSummarySnapshot>): number {
	let total = 0;
	for (const item of Object.values(equipment)) {
		if (item.mitigation && item.mitigation > 0) {
			total += item.mitigation;
		}
	}
	return total;
}

export function computeEffectiveDamage(
	equipment: Record<string, ItemSummarySnapshot>,
	attributes?: CharacterAttributes
): number {
	const weapon = equipment.main_hand;
	const baseDamage =
		weapon?.base_damage && weapon.base_damage > 0 ? weapon.base_damage : UNARMED_PROFILE.baseDamage;
	const mightScaling =
		weapon?.base_damage && weapon.base_damage > 0
			? (weapon.might_scaling ?? 0)
			: UNARMED_PROFILE.mightScaling;
	const mult = attributes ? 1 + mightScaling * 0.02 * (attributes.might - 10) : 1;
	return Math.max(1, Math.round(baseDamage * mult));
}

export function computeEffectiveAttackSpeedSec(
	equipment: Record<string, ItemSummarySnapshot>,
	attributes?: CharacterAttributes
): number {
	const weapon = equipment.main_hand;
	const baseIntervalMs =
		weapon?.attack_interval_ms && weapon.attack_interval_ms > 0
			? weapon.attack_interval_ms
			: UNARMED_PROFILE.attackIntervalMs;
	const speedMult = attributes ? Math.max(0.1, 1 + 0.01 * (attributes.quickness - 10)) : 1;
	const sec = baseIntervalMs / 1000 / speedMult;
	return Math.round(sec * 10) / 10;
}

export function formatMightScaling(scaling?: number): string {
	if (scaling === undefined || !Number.isFinite(scaling)) return '';
	if (scaling === 0) return 'None (0×)';
	if (scaling === 0.5) return 'Light (0.5×)';
	if (scaling === 1) return 'Standard (1.0×)';
	if (scaling === 1.5) return 'Heavy (1.5×)';
	return `${scaling}×`;
}

export function formatAttackSpeedTier(intervalMs?: number): string {
	if (!Number.isFinite(intervalMs) || !intervalMs || intervalMs <= 0) return '';
	if (intervalMs <= 1200) return 'Fast';
	if (intervalMs <= 1600) return 'Medium';
	return 'Slow';
}

export function formatItemSubtitle(
	item: Pick<ItemSummarySnapshot, 'type' | 'category' | 'slot' | 'max_stack'>
): string {
	const stackLabel = item.max_stack > 1 ? 'Stackable' : 'Individual Instance';
	if (item.type === 'currency' || item.category === 'currency') {
		return `Currency • ${stackLabel}`;
	}
	if (item.type === 'consumable' || item.category === 'consumables') {
		return `Consumable • ${stackLabel}`;
	}
	if (item.type === 'material' || item.category === 'materials') {
		return `Material • ${stackLabel}`;
	}
	if (item.category === 'weapons') {
		return `Weapon • ${formatSlot(item.slot, item.type)} • ${stackLabel}`;
	}
	if (item.category === 'armor') {
		return `Armor • ${formatSlot(item.slot, item.type)} • ${stackLabel}`;
	}
	if (item.slot && item.slot !== 'none') {
		return `${formatSlot(item.slot, item.type)} • ${stackLabel}`;
	}
	return stackLabel;
}

export interface InventoryGridCell {
	index: number;
	entry: InventorySlotSnapshot | null;
}

export function buildInventoryGrid(
	capacity: number,
	slots: readonly InventorySlotSnapshot[]
): InventoryGridCell[] {
	const size = Math.max(capacity, 20);
	const bySlot = new Map<number, InventorySlotSnapshot>();
	for (const entry of slots) {
		if (entry.slot >= 0 && entry.slot < size) {
			bySlot.set(entry.slot, entry);
		}
	}
	const cells: InventoryGridCell[] = [];
	for (let i = 0; i < size; i++) {
		cells.push({ index: i, entry: bySlot.get(i) ?? null });
	}
	return cells;
}

export function clampDropQuantity(value: number, maxQuantity: number): number {
	if (!Number.isFinite(maxQuantity) || maxQuantity <= 1) {
		return 1;
	}
	const max = Math.trunc(maxQuantity);
	if (!Number.isFinite(value)) {
		return 1;
	}
	return Math.min(max, Math.max(1, Math.trunc(value)));
}

export function maxBuyableQuantity(offer: MerchantOfferSnapshot, gold: number): number {
	if (offer.stock === 0 || (offer.price > 0 && gold < offer.price)) {
		return 0;
	}
	if (offer.item.max_stack <= 1) {
		return 1;
	}
	const byGold =
		offer.price > 0 ? Math.floor(gold / offer.price) : Math.max(offer.item.max_stack, 1);
	const byStock = offer.stock >= 0 ? offer.stock : byGold;
	return Math.max(0, Math.min(byGold, byStock));
}
