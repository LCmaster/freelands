import { describe, expect, it } from 'vitest';
import type { InventorySlotSnapshot, ItemSummarySnapshot } from '#lib/protocol/index.ts';
import {
	SHOPKEEPER_ARCHETYPE_ID,
	formatPrice,
	formatSlot,
	formatWeightGrams,
	isMerchantEntity,
	itemIcon,
	sellUnitPrice,
	totalCurrencyGold,
	totalEquippedMitigation,
	totalInventoryCount,
	totalInventoryWeightGrams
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

describe('item, shop, and presentation helpers', () => {
	it('identifies merchant entities by archetype_id', () => {
		expect(isMerchantEntity(makeEntity(SHOPKEEPER_ARCHETYPE_ID))).toBe(true);
		expect(isMerchantEntity(makeEntity('/characters/humanoids/inn/innkeeper'))).toBe(false);
		expect(isMerchantEntity(makeEntity(undefined))).toBe(false);
		expect(isMerchantEntity(undefined)).toBe(false);
	});

	it('formats prices, weights from canonical integer grams, and equipment slots', () => {
		expect(formatPrice(0)).toBe('Free');
		expect(formatPrice(-5)).toBe('Free');
		expect(formatPrice(15)).toBe('15g');

		expect(formatWeightGrams(0)).toBe('0 g');
		expect(formatWeightGrams(150)).toBe('150 g');
		expect(formatWeightGrams(1000)).toBe('1 kg');
		expect(formatWeightGrams(1200)).toBe('1.2 kg');
		expect(formatWeightGrams(2500)).toBe('2.5 kg');

		expect(formatSlot('main_hand')).toBe('Main Hand');
		expect(formatSlot('head')).toBe('Head');
		expect(formatSlot('body')).toBe('Body');
		expect(formatSlot('none')).toBe('Material');
		expect(formatSlot('none', 'currency')).toBe('Currency');
	});

	it('computes authoritative inventory counts, gram weights, sell values, and armor mitigation', () => {
		const dagger: ItemSummarySnapshot = {
			definition_id: '/weapons/rusty_dagger',
			instance_id: 'aaaaaaaa-0000-4000-8000-000000000001',
			name: 'Rusty Dagger',
			category: 'weapons',
			type: 'equipment',
			slot: 'main_hand',
			weight: 1000,
			max_stack: 1,
			value: 10,
			quantity: 1,
			base_damage: 10
		};
		const ratTail: ItemSummarySnapshot = {
			definition_id: '/materials/rat_tail',
			name: 'Rat Tail',
			category: 'materials',
			type: 'material',
			slot: 'none',
			weight: 150,
			max_stack: 20,
			value: 6,
			quantity: 3
		};
		const cap: ItemSummarySnapshot = {
			definition_id: '/armor/leather_cap',
			instance_id: 'aaaaaaaa-0000-4000-8000-000000000002',
			name: 'Leather Cap',
			category: 'armor',
			type: 'equipment',
			slot: 'head',
			weight: 1200,
			max_stack: 1,
			value: 15,
			quantity: 1,
			mitigation: 6
		};
		const goldCoins: ItemSummarySnapshot = {
			definition_id: '/currency/gold_coin',
			name: 'Gold Coin',
			category: 'currency',
			type: 'currency',
			slot: 'none',
			weight: 0,
			max_stack: 2147483647,
			value: 1,
			quantity: 44
		};

		const slots: InventorySlotSnapshot[] = [
			{ slot: 0, item: dagger },
			{ slot: 1, item: ratTail },
			{ slot: 2, item: goldCoins }
		];

		expect(totalCurrencyGold(slots)).toBe(44);
		expect(totalInventoryCount(slots)).toBe(48);
		expect(totalInventoryWeightGrams(slots)).toBe(1450);
		expect(formatWeightGrams(totalInventoryWeightGrams(slots))).toBe('1.45 kg');
		expect(sellUnitPrice(dagger)).toBe(5);
		expect(sellUnitPrice(cap)).toBe(7);
		expect(itemIcon(dagger)).toBe('⚔');
		expect(itemIcon(cap)).toBe('🪖');
		expect(itemIcon(ratTail)).toBe('🐾');
		expect(itemIcon(goldCoins)).toBe('🪙');
		expect(totalEquippedMitigation({ head: cap })).toBe(6);
	});
});
