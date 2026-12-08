export const MIN_USERNAME_LENGTH = 3;
export const MAX_USERNAME_LENGTH = 32;
export const MIN_PASSWORD_LENGTH = 8;
export const MAX_PASSWORD_BYTES = 72;

export interface LoginValidationResult {
	valid: boolean;
	username?: string;
	password?: string;
}

export interface RegistrationValidationResult {
	valid: boolean;
	username?: string;
	password?: string;
	confirmPassword?: string;
}

export interface PasswordStrength {
	level: 'weak' | 'fair' | 'strong';
	label: string;
}

const utf8Encoder = new TextEncoder();

function runeCount(value: string): number {
	return [...value].length;
}

export function validateUsername(raw: string): string | null {
	const trimmed = raw.trim();
	const len = runeCount(trimmed);
	if (len < MIN_USERNAME_LENGTH) {
		return `Username must be at least ${MIN_USERNAME_LENGTH} characters.`;
	}
	if (len > MAX_USERNAME_LENGTH) {
		return `Username must be at most ${MAX_USERNAME_LENGTH} characters.`;
	}
	return null;
}

export function validatePassword(password: string): string | null {
	if (runeCount(password) < MIN_PASSWORD_LENGTH) {
		return `Password must be at least ${MIN_PASSWORD_LENGTH} characters.`;
	}
	if (utf8Encoder.encode(password).length > MAX_PASSWORD_BYTES) {
		return `Password must be at most ${MAX_PASSWORD_BYTES} bytes in UTF-8.`;
	}
	return null;
}

export function validateLoginInput(username: string, password: string): LoginValidationResult {
	const result: LoginValidationResult = { valid: true };
	if (username.trim().length === 0) {
		result.valid = false;
		result.username = 'Username is required.';
	}
	if (password.length === 0) {
		result.valid = false;
		result.password = 'Password is required.';
	}
	return result;
}

export function validateRegistrationInput(
	username: string,
	password: string,
	confirmPassword: string
): RegistrationValidationResult {
	const result: RegistrationValidationResult = { valid: true };
	const usernameError = validateUsername(username);
	if (usernameError) {
		result.valid = false;
		result.username = usernameError;
	}
	const passwordError = validatePassword(password);
	if (passwordError) {
		result.valid = false;
		result.password = passwordError;
	}
	if (confirmPassword !== password) {
		result.valid = false;
		result.confirmPassword = 'Passwords do not match.';
	}
	return result;
}

export function evaluatePasswordStrength(password: string): PasswordStrength | null {
	if (password.length === 0) {
		return null;
	}
	const runes = runeCount(password);
	if (runes < MIN_PASSWORD_LENGTH) {
		return { level: 'weak', label: 'Too short' };
	}
	if (utf8Encoder.encode(password).length > MAX_PASSWORD_BYTES) {
		return { level: 'weak', label: 'Too long' };
	}

	const hasLetters = /[a-zA-Z]/.test(password);
	const hasDigits = /\d/.test(password);
	const hasSymbols = /[^a-zA-Z0-9]/.test(password);
	const variety = Number(hasLetters) + Number(hasDigits) + Number(hasSymbols);

	if (runes >= 12 || variety >= 2) {
		return { level: 'strong', label: '8+ chars · Strong' };
	}
	return { level: 'fair', label: '8+ chars · Fair' };
}
