import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { encodeClientMessage, parseServerMessage, type ClientMessage } from './index';

interface ValidFixture {
	name: string;
	direction: 'c2s' | 's2c';
	message: Record<string, unknown>;
}

interface InvalidFixture {
	name: string;
	raw: string;
	expected_error: string;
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
			expect(parsed?.id).toBe(fixture.message.id);
		}
	});

	it('encodes every valid c2s fixture to matching JSON', () => {
		const c2s = validFixtures.filter((f) => f.direction === 'c2s');
		expect(c2s.length).toBeGreaterThan(0);

		for (const fixture of c2s) {
			const encoded = encodeClientMessage(fixture.message as unknown as ClientMessage);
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
});
