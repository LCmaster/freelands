import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import {
	Action,
	ErrorCategory,
	ErrorCode,
	encodeClientRequest,
	errorCategory,
	errorSubsystem,
	isServerError,
	parseServerMessage,
	type ClientRequest
} from './index';

interface ValidFixture {
	name: string;
	direction: 'c2s' | 's2c';
	message: Record<string, unknown>;
}

interface InvalidFixture {
	name: string;
	raw: string;
	expected_code: number;
}

const fixturesDir = resolve(import.meta.dirname, '../../../../docs/protocol-fixtures');
const validFixtures: ValidFixture[] = JSON.parse(
	readFileSync(resolve(fixturesDir, 'valid.json'), 'utf8')
);
const invalidFixtures: InvalidFixture[] = JSON.parse(
	readFileSync(resolve(fixturesDir, 'invalid.json'), 'utf8')
);

describe('shared protocol fixtures', () => {
	it('parses every valid s2c fixture', () => {
		const s2c = validFixtures.filter((f) => f.direction === 's2c');
		expect(s2c.length).toBeGreaterThan(0);

		for (const fixture of s2c) {
			const raw = JSON.stringify(fixture.message);
			const parsed = parseServerMessage(raw);
			expect(parsed, `fixture ${fixture.name} failed to parse`).not.toBeNull();
			expect(parsed?.type).toBe(fixture.message.type);
			expect(parsed?.action).toBe(fixture.message.action);
			expect(parsed?.request_id).toBe(fixture.message.request_id);
		}
	});

	it('encodes every valid c2s fixture to matching JSON', () => {
		const c2s = validFixtures.filter((f) => f.direction === 'c2s');
		expect(c2s.length).toBeGreaterThan(0);

		for (const fixture of c2s) {
			const encoded = encodeClientRequest(fixture.message as unknown as ClientRequest);
			expect(JSON.parse(encoded)).toEqual(fixture.message);
		}
	});

	it('rejects every invalid fixture when parsing as server message', () => {
		expect(invalidFixtures.length).toBeGreaterThan(0);

		for (const fixture of invalidFixtures) {
			expect(
				parseServerMessage(fixture.raw),
				`fixture ${fixture.name} should have been rejected`
			).toBeNull();
		}
	});

	it('extracts category and subsystem from 4-digit CSNN error codes', () => {
		expect(errorCategory(ErrorCode.InvalidPayload)).toBe(ErrorCategory.Protocol);
		expect(errorSubsystem(ErrorCode.InvalidPayload)).toBe(0);
		expect(errorCategory(ErrorCode.UnsupportedVersion)).toBe(ErrorCategory.Protocol);
		expect(errorSubsystem(ErrorCode.UnsupportedVersion)).toBe(1);
		expect(errorCategory(ErrorCode.OutOfRange)).toBe(ErrorCategory.Gameplay);
		expect(errorSubsystem(ErrorCode.OutOfRange)).toBe(2);
		expect(isServerError(ErrorCode.Internal)).toBe(true);
		expect(isServerError(ErrorCode.OutOfRange)).toBe(false);
		expect(ErrorCode.Unauthorized).toBe(2003);
		expect(errorCategory(ErrorCode.Unauthorized)).toBe(ErrorCategory.Session);
		expect(ErrorCode.AuthTimeout).toBe(2004);
		expect(errorCategory(ErrorCode.AuthTimeout)).toBe(ErrorCategory.Session);
	});

	it('rejects snapshots with invalid door component shapes', () => {
		const invalidSnapshot = JSON.stringify({
			type: 'event',
			action: 'snapshot',
			payload: {
				stage_id: '11111111-1111-4111-8111-111111111111',
				tick: 1,
				entities: [
					{
						id: '11111111-0000-4000-8000-000000000003',
						kind: 'object',
						archetype_id: 'inn_door',
						position: { x: 0, y: 0, z: 0 },
						rotation: { x: 0, y: 0, z: 0, w: 1 },
						door: { is_open: 'yes' }
					}
				]
			}
		});

		expect(parseServerMessage(invalidSnapshot)).toBeNull();
	});

	it('rejects invalid player.move responses', () => {
		expect(
			parseServerMessage(
				JSON.stringify({
					type: 'response',
					action: 'player.move',
					request_id: 'req-3',
					payload: { success: 'yes' }
				})
			)
		).toBeNull();

		expect(
			parseServerMessage(
				JSON.stringify({
					type: 'event',
					action: 'player.move',
					payload: { success: true }
				})
			)
		).toBeNull();
	});

	it('parses local_entity_id on initial snapshots and rejects malformed values', () => {
		const handshakeFixture = validFixtures.find((f) => f.name === 'handshake_request');
		const initialFixture = validFixtures.find((f) => f.name === 'initial_snapshot');
		const periodicFixture = validFixtures.find((f) => f.name === 'snapshot');

		expect(handshakeFixture).toBeDefined();
		expect(initialFixture).toBeDefined();
		expect(periodicFixture).toBeDefined();

		const parsedInitial = parseServerMessage(JSON.stringify(initialFixture!.message));
		expect(parsedInitial?.action).toBe('snapshot');
		if (parsedInitial?.action === 'snapshot') {
			const localId = parsedInitial.payload.local_entity_id;
			expect(localId).toBeTruthy();
			expect(localId).not.toBe(
				(handshakeFixture!.message.payload as { character_id: string }).character_id
			);
			const localPlayer = parsedInitial.payload.entities.find(
				(e) => e.id === localId && e.kind === 'player'
			);
			expect(localPlayer).toBeDefined();
			expect(localPlayer?.name).toBe('Aldric');
			expect(localPlayer?.health).toEqual({ current: 125, maximum: 125 });
		}

		const parsedPeriodic = parseServerMessage(JSON.stringify(periodicFixture!.message));
		expect(parsedPeriodic?.action).toBe('snapshot');
		if (parsedPeriodic?.action === 'snapshot') {
			expect(parsedPeriodic.payload.local_entity_id).toBeUndefined();
			const player = parsedPeriodic.payload.entities.find((e) => e.kind === 'player');
			expect(player?.name).toBe('Aldric');
			expect(player?.health).toEqual({ current: 125, maximum: 125 });
		}

		for (const badLocalId of [123, '', '   ', null]) {
			const malformed = JSON.stringify({
				type: 'event',
				action: 'snapshot',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					tick: 1,
					local_entity_id: badLocalId,
					entities: []
				}
			});
			expect(parseServerMessage(malformed)).toBeNull();
		}

		for (const badEntity of [
			{
				id: 'a1111111-1111-4111-8111-111111111111',
				kind: 'player',
				name: 123,
				position: { x: 0, y: 0, z: 0 },
				rotation: { x: 0, y: 0, z: 0, w: 1 }
			},
			{
				id: 'a1111111-1111-4111-8111-111111111111',
				kind: 'player',
				position: { x: 0, y: 0, z: 0 },
				rotation: { x: 0, y: 0, z: 0, w: 1 },
				health: { current: -1, maximum: 100 }
			},
			{
				id: 'a1111111-1111-4111-8111-111111111111',
				kind: 'player',
				position: { x: 0, y: 0, z: 0 },
				rotation: { x: 0, y: 0, z: 0, w: 1 },
				health: { current: 100, maximum: 'bad' }
			},
			{
				id: 'a1111111-1111-4111-8111-111111111111',
				kind: 'player',
				position: { x: 0, y: 0, z: 0 },
				rotation: { x: 0, y: 0, z: 0, w: 1 },
				health: { current: 100 }
			}
		]) {
			const malformed = JSON.stringify({
				type: 'event',
				action: 'snapshot',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					tick: 1,
					entities: [badEntity]
				}
			});
			expect(parseServerMessage(malformed)).toBeNull();
		}
	});

	it('parses entity.died events and rejects malformed payloads', () => {
		const killedFixture = validFixtures.find((f) => f.name === 'entity_died');
		const envFixture = validFixtures.find((f) => f.name === 'entity_died_environmental');
		expect(killedFixture).toBeDefined();
		expect(envFixture).toBeDefined();

		const parsedKilled = parseServerMessage(JSON.stringify(killedFixture!.message));
		expect(parsedKilled?.action).toBe('entity.died');
		if (parsedKilled?.action === 'entity.died') {
			expect(parsedKilled.payload.stage_id).toBe('11111111-1111-4111-8111-111111111111');
			expect(parsedKilled.payload.entity_id).toBe('a1111111-1111-4111-8111-111111111111');
			expect(parsedKilled.payload.killer_id).toBe('b2222222-2222-4222-8222-222222222222');
		}

		const parsedEnv = parseServerMessage(JSON.stringify(envFixture!.message));
		expect(parsedEnv?.action).toBe('entity.died');
		if (parsedEnv?.action === 'entity.died') {
			expect(parsedEnv.payload.killer_id).toBeUndefined();
		}

		for (const bad of [
			{
				type: 'response',
				action: 'entity.died',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					entity_id: 'a1111111-1111-4111-8111-111111111111'
				}
			},
			{
				type: 'event',
				action: 'entity.died',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					entity_id: ''
				}
			},
			{
				type: 'event',
				action: 'entity.died',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					entity_id: 'a1111111-1111-4111-8111-111111111111',
					killer_id: ''
				}
			},
			{
				type: 'event',
				action: 'entity.died',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					entity_id: 'a1111111-1111-4111-8111-111111111111',
					killer_id: 123
				}
			}
		]) {
			expect(parseServerMessage(JSON.stringify(bad))).toBeNull();
		}
	});

	it('parses player.respawned events and rejects malformed payloads', () => {
		const respawnFixture = validFixtures.find((f) => f.name === 'player_respawned');
		expect(respawnFixture).toBeDefined();

		const parsed = parseServerMessage(JSON.stringify(respawnFixture!.message));
		expect(parsed?.action).toBe('player.respawned');
		if (parsed?.action === 'player.respawned') {
			expect(parsed.payload.stage_id).toBe('11111111-1111-4111-8111-111111111111');
			expect(parsed.payload.character_id).toBe('550e8400-e29b-41d4-a716-446655440000');
			expect(parsed.payload.entity_id).toBe('a1111111-1111-4111-8111-111111111111');
			expect(parsed.payload.position).toEqual({ x: 20, y: 0, z: 20 });
			expect(parsed.payload.rotation).toEqual({ x: 0, y: 0, z: 0, w: 1 });
		}

		for (const bad of [
			{
				type: 'response',
				action: 'player.respawned',
				payload: respawnFixture!.message.payload
			},
			{
				type: 'event',
				action: 'player.respawned',
				payload: {
					...(respawnFixture!.message.payload as Record<string, unknown>),
					entity_id: ''
				}
			},
			{
				type: 'event',
				action: 'player.respawned',
				payload: {
					...(respawnFixture!.message.payload as Record<string, unknown>),
					position: { x: 'bad', y: 0, z: 0 }
				}
			}
		]) {
			expect(parseServerMessage(JSON.stringify(bad))).toBeNull();
		}
	});

	it('parses attack events and rejects malformed payloads', () => {
		const startedFixture = validFixtures.find((f) => f.name === 'attack_started');
		const executedFixture = validFixtures.find((f) => f.name === 'attack_executed');
		const stoppedFixture = validFixtures.find((f) => f.name === 'attack_stopped');
		expect(startedFixture).toBeDefined();
		expect(executedFixture).toBeDefined();
		expect(stoppedFixture).toBeDefined();

		const started = parseServerMessage(JSON.stringify(startedFixture!.message));
		expect(started?.action).toBe('attack.started');
		if (started?.action === 'attack.started') {
			expect(started.payload.attacker_id).toBe('a1111111-1111-4111-8111-111111111111');
			expect(started.payload.target_id).toBe('c3333333-3333-4333-8333-333333333333');
		}

		const executed = parseServerMessage(JSON.stringify(executedFixture!.message));
		expect(executed?.action).toBe('attack.executed');
		if (executed?.action === 'attack.executed') {
			expect(executed.payload.damage).toBe(5);
		}

		const stopped = parseServerMessage(JSON.stringify(stoppedFixture!.message));
		expect(stopped?.action).toBe('attack.stopped');

		for (const bad of [
			{
				type: 'response',
				action: 'attack.started',
				payload: startedFixture!.message.payload
			},
			{
				type: 'event',
				action: 'attack.started',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					attacker_id: '',
					target_id: 'c3333333-3333-4333-8333-333333333333'
				}
			},
			{
				type: 'event',
				action: 'attack.executed',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					attacker_id: 'a1111111-1111-4111-8111-111111111111',
					target_id: 'c3333333-3333-4333-8333-333333333333',
					damage: -1
				}
			},
			{
				type: 'event',
				action: 'attack.stopped',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					attacker_id: 'a1111111-1111-4111-8111-111111111111'
				}
			}
		]) {
			expect(parseServerMessage(JSON.stringify(bad))).toBeNull();
		}
	});

	it('parses player.resources events and rejects malformed payloads', () => {
		const withStamina = parseServerMessage(
			JSON.stringify({
				type: 'event',
				action: 'player.resources',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					entity_id: 'a1111111-1111-4111-8111-111111111111',
					stamina: { current: 85, maximum: 110 }
				}
			})
		);
		expect(withStamina?.action).toBe('player.resources');
		if (withStamina?.action === 'player.resources') {
			expect(withStamina.payload.entity_id).toBe('a1111111-1111-4111-8111-111111111111');
			expect(withStamina.payload.stamina).toEqual({ current: 85, maximum: 110 });
		}

		const withoutStamina = parseServerMessage(
			JSON.stringify({
				type: 'event',
				action: 'player.resources',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					entity_id: 'a1111111-1111-4111-8111-111111111111'
				}
			})
		);
		expect(withoutStamina?.action).toBe('player.resources');
		if (withoutStamina?.action === 'player.resources') {
			expect(withoutStamina.payload.stamina).toBeUndefined();
		}

		for (const bad of [
			{
				type: 'response',
				action: 'player.resources',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					entity_id: 'a1111111-1111-4111-8111-111111111111'
				}
			},
			{
				type: 'event',
				action: 'player.resources',
				payload: {
					stage_id: '',
					entity_id: 'a1111111-1111-4111-8111-111111111111'
				}
			},
			{
				type: 'event',
				action: 'player.resources',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					entity_id: ''
				}
			},
			{
				type: 'event',
				action: 'player.resources',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					entity_id: 'a1111111-1111-4111-8111-111111111111',
					stamina: { current: -1, maximum: 110 }
				}
			},
			{
				type: 'event',
				action: 'player.resources',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					entity_id: 'a1111111-1111-4111-8111-111111111111',
					stamina: { current: 85, maximum: 'bad' }
				}
			}
		]) {
			expect(parseServerMessage(JSON.stringify(bad))).toBeNull();
		}
	});

	it('parses world item EntitySnapshot fields and validates quantity', () => {
		const valid = parseServerMessage(
			JSON.stringify({
				type: 'event',
				action: 'snapshot',
				payload: {
					stage_id: '55555555-5555-4555-8555-555555555555',
					tick: 1,
					entities: [
						{
							id: '55555555-0000-4000-8000-000000000007',
							kind: 'item',
							item_id: '/weapons/rusty_dagger',
							quantity: 1,
							name: 'Rusty Dagger',
							position: { x: 8.8, y: 0, z: 7.6 },
							rotation: { x: 0, y: 0, z: 0, w: 1 },
							interactable: {
								action: 'item.pickup',
								label: 'Pick up Rusty Dagger',
								range: 2.5
							}
						}
					]
				}
			})
		);
		expect(valid?.action).toBe('snapshot');
		if (valid?.action === 'snapshot') {
			expect(valid.payload.entities[0]?.item_id).toBe('/weapons/rusty_dagger');
			expect(valid.payload.entities[0]?.quantity).toBe(1);
			expect(valid.payload.entities[0]?.interactable?.action).toBe(Action.ItemPickup);
		}

		for (const badQty of [0, -1, 1.5, '2']) {
			const invalid = parseServerMessage(
				JSON.stringify({
					type: 'event',
					action: 'snapshot',
					payload: {
						stage_id: '55555555-5555-4555-8555-555555555555',
						tick: 1,
						entities: [
							{
								id: '55555555-0000-4000-8000-000000000007',
								kind: 'item',
								item_id: '/weapons/rusty_dagger',
								quantity: badQty,
								position: { x: 8.8, y: 0, z: 7.6 },
								rotation: { x: 0, y: 0, z: 0, w: 1 }
							}
						]
					}
				})
			);
			expect(invalid).toBeNull();
		}
	});

	it('parses player EntitySnapshot appearance and rejects malformed appearance', () => {
		const valid = parseServerMessage(
			JSON.stringify({
				type: 'event',
				action: 'snapshot',
				payload: {
					stage_id: '55555555-5555-4555-8555-555555555555',
					tick: 2,
					entities: [
						{
							id: '55555555-0000-4000-8000-000000000099',
							kind: 'player',
							name: 'Lyra',
							position: { x: 0, y: 0, z: 0 },
							rotation: { x: 0, y: 0, z: 0, w: 1 },
							appearance: {
								body: 'female',
								skin_color: 'olive',
								hair: 'long',
								hair_color: 'copper_red',
								beard: false,
								outfit: 'ranger',
								outfit_color: 'forest',
								accent_color: 'ochre',
								pauldron: true,
								hood: false
							}
						}
					]
				}
			})
		);
		expect(valid?.action).toBe('snapshot');
		if (valid?.action === 'snapshot') {
			expect(valid.payload.entities[0]?.appearance?.body).toBe('female');
			expect(valid.payload.entities[0]?.appearance?.outfit_color).toBe('forest');
		}

		const invalid = parseServerMessage(
			JSON.stringify({
				type: 'event',
				action: 'snapshot',
				payload: {
					stage_id: '55555555-5555-4555-8555-555555555555',
					tick: 2,
					entities: [
						{
							id: '55555555-0000-4000-8000-000000000099',
							kind: 'player',
							position: { x: 0, y: 0, z: 0 },
							rotation: { x: 0, y: 0, z: 0, w: 1 },
							appearance: {
								body: '',
								skin_color: 'olive',
								hair: 'long',
								hair_color: 'copper_red',
								beard: false,
								outfit: 'ranger',
								outfit_color: 'forest',
								accent_color: 'ochre',
								pauldron: true,
								hood: false
							}
						}
					]
				}
			})
		);
		expect(invalid).toBeNull();
	});

	it('parses optional presentation metadata on stage.load and rejects malformed presentation', () => {
		const valid = parseServerMessage(
			JSON.stringify({
				type: 'event',
				action: 'stage.load',
				payload: {
					stage_id: '22222222-2222-4222-8222-222222222222',
					stage_name: 'The Inn',
					stage_slug: 'inn',
					visual_asset: '/api/stages/inn/visual.glb',
					presentation: {
						background_color: '#1c1917',
						hide_authored_shells: true,
						camera: { offset: [-26, 28, 30], view_span: 26, near: 0.5, far: 300 },
						lighting: {
							point_lights: [
								{ position: [-7.8, 1.6, -9.0], color: '#ff7b1c', intensity: 28, distance: 18 }
							]
						},
						atmosphere: {
							fog: { color: '#bddcf0', near: 120, far: 280 },
							bloom: { enabled: true, threshold: 1.05, strength: 0.28, radius: 0.38 }
						}
					}
				}
			})
		);
		expect(valid?.action).toBe('stage.load');
		if (valid?.action === 'stage.load') {
			expect(valid.payload.presentation?.background_color).toBe('#1c1917');
			expect(valid.payload.presentation?.lighting?.point_lights?.length).toBe(1);
		}

		const invalid = parseServerMessage(
			JSON.stringify({
				type: 'event',
				action: 'stage.load',
				payload: {
					stage_id: '22222222-2222-4222-8222-222222222222',
					stage_name: 'The Inn',
					presentation: {
						atmosphere: {
							fog: { color: '#bddcf0', near: 200, far: 100 }
						}
					}
				}
			})
		);
		expect(invalid).toBeNull();
	});

	it('parses player.inventory, container, inventory.use/drop, and merchant responses and encodes item requests', () => {
		const sampleItem = {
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

		const goldCoin = {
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

		const invMsg = parseServerMessage(
			JSON.stringify({
				type: 'event',
				action: 'player.inventory',
				payload: {
					stage_id: '55555555-5555-4555-8555-555555555555',
					entity_id: 'bbbbbbbb-0000-4000-8000-000000000001',
					capacity: 20,
					slots: [
						{ slot: 0, item: sampleItem },
						{ slot: 1, item: goldCoin }
					],
					equipment: {
						head: {
							...sampleItem,
							definition_id: '/armor/leather_cap',
							slot: 'head',
							mitigation: 6
						}
					}
				}
			})
		);
		expect(invMsg?.action).toBe('player.inventory');
		if (invMsg?.action === 'player.inventory') {
			expect(invMsg.payload.slots[0]?.item.name).toBe('Rusty Dagger');
			expect(invMsg.payload.slots[0]?.item.might_scaling).toBe(0.5);
			expect(invMsg.payload.slots[0]?.item.attack_interval_ms).toBe(1100);
			expect(invMsg.payload.slots[0]?.item.range).toBe(2.2);
			expect(invMsg.payload.slots[1]?.item.type).toBe('currency');
			expect(invMsg.payload.slots[1]?.item.quantity).toBe(44);
			expect(invMsg.payload.equipment.head?.mitigation).toBe(6);
		}

		const openBagMsg = parseServerMessage(
			JSON.stringify({
				type: 'response',
				action: 'container.open',
				request_id: 'req-open-1',
				payload: {
					target_id: '33333333-0000-4000-8000-000000000006',
					name: 'Supply Crate',
					items: [{ slot: 0, item: sampleItem }]
				}
			})
		);
		expect(openBagMsg?.type).toBe('response');
		expect(openBagMsg?.action).toBe('container.open');
		if (openBagMsg?.action === 'container.open') {
			expect(openBagMsg.request_id).toBe('req-open-1');
			expect(openBagMsg.payload.items).toHaveLength(1);
		}

		const takeBagMsg = parseServerMessage(
			JSON.stringify({
				type: 'response',
				action: 'container.take',
				request_id: 'req-take-1',
				payload: {
					target_id: '33333333-0000-4000-8000-000000000006',
					name: 'Supply Crate',
					items: []
				}
			})
		);
		expect(takeBagMsg?.type).toBe('response');
		expect(takeBagMsg?.action).toBe('container.take');

		expect(
			parseServerMessage(
				JSON.stringify({
					type: 'event',
					action: 'container.contents',
					payload: {
						target_id: '33333333-0000-4000-8000-000000000006',
						name: 'Supply Crate',
						items: []
					}
				})
			)
		).toBeNull();

		const shopMsg = parseServerMessage(
			JSON.stringify({
				type: 'response',
				action: 'merchant.open',
				request_id: 'req-mopen-1',
				payload: {
					target_id: '55555555-0000-4000-8000-000000000002',
					name: 'Shop Keeper',
					greeting: 'Shop Keeper: Welcome to the Outfitter!',
					offers: [{ item: sampleItem, price: 10, stock: -1 }]
				}
			})
		);
		expect(shopMsg?.type).toBe('response');
		expect(shopMsg?.action).toBe('merchant.open');
		if (shopMsg?.action === 'merchant.open') {
			expect(shopMsg.payload.greeting).toBe('Shop Keeper: Welcome to the Outfitter!');
		}

		const shopBuyMsg = parseServerMessage(
			JSON.stringify({
				type: 'response',
				action: 'merchant.buy',
				request_id: 'req-mbuy-1',
				payload: {
					target_id: '55555555-0000-4000-8000-000000000002',
					name: 'Shop Keeper',
					offers: [{ item: sampleItem, price: 10, stock: 2 }]
				}
			})
		);
		expect(shopBuyMsg?.type).toBe('response');
		expect(shopBuyMsg?.action).toBe('merchant.buy');

		expect(
			parseServerMessage(
				JSON.stringify({
					type: 'event',
					action: 'merchant.catalog',
					payload: {
						target_id: '55555555-0000-4000-8000-000000000002',
						name: 'Shop Keeper',
						offers: []
					}
				})
			)
		).toBeNull();
		expect(
			parseServerMessage(
				JSON.stringify({
					type: 'event',
					action: 'server.broadcast',
					payload: { message: 'hi' }
				})
			)
		).toBeNull();

		const encodedEquip = encodeClientRequest({
			type: 'request',
			action: Action.InventoryEquip,
			request_id: 'req-1',
			payload: { slot: 0 }
		});
		expect(JSON.parse(encodedEquip)).toMatchObject({
			action: 'inventory.equip',
			payload: { slot: 0 }
		});

		const encodedUse = encodeClientRequest({
			type: 'request',
			action: Action.InventoryUse,
			request_id: 'req-use-1',
			payload: { slot: 2 }
		});
		expect(JSON.parse(encodedUse)).toMatchObject({
			action: 'inventory.use',
			payload: { slot: 2 }
		});

		const useResp = parseServerMessage(
			JSON.stringify({
				type: 'response',
				action: 'inventory.use',
				request_id: 'req-use-1',
				payload: {
					slot: 2,
					item_id: '/consumables/hearty_bread',
					health_restored: 20,
					stamina_restored: 25,
					cooldown_ms: 3000
				}
			})
		);
		expect(useResp?.type).toBe('response');
		expect(useResp?.action).toBe('inventory.use');
		if (useResp?.action === 'inventory.use') {
			expect(useResp.payload.health_restored).toBe(20);
			expect(useResp.payload.stamina_restored).toBe(25);
			expect(useResp.payload.cooldown_ms).toBe(3000);
		}

		const encodedDrop = encodeClientRequest({
			type: 'request',
			action: Action.InventoryDrop,
			request_id: 'req-drop-1',
			payload: { slot: 1, quantity: 3 }
		});
		expect(JSON.parse(encodedDrop)).toMatchObject({
			action: 'inventory.drop',
			payload: { slot: 1, quantity: 3 }
		});

		const dropResp = parseServerMessage(
			JSON.stringify({
				type: 'response',
				action: 'inventory.drop',
				request_id: 'req-drop-1',
				payload: {
					slot: 1,
					item_id: '/materials/rat_tail',
					quantity: 3,
					bag_id: 'cccccccc-0000-4000-8000-000000000001'
				}
			})
		);
		expect(dropResp?.type).toBe('response');
		expect(dropResp?.action).toBe('inventory.drop');
		if (dropResp?.action === 'inventory.drop') {
			expect(dropResp.payload.quantity).toBe(3);
			expect(dropResp.payload.bag_id).toBe('cccccccc-0000-4000-8000-000000000001');
		}
	});

	it('encodes and parses M4 progression, loadout, and toggle messages', () => {
		expect(
			JSON.parse(
				encodeClientRequest({
					type: 'request',
					action: Action.TechniqueDiscover,
					request_id: 't1',
					payload: { technique_id: '/blades/quick_slash' }
				})
			)
		).toMatchObject({
			action: 'technique.discover',
			payload: { technique_id: '/blades/quick_slash' }
		});

		expect(
			JSON.parse(
				encodeClientRequest({
					type: 'request',
					action: Action.LoadoutUpdate,
					request_id: 'l1',
					payload: { technique_ids: ['/blades/quick_slash', '/restoration/mend'] }
				})
			)
		).toMatchObject({
			action: 'loadout.update',
			payload: { technique_ids: ['/blades/quick_slash', '/restoration/mend'] }
		});

		expect(
			JSON.parse(
				encodeClientRequest({
					type: 'request',
					action: Action.TechniqueToggle,
					request_id: 'g1',
					payload: { technique_id: '/unarmed/steadfast_breath', active: true }
				})
			)
		).toMatchObject({
			action: 'technique.toggle',
			payload: { technique_id: '/unarmed/steadfast_breath', active: true }
		});

		const progEvt = parseServerMessage(
			JSON.stringify({
				type: 'event',
				action: 'player.progression',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					entity_id: 'a1111111-1111-4111-8111-111111111111',
					proficiencies: {
						heavy_arms: 0,
						blades: 263,
						stealth: 0,
						marksmanship: 0,
						wildcraft: 0,
						artifice: 0,
						arcana: 57,
						restoration: 0,
						unarmed: 0
					},
					highest_stratum: 'apprentice',
					global_capacity: 55,
					masteries: [
						{
							discipline_id: 'unarmed',
							primary: { label: 'Unarmed base', endpoints_pending: true },
							secondary: { label: 'Stamina cost', current_percent: 0, max_percent: -25 }
						}
					],
					discovered_techniques: ['/blades/quick_slash'],
					loadout: ['/blades/quick_slash'],
					equipped_status: [
						{
							technique_id: '/blades/quick_slash',
							usable: false,
							unavailable_reason: 'Requires compatible weapon (blades)',
							sustained_active: false
						}
					],
					at_place_of_contemplation: true
				}
			})
		);
		expect(progEvt?.action).toBe('player.progression');
		if (progEvt?.action === 'player.progression') {
			expect(progEvt.payload.global_capacity).toBe(55);
			expect(progEvt.payload.equipped_status[0].usable).toBe(false);
			expect(progEvt.payload.at_place_of_contemplation).toBe(true);
		}
	});

	it('encodes technique.use and parses focus and technique runtime state', () => {
		expect(
			JSON.parse(
				encodeClientRequest({
					type: 'request',
					action: Action.TechniqueUse,
					request_id: 'u1',
					payload: { technique_id: '/blades/quick_slash' }
				})
			)
		).toMatchObject({
			action: 'technique.use',
			payload: { technique_id: '/blades/quick_slash' }
		});

		const resEvt = parseServerMessage(
			JSON.stringify({
				type: 'event',
				action: 'player.resources',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					entity_id: 'a1111111-1111-4111-8111-111111111111',
					stamina: { current: 85, maximum: 110 },
					focus: { current: 80, maximum: 100 }
				}
			})
		);
		expect(resEvt?.action).toBe('player.resources');
		if (resEvt?.action === 'player.resources') {
			expect(resEvt.payload.focus).toEqual({ current: 80, maximum: 100 });
		}

		const useResp = parseServerMessage(
			JSON.stringify({
				type: 'response',
				action: 'technique.use',
				request_id: 'u1',
				payload: {
					technique_id: '/restoration/mend',
					cooldown_ms: 8000,
					restored_health: 25
				}
			})
		);
		expect(useResp?.action).toBe('technique.use');
		if (useResp?.action === 'technique.use') {
			expect(useResp.payload.restored_health).toBe(25);
			expect(useResp.payload.cooldown_ms).toBe(8000);
		}

		const progRuntimeEvt = parseServerMessage(
			JSON.stringify({
				type: 'event',
				action: 'player.progression',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					entity_id: 'a1111111-1111-4111-8111-111111111111',
					proficiencies: { blades: 20 },
					highest_stratum: 'novice',
					global_capacity: 30,
					masteries: [],
					discovered_techniques: ['/blades/quick_slash'],
					loadout: ['/blades/quick_slash'],
					equipped_status: [{ technique_id: '/blades/quick_slash', usable: true }],
					at_place_of_contemplation: false,
					queued_technique_id: '/blades/quick_slash',
					cooldowns_ms: { '/restoration/mend': 4500 }
				}
			})
		);
		expect(progRuntimeEvt?.action).toBe('player.progression');
		if (progRuntimeEvt?.action === 'player.progression') {
			expect(progRuntimeEvt.payload.queued_technique_id).toBe('/blades/quick_slash');
			expect(progRuntimeEvt.payload.cooldowns_ms).toEqual({ '/restoration/mend': 4500 });
		}
	});

	it('encodes and parses contemplation.open interaction messages', () => {
		expect(
			JSON.parse(
				encodeClientRequest({
					type: 'request',
					action: Action.ContemplationOpen,
					request_id: 'c1',
					payload: { target_id: '66666666-0000-4000-8000-000000000002' }
				})
			)
		).toMatchObject({
			action: 'contemplation.open',
			payload: { target_id: '66666666-0000-4000-8000-000000000002' }
		});

		const resp = parseServerMessage(
			JSON.stringify({
				type: 'response',
				action: 'contemplation.open',
				request_id: 'c1',
				payload: {
					target_id: '66666666-0000-4000-8000-000000000002',
					success: true
				}
			})
		);
		expect(resp?.action).toBe('contemplation.open');
		if (resp?.action === 'contemplation.open') {
			expect(resp.payload.success).toBe(true);
			expect(resp.payload.target_id).toBe('66666666-0000-4000-8000-000000000002');
		}
	});

	it('encodes and parses dialogue.choose, dialogue.close, dialogue.state, and dialogue.ended', () => {
		expect(
			JSON.parse(
				encodeClientRequest({
					type: 'request',
					action: Action.DialogueChoose,
					request_id: 'd1',
					payload: {
						session_id: 'sess-1',
						npc_id: '11111111-0000-4000-8000-000000000010',
						node_id: 'greeting',
						response_id: 'ask_wolves'
					}
				})
			)
		).toMatchObject({
			action: 'dialogue.choose',
			payload: {
				session_id: 'sess-1',
				npc_id: '11111111-0000-4000-8000-000000000010',
				node_id: 'greeting',
				response_id: 'ask_wolves'
			}
		});

		expect(
			JSON.parse(
				encodeClientRequest({
					type: 'request',
					action: Action.DialogueClose,
					request_id: 'd2',
					payload: { session_id: 'sess-1' }
				})
			)
		).toMatchObject({
			action: 'dialogue.close',
			payload: { session_id: 'sess-1' }
		});

		const stateEvt = parseServerMessage(
			JSON.stringify({
				type: 'event',
				action: 'dialogue.state',
				payload: {
					session_id: 'sess-1',
					npc_id: '11111111-0000-4000-8000-000000000010',
					npc_name: 'Town Informant',
					node_id: 'greeting',
					text: 'Keep your blade sharp.',
					responses: [{ id: 'ask_wolves', text: 'Where are the wolves?' }],
					is_terminal: false
				}
			})
		);
		expect(stateEvt?.action).toBe('dialogue.state');
		if (stateEvt?.action === 'dialogue.state') {
			expect(stateEvt.payload.responses).toHaveLength(1);
			expect(stateEvt.payload.is_terminal).toBe(false);
		}

		const endedEvt = parseServerMessage(
			JSON.stringify({
				type: 'event',
				action: 'dialogue.ended',
				payload: { session_id: 'sess-1', reason: 'out_of_range' }
			})
		);
		expect(endedEvt?.action).toBe('dialogue.ended');
		if (endedEvt?.action === 'dialogue.ended') {
			expect(endedEvt.payload.reason).toBe('out_of_range');
		}

		// Malformed dialogue events are rejected.
		expect(
			parseServerMessage(
				JSON.stringify({
					type: 'event',
					action: 'dialogue.state',
					payload: {
						session_id: '',
						npc_id: '11111111-0000-4000-8000-000000000010',
						npc_name: 'Town Informant',
						node_id: 'greeting',
						text: 'Bad',
						responses: [],
						is_terminal: true
					}
				})
			)
		).toBeNull();
		expect(
			parseServerMessage(
				JSON.stringify({
					type: 'event',
					action: 'dialogue.ended',
					payload: { session_id: 'sess-1', reason: '' }
				})
			)
		).toBeNull();
	});

	it('rejects malformed quest events', () => {
		expect(
			parseServerMessage(
				JSON.stringify({
					type: 'event',
					action: 'quest.state',
					payload: { quests: [{ quest_id: '' }] }
				})
			)
		).toBeNull();

		expect(
			parseServerMessage(
				JSON.stringify({
					type: 'event',
					action: 'quest.updated',
					payload: {
						quest: {
							quest_id: 'q1',
							title: 'Q',
							description: 'D',
							status: 'unknown',
							repeatable: false,
							reward_granted: false,
							can_complete: false,
							objectives: [],
							rewards: []
						}
					}
				})
			)
		).toBeNull();

		expect(
			parseServerMessage(
				JSON.stringify({
					type: 'event',
					action: 'quest.abandoned',
					payload: { quest_id: '', quest: {} }
				})
			)
		).toBeNull();
	});

	it('encodes player.move with optional y hint', () => {
		const withoutY = encodeClientRequest({
			type: 'request',
			action: Action.PlayerMove,
			request_id: 'm1',
			payload: { x: 10, z: 20 }
		});
		expect(JSON.parse(withoutY).payload).toEqual({ x: 10, z: 20 });

		const withY = encodeClientRequest({
			type: 'request',
			action: Action.PlayerMove,
			request_id: 'm2',
			payload: { x: 8.8, z: -24.5, y: 6.0 }
		});
		expect(JSON.parse(withY).payload).toEqual({ x: 8.8, z: -24.5, y: 6.0 });
	});

	it('parses stage.load with legacy minimal shape and optional authored metadata', () => {
		const legacy = parseServerMessage(
			JSON.stringify({
				type: 'event',
				action: 'stage.load',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111111',
					stage_name: 'Town Square'
				}
			})
		);
		expect(legacy?.action).toBe('stage.load');
		if (legacy?.action === 'stage.load') {
			expect(legacy.payload).toEqual({
				stage_id: '11111111-1111-4111-8111-111111111111',
				stage_name: 'Town Square'
			});
		}

		const authored = parseServerMessage(
			JSON.stringify({
				type: 'event',
				action: 'stage.load',
				payload: {
					stage_id: '11111111-1111-4111-8111-111111111112',
					stage_name: 'Coastal Town Square',
					stage_slug: 'coastal_town_square',
					bounds: {
						min_x: -51.3,
						max_x: 86.4,
						min_z: -75.6,
						max_z: 47.86
					},
					visual_asset: '/stages/coastal_town_square/visual.glb'
				}
			})
		);
		expect(authored?.action).toBe('stage.load');
		if (authored?.action === 'stage.load') {
			expect(authored.payload.stage_slug).toBe('coastal_town_square');
			expect(authored.payload.bounds).toEqual({
				min_x: -51.3,
				max_x: 86.4,
				min_z: -75.6,
				max_z: 47.86
			});
			expect(authored.payload.visual_asset).toBe('/stages/coastal_town_square/visual.glb');
		}

		// Reject inverted bounds (min_x >= max_x).
		expect(
			parseServerMessage(
				JSON.stringify({
					type: 'event',
					action: 'stage.load',
					payload: {
						stage_id: '11111111-1111-4111-8111-111111111112',
						stage_name: 'Bad Bounds',
						bounds: { min_x: 10, max_x: 10, min_z: -5, max_z: 5 }
					}
				})
			)
		).toBeNull();

		// Reject missing/non-finite bounds field.
		expect(
			parseServerMessage(
				JSON.stringify({
					type: 'event',
					action: 'stage.load',
					payload: {
						stage_id: '11111111-1111-4111-8111-111111111112',
						stage_name: 'Bad Bounds',
						bounds: { min_x: -5, max_x: 'bad', min_z: -5, max_z: 5 }
					}
				})
			)
		).toBeNull();
	});
});
