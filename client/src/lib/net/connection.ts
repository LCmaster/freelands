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

	sendMove(x: number, z: number, y?: number): string | null {
		return this.send({
			type: 'request',
			action: Action.PlayerMove,
			payload: y !== undefined ? { x, z, y } : { x, z }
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

	sendDialogueChoose(
		sessionId: string,
		npcId: string,
		nodeId: string,
		responseId: string
	): string | null {
		return this.send({
			type: 'request',
			action: Action.DialogueChoose,
			payload: {
				session_id: sessionId,
				npc_id: npcId,
				node_id: nodeId,
				response_id: responseId
			}
		});
	}

	sendDialogueClose(sessionId: string): string | null {
		return this.send({
			type: 'request',
			action: Action.DialogueClose,
			payload: { session_id: sessionId }
		});
	}

	sendEquip(slot: number): string | null {
		return this.send({
			type: 'request',
			action: Action.InventoryEquip,
			payload: { slot }
		});
	}

	sendUnequip(slot: string): string | null {
		return this.send({
			type: 'request',
			action: Action.InventoryUnequip,
			payload: { slot }
		});
	}

	sendUse(slot: number): string | null {
		return this.send({
			type: 'request',
			action: Action.InventoryUse,
			payload: { slot }
		});
	}

	sendDrop(slot: number, quantity?: number): string | null {
		return this.send({
			type: 'request',
			action: Action.InventoryDrop,
			payload: quantity !== undefined ? { slot, quantity } : { slot }
		});
	}

	sendContainerOpen(targetId: string): string | null {
		return this.send({
			type: 'request',
			action: Action.ContainerOpen,
			payload: { target_id: targetId }
		});
	}

	sendContainerTake(targetId: string, slot: number, quantity?: number): string | null {
		return this.send({
			type: 'request',
			action: Action.ContainerTake,
			payload:
				quantity !== undefined
					? { target_id: targetId, slot, quantity }
					: { target_id: targetId, slot }
		});
	}

	sendMerchantOpen(targetId: string): string | null {
		return this.send({
			type: 'request',
			action: Action.MerchantOpen,
			payload: { target_id: targetId }
		});
	}

	sendMerchantBuy(targetId: string, itemId: string, quantity: number): string | null {
		return this.send({
			type: 'request',
			action: Action.MerchantBuy,
			payload: { target_id: targetId, item_id: itemId, quantity }
		});
	}

	sendMerchantSell(targetId: string, slot: number, quantity: number): string | null {
		return this.send({
			type: 'request',
			action: Action.MerchantSell,
			payload: { target_id: targetId, slot, quantity }
		});
	}

	sendTechniqueDiscover(techniqueId: string): string | null {
		return this.send({
			type: 'request',
			action: Action.TechniqueDiscover,
			payload: { technique_id: techniqueId }
		});
	}

	sendLoadoutUpdate(techniqueIds: string[]): string | null {
		return this.send({
			type: 'request',
			action: Action.LoadoutUpdate,
			payload: { technique_ids: techniqueIds }
		});
	}

	sendTechniqueToggle(techniqueId: string, active: boolean): string | null {
		return this.send({
			type: 'request',
			action: Action.TechniqueToggle,
			payload: { technique_id: techniqueId, active }
		});
	}

	sendTechniqueUse(techniqueId: string): string | null {
		return this.send({
			type: 'request',
			action: Action.TechniqueUse,
			payload: { technique_id: techniqueId }
		});
	}

	sendQuestAccept(questId: string): string | null {
		return this.send({
			type: 'request',
			action: Action.QuestAccept,
			payload: { quest_id: questId }
		});
	}

	sendQuestAbandon(questId: string): string | null {
		return this.send({
			type: 'request',
			action: Action.QuestAbandon,
			payload: { quest_id: questId }
		});
	}

	sendQuestComplete(questId: string): string | null {
		return this.send({
			type: 'request',
			action: Action.QuestComplete,
			payload: { quest_id: questId }
		});
	}
}
