export const PROTOCOL_VERSION = 1;
export const MAX_MESSAGE_SIZE = 4 * 1024;
export const MAX_PLAYER_NAME_LENGTH = 32;
export const MAX_CHAT_TEXT_LENGTH = 256;

export type ErrorCode =
	| 'invalid_message'
	| 'unknown_message_type'
	| 'invalid_payload'
	| 'unsupported_version'
	| 'handshake_required'
	| 'invalid_level_state'
	| 'rate_limited';

export type BroadcastSeverity = 'info' | 'warning' | 'alert';

export interface PlayerState {
	id: string;
	name: string;
	x: number;
	y: number;
	z: number;
	rotation: number;
}

// --- Client -> Server payloads ---

export interface HelloPayload {
	protocol_version: number;
	player_name: string;
}

export interface LevelLoadedPayload {
	level_id: string;
}

export interface MovePayload {
	x: number;
	z: number;
}

export interface ChatSendPayload {
	text: string;
}

export interface PingPayload {
	client_ts: number;
}

// --- Server -> Client payloads ---

export interface WelcomePayload {
	player_id: string;
	tick_rate_hz: number;
}

export interface LoadLevelPayload {
	level_id: string;
	level_name: string;
}

export interface LevelStatePayload {
	level_id: string;
	tick: number;
	players: PlayerState[];
}

export interface PlayerJoinedPayload {
	level_id: string;
	player: PlayerState;
}

export interface PlayerLeftPayload {
	level_id: string;
	player_id: string;
}

export interface ChatMessagePayload {
	level_id: string;
	player_id: string;
	player_name: string;
	text: string;
}

export interface ServerBroadcastPayload {
	text: string;
	severity: BroadcastSeverity;
}

export interface PongPayload {
	client_ts: number;
	server_ts: number;
}

export interface ErrorPayload {
	code: ErrorCode;
	message: string;
}

// --- Discriminated envelopes ---

export type ClientMessage =
	| { type: 'hello'; id?: string; payload: HelloPayload }
	| { type: 'level_loaded'; id?: string; payload: LevelLoadedPayload }
	| { type: 'move'; id?: string; payload: MovePayload }
	| { type: 'chat'; id?: string; payload: ChatSendPayload }
	| { type: 'ping'; id?: string; payload: PingPayload };

export type ServerMessage =
	| { type: 'welcome'; id?: string; payload: WelcomePayload }
	| { type: 'load_level'; id?: string; payload: LoadLevelPayload }
	| { type: 'level_state'; id?: string; payload: LevelStatePayload }
	| { type: 'player_joined'; id?: string; payload: PlayerJoinedPayload }
	| { type: 'player_left'; id?: string; payload: PlayerLeftPayload }
	| { type: 'chat'; id?: string; payload: ChatMessagePayload }
	| { type: 'server_broadcast'; id?: string; payload: ServerBroadcastPayload }
	| { type: 'pong'; id?: string; payload: PongPayload }
	| { type: 'error'; id?: string; payload: ErrorPayload };

export function encodeClientMessage(msg: ClientMessage): string {
	return JSON.stringify(msg);
}

function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function isFiniteNumber(value: unknown): value is number {
	return typeof value === 'number' && Number.isFinite(value);
}

function isNonEmptyString(value: unknown): value is string {
	return typeof value === 'string' && value.trim().length > 0;
}

function isPlayerState(value: unknown): value is PlayerState {
	if (!isRecord(value)) return false;
	return (
		typeof value.id === 'string' &&
		typeof value.name === 'string' &&
		isFiniteNumber(value.x) &&
		isFiniteNumber(value.y) &&
		isFiniteNumber(value.z) &&
		isFiniteNumber(value.rotation)
	);
}

const VALID_SEVERITIES = new Set<string>(['info', 'warning', 'alert']);
const VALID_ERROR_CODES = new Set<string>([
	'invalid_message',
	'unknown_message_type',
	'invalid_payload',
	'unsupported_version',
	'handshake_required',
	'invalid_level_state',
	'rate_limited'
]);

/**
 * Parses and validates a raw JSON string received from the server.
 * Returns null if the message is malformed or does not match a known server message shape.
 */
export function parseServerMessage(raw: string): ServerMessage | null {
	let parsed: unknown;
	try {
		parsed = JSON.parse(raw);
	} catch {
		return null;
	}

	if (!isRecord(parsed) || typeof parsed.type !== 'string' || !isRecord(parsed.payload)) {
		return null;
	}
	if (parsed.id !== undefined && typeof parsed.id !== 'string') {
		return null;
	}

	const id = parsed.id;
	const p = parsed.payload;

	switch (parsed.type) {
		case 'welcome':
			if (typeof p.player_id !== 'string' || !isFiniteNumber(p.tick_rate_hz)) return null;
			return {
				type: 'welcome',
				...(id !== undefined ? { id } : {}),
				payload: { player_id: p.player_id, tick_rate_hz: p.tick_rate_hz }
			};

		case 'load_level':
			if (!isNonEmptyString(p.level_id) || typeof p.level_name !== 'string') return null;
			return {
				type: 'load_level',
				...(id !== undefined ? { id } : {}),
				payload: { level_id: p.level_id, level_name: p.level_name }
			};

		case 'level_state':
			if (
				!isNonEmptyString(p.level_id) ||
				!isFiniteNumber(p.tick) ||
				!Array.isArray(p.players) ||
				!p.players.every(isPlayerState)
			) {
				return null;
			}
			return {
				type: 'level_state',
				...(id !== undefined ? { id } : {}),
				payload: { level_id: p.level_id, tick: p.tick, players: p.players }
			};

		case 'player_joined':
			if (!isNonEmptyString(p.level_id) || !isPlayerState(p.player)) return null;
			return {
				type: 'player_joined',
				...(id !== undefined ? { id } : {}),
				payload: { level_id: p.level_id, player: p.player }
			};

		case 'player_left':
			if (!isNonEmptyString(p.level_id) || typeof p.player_id !== 'string') return null;
			return {
				type: 'player_left',
				...(id !== undefined ? { id } : {}),
				payload: { level_id: p.level_id, player_id: p.player_id }
			};

		case 'chat':
			if (
				!isNonEmptyString(p.level_id) ||
				typeof p.player_id !== 'string' ||
				typeof p.player_name !== 'string' ||
				typeof p.text !== 'string'
			) {
				return null;
			}
			return {
				type: 'chat',
				...(id !== undefined ? { id } : {}),
				payload: {
					level_id: p.level_id,
					player_id: p.player_id,
					player_name: p.player_name,
					text: p.text
				}
			};

		case 'server_broadcast':
			if (
				typeof p.text !== 'string' ||
				typeof p.severity !== 'string' ||
				!VALID_SEVERITIES.has(p.severity)
			) {
				return null;
			}
			return {
				type: 'server_broadcast',
				...(id !== undefined ? { id } : {}),
				payload: { text: p.text, severity: p.severity as BroadcastSeverity }
			};

		case 'pong':
			if (!isFiniteNumber(p.client_ts) || !isFiniteNumber(p.server_ts)) return null;
			return {
				type: 'pong',
				...(id !== undefined ? { id } : {}),
				payload: { client_ts: p.client_ts, server_ts: p.server_ts }
			};

		case 'error':
			if (
				typeof p.code !== 'string' ||
				!VALID_ERROR_CODES.has(p.code) ||
				typeof p.message !== 'string'
			) {
				return null;
			}
			return {
				type: 'error',
				...(id !== undefined ? { id } : {}),
				payload: { code: p.code as ErrorCode, message: p.message }
			};

		default:
			return null;
	}
}
