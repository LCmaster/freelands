import { describe, expect, it } from 'vitest';
import type {
	InventorySlotSnapshot,
	ItemSummarySnapshot,
	MerchantOfferSnapshot
} from '#lib/protocol/index.ts';
import {
	INNKEEPER_ARCHETYPE_ID,
	SHOPKEEPER_ARCHETYPE_ID,
	buildInventoryGrid,
	clampDropQuantity,
	computeEffectiveAttackSpeedSec,
	computeEffectiveDamage,
	formatAttackSpeedTier,
	formatCooldownMs,
	formatItemSubtitle,
	formatMightScaling,
	formatPrice,
	formatSlot,
	formatWeightGrams,
	isMerchantEntity,
	itemIcon,
	maxBuyableQuantity,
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
		expect(isMerchantEntity(makeEntity(INNKEEPER_ARCHETYPE_ID))).toBe(true);
		expect(isMerchantEntity(makeEntity('/characters/humanoids/guards/town_guard'))).toBe(false);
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
		expect(formatSlot('none', 'consumable')).toBe('Consumable');
		expect(formatCooldownMs(5000)).toBe('5s');
		expect(formatCooldownMs(1500)).toBe('1.5s');
		expect(formatCooldownMs(0)).toBe('');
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
		const potion: ItemSummarySnapshot = {
			definition_id: '/consumables/minor_healing_potion',
			name: 'Minor Healing Potion',
			category: 'consumables',
			type: 'consumable',
			slot: 'none',
			weight: 250,
			max_stack: 10,
			value: 12,
			quantity: 2,
			restore_health: 35,
			cooldown_ms: 5000
		};

		const slots: InventorySlotSnapshot[] = [
			{ slot: 0, item: dagger },
			{ slot: 1, item: ratTail },
			{ slot: 2, item: goldCoins },
			{ slot: 3, item: potion }
		];

		expect(totalCurrencyGold(slots)).toBe(44);
		expect(totalInventoryCount(slots)).toBe(50);
		expect(totalInventoryWeightGrams(slots)).toBe(1950);
		expect(formatWeightGrams(totalInventoryWeightGrams(slots))).toBe('1.95 kg');
		expect(sellUnitPrice(dagger)).toBe(5);
		expect(sellUnitPrice(cap)).toBe(7);
		expect(itemIcon(dagger)).toBe('⚔');
		expect(itemIcon(cap)).toBe('🪖');
		expect(itemIcon(ratTail)).toBe('🐾');
		expect(itemIcon(goldCoins)).toBe('🪙');
		expect(itemIcon(potion)).toBe('🧪');
		expect(totalEquippedMitigation({ head: cap })).toBe(6);
	});

	it('computes derived combat summary, subtitles, scalings, and fixed 20-slot grids', () => {
		const attrs = { vigor: 15, might: 20, quickness: 20, acuity: 10, resolve: 10 };
		// Unarmed: 7.5 * (1 + 0.5 * 0.02 * 10) = 7.5 * 1.1 = 8.25 -> 8; speed: 1.5 / 1.1 = 1.36 -> 1.4s
		expect(computeEffectiveDamage({}, attrs)).toBe(8);
		expect(computeEffectiveAttackSpeedSec({}, attrs)).toBe(1.4);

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
			base_damage: 10,
			might_scaling: 0.5,
			attack_interval_ms: 1100,
			range: 2.2
		};
		// Equipped dagger: 10 * 1.1 = 11; speed: 1.1 / 1.1 = 1.0s
		expect(computeEffectiveDamage({ main_hand: dagger }, attrs)).toBe(11);
		expect(computeEffectiveAttackSpeedSec({ main_hand: dagger }, attrs)).toBe(1);

		expect(formatMightScaling(0)).toBe('None (0×)');
		expect(formatMightScaling(0.5)).toBe('Light (0.5×)');
		expect(formatMightScaling(1)).toBe('Standard (1.0×)');
		expect(formatMightScaling(1.5)).toBe('Heavy (1.5×)');

		expect(formatAttackSpeedTier(1100)).toBe('Fast');
		expect(formatAttackSpeedTier(1500)).toBe('Medium');
		expect(formatAttackSpeedTier(1800)).toBe('Slow');

		expect(formatItemSubtitle(dagger)).toBe('Weapon • Main Hand • Individual Instance');
		expect(
			formatItemSubtitle({
				type: 'consumable',
				category: 'consumables',
				slot: 'none',
				max_stack: 10
			})
		).toBe('Consumable • Stackable');

		const grid = buildInventoryGrid(20, [{ slot: 5, item: dagger }]);
		expect(grid).toHaveLength(20);
		expect(grid[0]?.entry).toBeNull();
		expect(grid[5]?.entry?.item.name).toBe('Rusty Dagger');
		expect(grid[19]?.entry).toBeNull();
	});

	it('clamps drop quantity within valid stack bounds', () => {
		expect(clampDropQuantity(0, 10)).toBe(1);
		expect(clampDropQuantity(-3, 10)).toBe(1);
		expect(clampDropQuantity(25, 10)).toBe(10);
		expect(clampDropQuantity(4.9, 10)).toBe(4);
		expect(clampDropQuantity(Number.NaN, 10)).toBe(1);
		expect(clampDropQuantity(5, 1)).toBe(1);
		expect(clampDropQuantity(5, 0)).toBe(1);
		expect(clampDropQuantity(5, Number.NaN)).toBe(1);
		expect(clampDropQuantity(7, 10)).toBe(7);
	});

	it('computes max buyable quantity from stackability, gold, and stock', () => {
		const breadOffer: MerchantOfferSnapshot = {
			item: {
				definition_id: '/consumables/hearty_bread',
				name: 'Hearty Bread',
				category: 'consumables',
				type: 'consumable',
				slot: 'none',
				weight: 300,
				max_stack: 10,
				value: 6,
				quantity: 1
			},
			price: 6,
			stock: -1
		};
		const daggerOffer: MerchantOfferSnapshot = {
			item: {
				definition_id: '/weapons/rusty_dagger',
				name: 'Rusty Dagger',
				category: 'weapons',
				type: 'equipment',
				slot: 'main_hand',
				weight: 1000,
				max_stack: 1,
				value: 10,
				quantity: 1
			},
			price: 10,
			stock: 5
		};

		expect(maxBuyableQuantity(breadOffer, 5)).toBe(0);
		expect(maxBuyableQuantity(breadOffer, 6)).toBe(1);
		expect(maxBuyableQuantity(breadOffer, 35)).toBe(5);
		expect(maxBuyableQuantity({ ...breadOffer, stock: 3 }, 100)).toBe(3);
		expect(maxBuyableQuantity({ ...breadOffer, stock: 0 }, 100)).toBe(0);
		expect(maxBuyableQuantity({ ...breadOffer, price: 0, stock: -1 }, 0)).toBe(10);

		expect(maxBuyableQuantity(daggerOffer, 9)).toBe(0);
		expect(maxBuyableQuantity(daggerOffer, 100)).toBe(1);
		expect(maxBuyableQuantity({ ...daggerOffer, stock: 0 }, 100)).toBe(0);
	});
});
