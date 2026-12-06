import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import {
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
});
