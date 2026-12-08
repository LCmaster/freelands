import {
	Action,
	PROTOCOL_VERSION,
	encodeClientRequest,
	parseServerMessage,
	type ClientRequest,
	type InteractAction,
	type ServerMessage
} from '#lib/protocol/index.ts';

export interface ConnectionHandlers {
	onOpen?: () => void;
	onMessage?: (msg: ServerMessage) => void;
	onInvalidMessage?: (raw: string) => void;
	onError?: () => void;
	onClose?: (code: number, reason: string) => void;
}

export class GameConnection {
	private socket: WebSocket | null = null;
	private nextRequestId = 1;
	private handlers: ConnectionHandlers;

	constructor(handlers: ConnectionHandlers = {}) {
		this.handlers = handlers;
	}

	get isOpen(): boolean {
		return this.socket !== null && this.socket.readyState === WebSocket.OPEN;
	}

	connect(url: string) {
		if (
			this.socket &&
			(this.socket.readyState === WebSocket.OPEN || this.socket.readyState === WebSocket.CONNECTING)
		) {
			return;
		}

		const ws = new WebSocket(url);
		this.socket = ws;

		ws.addEventListener('open', () => {
			if (this.socket !== ws) return;
			this.handlers.onOpen?.();
		});

		ws.addEventListener('message', (event) => {
			if (this.socket !== ws) return;
			const raw = typeof event.data === 'string' ? event.data : String(event.data);
			const parsed = parseServerMessage(raw);
			if (parsed) {
				this.handlers.onMessage?.(parsed);
			} else {
				this.handlers.onInvalidMessage?.(raw);
			}
		});

		ws.addEventListener('error', () => {
			if (this.socket !== ws) return;
			this.handlers.onError?.();
		});

		ws.addEventListener('close', (event) => {
			if (this.socket !== ws) return;
			this.socket = null;
			this.handlers.onClose?.(event.code, event.reason);
		});
	}

	disconnect(reason = 'Client disconnected') {
		if (!this.socket) return;
		this.socket.close(1000, reason);
	}

	destroy() {
		if (!this.socket) return;
		const ws = this.socket;
		this.socket = null;
		ws.close(1000, 'Client destroyed');
	}

	private send(req: ClientRequest): string | null {
		if (!this.socket || this.socket.readyState !== WebSocket.OPEN) {
			return null;
		}
		const requestId = req.request_id ?? `req-${this.nextRequestId++}`;
		this.socket.send(encodeClientRequest({ ...req, request_id: requestId }));
		return requestId;
	}

	sendHandshake(token: string, characterId: string, clientVersion = '0.1.0'): string | null {
		return this.send({
			type: 'request',
			action: Action.Handshake,
			payload: {
				protocol_version: PROTOCOL_VERSION,
				client_version: clientVersion,
				token,
				character_id: characterId
			}
		});
	}

	sendStageLoaded(stageId: string): string | null {
		return this.send({
			type: 'request',
			action: Action.StageLoaded,
			payload: { stage_id: stageId }
		});
	}

	sendMove(x: number, z: number): string | null {
		return this.send({
			type: 'request',
			action: Action.PlayerMove,
			payload: { x, z }
		});
	}

	sendChat(text: string): string | null {
		return this.send({
			type: 'request',
			action: Action.ChatMessage,
			payload: { text }
		});
	}

	sendInteract(action: InteractAction, targetId: string): string | null {
		return this.send({
			type: 'request',
			action,
			payload: { target_id: targetId }
		});
	}
}
