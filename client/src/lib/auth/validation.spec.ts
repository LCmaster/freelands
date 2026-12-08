import { describe, expect, it } from 'vitest';
import {
	evaluatePasswordStrength,
	validateLoginInput,
	validatePassword,
	validateRegistrationInput,
	validateUsername
} from './validation';

describe('credential validation', () => {
	it('validates usernames with trimming and Unicode character bounds (3-32)', () => {
		expect(validateUsername('ab')).toBe('Username must be at least 3 characters.');
		expect(validateUsername('  ab  ')).toBe('Username must be at least 3 characters.');
		expect(validateUsername('a'.repeat(33))).toBe('Username must be at most 32 characters.');
		expect(validateUsername('  Aldric  ')).toBeNull();
		expect(validateUsername('a'.repeat(32))).toBeNull();
		expect(validateUsername('✨'.repeat(3))).toBeNull();
	});

	it('enforces minimum 8 characters and maximum 72 UTF-8 bytes on passwords', () => {
		expect(validatePassword('short')).toBe('Password must be at least 8 characters.');
		expect(validatePassword('a'.repeat(72))).toBeNull();
		expect(validatePassword('a'.repeat(73))).toBe('Password must be at most 72 bytes in UTF-8.');
		// 25 euro signs = 25 chars (>= 8), 75 UTF-8 bytes (> 72).
		expect(validatePassword('€'.repeat(25))).toBe('Password must be at most 72 bytes in UTF-8.');
		// 24 euro signs = 24 chars (>= 8), 72 UTF-8 bytes (exact limit).
		expect(validatePassword('€'.repeat(24))).toBeNull();
	});

	it('validates login input for presence without restricting legacy password length', () => {
		expect(validateLoginInput('   ', 'secretpass1')).toEqual({
			valid: false,
			username: 'Username is required.'
		});
		expect(validateLoginInput('Aldric', '')).toEqual({
			valid: false,
			password: 'Password is required.'
		});
		expect(validateLoginInput('  Aldric  ', 'anything')).toEqual({
			valid: true
		});
	});

	it('validates registration input including confirmPassword match', () => {
		expect(validateRegistrationInput('ab', 'short', 'mismatch')).toEqual({
			valid: false,
			username: 'Username must be at least 3 characters.',
			password: 'Password must be at least 8 characters.',
			confirmPassword: 'Passwords do not match.'
		});

		expect(validateRegistrationInput('Aldric', 'secretpass1', 'secretpass2')).toEqual({
			valid: false,
			confirmPassword: 'Passwords do not match.'
		});

		expect(validateRegistrationInput('  Aldric  ', 'secretpass1', 'secretpass1')).toEqual({
			valid: true
		});
	});

	it('evaluates password strength consistently with server rules', () => {
		expect(evaluatePasswordStrength('')).toBeNull();
		expect(evaluatePasswordStrength('short')).toEqual({
			level: 'weak',
			label: 'Too short'
		});
		expect(evaluatePasswordStrength('€'.repeat(25))).toEqual({
			level: 'weak',
			label: 'Too long'
		});
		expect(evaluatePasswordStrength('abcdefgh')).toEqual({
			level: 'fair',
			label: '8+ chars · Fair'
		});
		expect(evaluatePasswordStrength('abcdefghijkl')).toEqual({
			level: 'strong',
			label: '8+ chars · Strong'
		});
		expect(evaluatePasswordStrength('secret1!')).toEqual({
			level: 'strong',
			label: '8+ chars · Strong'
		});
	});
});
