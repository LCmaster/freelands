import type { InventorySlotSnapshot, ItemSummarySnapshot } from '#lib/protocol/index.ts';
import type { EntitySnapshot } from './types';

export type ItemCategoryFilter = 'all' | 'weapons' | 'armor' | 'materials';

export const SHOPKEEPER_ARCHETYPE_ID = '/characters/humanoids/merchants/shopkeeper';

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
	return Boolean(entity && entity.archetype_id === SHOPKEEPER_ARCHETYPE_ID);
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
	if (item.category === 'weapons' || item.slot === 'main_hand') return '⚔';
	if (item.slot === 'head') return '🪖';
	if (item.category === 'armor' || item.slot === 'body') return '🛡';
	if (item.type === 'material' || item.category === 'materials') return '🐾';
	return '🎒';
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
