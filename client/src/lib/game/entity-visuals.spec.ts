import { describe, expect, it } from 'vitest';
import { getEntityVisualMeta, shouldHideProceduralShell } from './entity-visuals';
import type { EntitySnapshot } from './types';

function makeEntity(overrides: Partial<EntitySnapshot> = {}): EntitySnapshot {
	return {
		id: 'entity-1',
		kind: 'npc',
		name: 'Entity',
		position: { x: 0, y: 0, z: 0 },
		rotation: { x: 0, y: 0, z: 0, w: 1 },
		...overrides
	};
}

describe('getEntityVisualMeta', () => {
	it('colors local players indigo and other players emerald', () => {
		const player = makeEntity({ kind: 'player', name: 'Hero' });
		const localMeta = getEntityVisualMeta(player, true);
		const remoteMeta = getEntityVisualMeta(player, false);

		expect(localMeta.bodyColor).toBe('#4f46e5');
		expect(localMeta.headColor).toBe('#818cf8');
		expect(remoteMeta.bodyColor).toBe('#059669');
		expect(remoteMeta.headColor).toBe('#34d399');
	});

	it('identifies merchants via merchant.open action instead of hardcoded archetype', () => {
		const innkeeper = makeEntity({
			kind: 'npc',
			archetype_id: '/characters/humanoids/innkeeper',
			interactable: { action: 'merchant.open', label: 'Trade', range: 2.5 }
		});
		const guard = makeEntity({
			kind: 'npc',
			archetype_id: '/characters/humanoids/guard',
			interactable: { action: 'npc.talk', label: 'Talk', range: 2.5 }
		});

		const merchantMeta = getEntityVisualMeta(innkeeper, false);
		const npcMeta = getEntityVisualMeta(guard, false);

		expect(merchantMeta.isMerchant).toBe(true);
		expect(merchantMeta.bodyColor).toBe('#0f766e');
		expect(npcMeta.isMerchant).toBe(false);
		expect(npcMeta.bodyColor).toBe('#d97706');
	});

	it('computes creature variant heights and corpse sink parameters', () => {
		const rat = makeEntity({
			kind: 'creature',
			archetype_id: '/creatures/wildlife/rat',
			health: { current: 0, maximum: 20 }
		});
		const wolf = makeEntity({
			kind: 'creature',
			archetype_id: '/creatures/wildlife/wolf',
			interactable: { action: 'target.attack', label: 'Attack', range: 2 }
		});

		const ratMeta = getEntityVisualMeta(rat, false);
		expect(ratMeta.creatureVariant).toBe('rat');
		expect(ratMeta.isEntityDead).toBe(true);
		expect(ratMeta.nameplateY).toBe(1.45);
		expect(ratMeta.baseDeadY).toBe(0.14);
		expect(ratMeta.sinkDepth).toBe(0.55);

		const wolfMeta = getEntityVisualMeta(wolf, false);
		expect(wolfMeta.creatureVariant).toBe('wolf');
		expect(wolfMeta.isEntityDead).toBe(false);
		expect(wolfMeta.isAttackable).toBe(true);
		expect(wolfMeta.nameplateY).toBe(2.1);
		expect(wolfMeta.promptY).toBe(1.35);
		expect(wolfMeta.hitY).toBe(1.65);
		expect(wolfMeta.baseDeadY).toBe(0.28);
		expect(wolfMeta.sinkDepth).toBe(0.95);
	});

	it('handles loot bags and world items visibility rules', () => {
		const lootBag = makeEntity({
			kind: 'object',
			archetype_id: '/objects/containers/loot_bag',
			interactable: { action: 'container.open', label: 'Loot', range: 2.5 }
		});
		const worldItem = makeEntity({
			kind: 'item',
			interactable: { action: 'item.pickup', label: 'Pick up', range: 2 }
		});
		const staticItem = makeEntity({ kind: 'item' });

		const bagMeta = getEntityVisualMeta(lootBag, false);
		expect(bagMeta.isLootBag).toBe(true);
		expect(bagMeta.showBaseNameplate).toBe(true);
		expect(bagMeta.nameplateY).toBe(1.35);

		expect(getEntityVisualMeta(worldItem, false).showBaseNameplate).toBe(true);
		expect(getEntityVisualMeta(staticItem, false).showBaseNameplate).toBe(false);
	});

	it('assigns generous click colliders per entity kind', () => {
		const rat = makeEntity({
			kind: 'creature',
			archetype_id: '/creatures/wildlife/rat'
		});
		const wolf = makeEntity({
			kind: 'creature',
			archetype_id: '/creatures/wildlife/wolf'
		});
		const lootBag = makeEntity({
			kind: 'object',
			archetype_id: '/objects/containers/loot_bag'
		});
		const worldItem = makeEntity({ kind: 'item' });
		const door = makeEntity({
			kind: 'object',
			archetype_id: 'inn_door'
		});
		const npc = makeEntity({ kind: 'npc' });

		expect(getEntityVisualMeta(rat, false).clickCollider).toEqual({
			shape: 'cylinder',
			radius: 0.75,
			height: 0.85,
			yOffset: 0.425
		});
		expect(getEntityVisualMeta(wolf, false).clickCollider).toEqual({
			shape: 'cylinder',
			radius: 0.95,
			height: 1.35,
			yOffset: 0.675
		});
		expect(getEntityVisualMeta(lootBag, false).clickCollider).toEqual({
			shape: 'cylinder',
			radius: 0.75,
			height: 1.0,
			yOffset: 0.5
		});
		expect(getEntityVisualMeta(worldItem, false).clickCollider).toEqual({
			shape: 'cylinder',
			radius: 0.7,
			height: 0.8,
			yOffset: 0.4
		});
		expect(getEntityVisualMeta(door, false).clickCollider).toEqual({
			shape: 'box',
			width: 1.8,
			height: 2.5,
			depth: 1.0,
			yOffset: 1.25
		});
		const gatePortal = makeEntity({
			kind: 'object',
			name: "Town Skirt's Forest Entrance",
			archetype_id: '/structures/doors/wooden/inn_door'
		});
		expect(getEntityVisualMeta(gatePortal, false).clickCollider).toEqual({
			shape: 'box',
			width: 7.0,
			height: 4.6,
			depth: 2.2,
			yOffset: 2.3
		});
		expect(getEntityVisualMeta(npc, false).clickCollider).toEqual({
			shape: 'cylinder',
			radius: 0.85,
			height: 2.1,
			yOffset: 1.05
		});
	});

	it('recognizes canonical wooden door archetypes and suppresses only building/door shells on authored stages', () => {
		const canonicalDoor = makeEntity({
			kind: 'object',
			archetype_id: '/structures/doors/wooden/inn_door',
			interactable: { action: 'door.open', label: 'Enter', range: 3.5 }
		});
		const building = makeEntity({
			kind: 'location',
			archetype_id: '/structures/buildings/inn/inn_building'
		});
		const fountain = makeEntity({
			kind: 'object',
			archetype_id: '/props/town/fountain'
		});
		const player = makeEntity({ kind: 'player' });
		const npc = makeEntity({ kind: 'npc' });
		const creature = makeEntity({ kind: 'creature', archetype_id: '/creatures/wildlife/wolf' });
		const item = makeEntity({ kind: 'item' });
		const lootBag = makeEntity({ kind: 'object', archetype_id: '/objects/containers/loot_bag' });
		const woodenCrate = makeEntity({
			kind: 'object',
			archetype_id: '/props/inn/wooden_crate',
			interactable: { action: 'container.open', label: "Search Traveler's Chest", range: 3.0 }
		});

		const doorMeta = getEntityVisualMeta(canonicalDoor, false);
		const crateMeta = getEntityVisualMeta(woodenCrate, false);
		expect(doorMeta.isDoor).toBe(true);
		expect(crateMeta.isWoodenCrate).toBe(true);

		expect(shouldHideProceduralShell(canonicalDoor, doorMeta, true)).toBe(true);
		expect(shouldHideProceduralShell(woodenCrate, crateMeta, true)).toBe(true);
		expect(shouldHideProceduralShell(building, getEntityVisualMeta(building, false), true)).toBe(
			true
		);

		// Never hide dynamic actors, creatures, items, loot bags, or unresolved props.
		expect(shouldHideProceduralShell(fountain, getEntityVisualMeta(fountain, false), true)).toBe(
			false
		);
		expect(shouldHideProceduralShell(player, getEntityVisualMeta(player, true), true)).toBe(false);
		expect(shouldHideProceduralShell(npc, getEntityVisualMeta(npc, false), true)).toBe(false);
		expect(shouldHideProceduralShell(creature, getEntityVisualMeta(creature, false), true)).toBe(
			false
		);
		expect(shouldHideProceduralShell(item, getEntityVisualMeta(item, false), true)).toBe(false);
		expect(shouldHideProceduralShell(lootBag, getEntityVisualMeta(lootBag, false), true)).toBe(
			false
		);

		// Legacy stages (hideAuthoredShells = false) keep every procedural shell visible.
		expect(shouldHideProceduralShell(canonicalDoor, doorMeta, false)).toBe(false);
		expect(shouldHideProceduralShell(woodenCrate, crateMeta, false)).toBe(false);
		expect(shouldHideProceduralShell(building, getEntityVisualMeta(building, false), false)).toBe(
			false
		);
	});

	it('assigns distinct role colors for living town NPC archetypes', () => {
		const guard = getEntityVisualMeta(
			makeEntity({ kind: 'npc', archetype_id: '/characters/humanoids/guards/town_guard' }),
			false
		);
		const merchant = getEntityVisualMeta(
			makeEntity({ kind: 'npc', archetype_id: '/characters/humanoids/townsfolk/market_merchant' }),
			false
		);
		const scholar = getEntityVisualMeta(
			makeEntity({ kind: 'npc', archetype_id: '/characters/humanoids/townsfolk/town_scholar' }),
			false
		);
		const craftsman = getEntityVisualMeta(
			makeEntity({ kind: 'npc', archetype_id: '/characters/humanoids/townsfolk/town_craftsman' }),
			false
		);
		const traveler = getEntityVisualMeta(
			makeEntity({ kind: 'npc', archetype_id: '/characters/humanoids/townsfolk/town_traveler' }),
			false
		);
		const civilian = getEntityVisualMeta(
			makeEntity({ kind: 'npc', archetype_id: '/characters/humanoids/townsfolk/town_civilian' }),
			false
		);
		const fallback = getEntityVisualMeta(makeEntity({ kind: 'npc' }), false);

		expect(guard.bodyColor).toBe('#1d4ed8');
		expect(guard.headColor).toBe('#93c5fd');
		expect(merchant.isMerchant).toBe(true);
		expect(merchant.bodyColor).toBe('#0f766e');
		expect(scholar.isScholar).toBe(true);
		expect(scholar.bodyColor).toBe('#312e81');
		expect(craftsman.bodyColor).toBe('#9a3412');
		expect(craftsman.headColor).toBe('#fdba74');
		expect(traveler.bodyColor).toBe('#15803d');
		expect(traveler.headColor).toBe('#86efac');
		expect(civilian.bodyColor).toBe('#b45309');
		expect(civilian.headColor).toBe('#fde68a');
		expect(fallback.bodyColor).toBe('#d97706');
		expect(fallback.headColor).toBe('#fbbf24');

		const colors = [
			guard.bodyColor,
			merchant.bodyColor,
			scholar.bodyColor,
			craftsman.bodyColor,
			traveler.bodyColor,
			civilian.bodyColor,
			fallback.bodyColor
		];
		expect(new Set(colors).size).toBe(colors.length);
	});
});
