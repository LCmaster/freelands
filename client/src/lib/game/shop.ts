import type { EntitySnapshot } from './types';

export type ItemCategory = 'weapons' | 'armor';
export type EquipmentSlot = 'main_hand' | 'head' | 'body';

export interface ItemDefinition {
	id: string;
	name: string;
	category: ItemCategory;
	slot: EquipmentSlot;
	weight: number;
	description: string;
}

export interface ShopOffer {
	item: ItemDefinition;
	price: number;
}

export interface InventoryEntry {
	item: ItemDefinition;
	quantity: number;
}

export const SHOPKEEPER_ARCHETYPE_ID = '/characters/humanoids/merchants/shopkeeper';

// Client placeholder shop inventory mirroring data/items/{weapons,armor}.json and data/shops/outfitter.json
// until the server implements shop/inventory protocol messages.
export const OUTFITTER_SHOP_OFFERS: ShopOffer[] = [
	{
		item: {
			id: 'rusty_dagger',
			name: 'Rusty Dagger',
			category: 'weapons',
			slot: 'main_hand',
			weight: 1.0,
			description: 'A pitted iron dagger with a worn leather grip, quick in close quarters.'
		},
		price: 0
	},
	{
		item: {
			id: 'worn_shortsword',
			name: 'Worn Shortsword',
			category: 'weapons',
			slot: 'main_hand',
			weight: 2.5,
			description: 'A balanced steel blade bearing nicks from past skirmishes.'
		},
		price: 0
	},
	{
		item: {
			id: 'woodcutters_axe',
			name: "Woodcutter's Axe",
			category: 'weapons',
			slot: 'main_hand',
			weight: 4.0,
			description: 'A heavy felling axe that trades speed for raw chopping force.'
		},
		price: 0
	},
	{
		item: {
			id: 'padded_tunic',
			name: 'Padded Tunic',
			category: 'armor',
			slot: 'body',
			weight: 3.0,
			description: 'Quilted linen layers stitched to soften blunt blows.'
		},
		price: 0
	},
	{
		item: {
			id: 'leather_cap',
			name: 'Leather Cap',
			category: 'armor',
			slot: 'head',
			weight: 1.2,
			description: 'A simple stitched hide cap offering light head protection.'
		},
		price: 0
	},
	{
		item: {
			id: 'boiled_leather_jerkin',
			name: 'Boiled Leather Jerkin',
			category: 'armor',
			slot: 'body',
			weight: 4.5,
			description: 'Hardened cuirass shaped over hot wax for sturdy torso defense.'
		},
		price: 0
	}
];

export function isMerchantEntity(entity: EntitySnapshot | undefined): boolean {
	return Boolean(entity && entity.archetype_id === SHOPKEEPER_ARCHETYPE_ID);
}

export function formatPrice(price: number): string {
	return price <= 0 ? 'Free' : `${price}g`;
}

export function formatSlot(slot: EquipmentSlot): string {
	switch (slot) {
		case 'main_hand':
			return 'Main Hand';
		case 'head':
			return 'Head';
		case 'body':
			return 'Body';
	}
}

export function addInventoryItem(
	items: readonly InventoryEntry[],
	item: ItemDefinition
): InventoryEntry[] {
	const existingIndex = items.findIndex((entry) => entry.item.id === item.id);
	if (existingIndex === -1) {
		return [...items, { item, quantity: 1 }];
	}
	return items.map((entry, index) =>
		index === existingIndex ? { ...entry, quantity: entry.quantity + 1 } : entry
	);
}

export function totalInventoryWeight(items: readonly InventoryEntry[]): number {
	let total = 0;
	for (const entry of items) {
		total += entry.item.weight * entry.quantity;
	}
	return Number(total.toFixed(1));
}

export function totalInventoryCount(items: readonly InventoryEntry[]): number {
	let count = 0;
	for (const entry of items) {
		count += entry.quantity;
	}
	return count;
}
