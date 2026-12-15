import { describe, expect, it } from 'vitest';
import {
	OUTFITTER_SHOP_OFFERS,
	SHOPKEEPER_ARCHETYPE_ID,
	addInventoryItem,
	formatPrice,
	formatSlot,
	isMerchantEntity,
	totalInventoryCount,
	totalInventoryWeight,
	type InventoryEntry
} from './shop';
import type { EntitySnapshot } from './types';

function makeEntity(archetypeId?: string): EntitySnapshot {
	return {
		id: '55555555-0000-4000-8000-000000000002',
		kind: 'npc',
		...(archetypeId !== undefined ? { archetype_id: archetypeId } : {}),
		name: 'Shop Keeper',
		position: { x: 10, y: 0, z: 5 },
		rotation: { x: 0, y: 0, z: 0, w: 1 }
	};
}

describe('shop helpers and placeholder stock', () => {
	it('contains 3 weapons and 3 armor offers priced at Free', () => {
		expect(OUTFITTER_SHOP_OFFERS).toHaveLength(6);
		expect(OUTFITTER_SHOP_OFFERS.filter((o) => o.item.category === 'weapons')).toHaveLength(3);
		expect(OUTFITTER_SHOP_OFFERS.filter((o) => o.item.category === 'armor')).toHaveLength(3);
		for (const offer of OUTFITTER_SHOP_OFFERS) {
			expect(offer.price).toBe(0);
		}
	});

	it('identifies merchant entities by archetype_id', () => {
		expect(isMerchantEntity(makeEntity(SHOPKEEPER_ARCHETYPE_ID))).toBe(true);
		expect(isMerchantEntity(makeEntity('/characters/humanoids/inn/innkeeper'))).toBe(false);
		expect(isMerchantEntity(makeEntity(undefined))).toBe(false);
		expect(isMerchantEntity(undefined)).toBe(false);
	});

	it('formats prices and equipment slots cleanly', () => {
		expect(formatPrice(0)).toBe('Free');
		expect(formatPrice(-5)).toBe('Free');
		expect(formatPrice(15)).toBe('15g');

		expect(formatSlot('main_hand')).toBe('Main Hand');
		expect(formatSlot('head')).toBe('Head');
		expect(formatSlot('body')).toBe('Body');
	});

	it('adds new items and stacks duplicates without mutating original array', () => {
		const dagger = OUTFITTER_SHOP_OFFERS[0].item;
		const cap = OUTFITTER_SHOP_OFFERS[4].item;

		const initial: InventoryEntry[] = [];
		const afterOne = addInventoryItem(initial, dagger);
		const afterTwo = addInventoryItem(afterOne, cap);
		const afterThree = addInventoryItem(afterTwo, dagger);

		expect(initial).toHaveLength(0);
		expect(afterOne).toEqual([{ item: dagger, quantity: 1 }]);
		expect(afterTwo).toHaveLength(2);
		expect(afterThree).toEqual([
			{ item: dagger, quantity: 2 },
			{ item: cap, quantity: 1 }
		]);

		expect(totalInventoryCount(afterThree)).toBe(3);
		expect(totalInventoryWeight(afterThree)).toBe(3.2);
	});
});
