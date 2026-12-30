import { SvelteDate } from 'svelte/reactivity';
import { PUBLIC_API_URL, PUBLIC_WS_URL } from '$app/env/public';
import { goto } from '$app/navigation';
import { resolve } from '$app/paths';
import { authSession } from '#lib/auth/session.svelte.ts';
import type { PlayConnectionStatus } from '#lib/components/play/PlayHud.svelte';
import type { StageChatMessage } from '#lib/components/play/StageChat.svelte';
import { loadSelectedCharacter, saveSelectedCharacter } from '#lib/characters/selection.ts';
import { totalCurrencyGold, totalInventoryCount } from '#lib/game/shop.ts';
import {
	DEFAULT_STAGE_CONFIG,
	resolveStagePresentation,
	type StagePresentationConfig
} from '#lib/game/stage-registry.ts';
import { loadStageVisualAsset } from '#lib/game/stage-visual-loader.ts';
import { fetchCharacters, type CharacterAttributes } from '#lib/net/characters.ts';
import { fetchProgressionCatalog } from '#lib/net/progression.ts';
import { GameConnection } from '#lib/net/connection.ts';
import {
	Action,
	ErrorCode,
	type DialogueResponseOptionSnapshot,
	type EntitySnapshot,
	type InteractAction,
	type InventorySlotSnapshot,
	type ItemSummarySnapshot,
	type MerchantOfferSnapshot,
	type PlayerProgressionPayload,
	type ProgressionCatalogSnapshot,
	type QuestEntrySnapshot,
	type ResourceSnapshot,
	type ServerMessage
} from '#lib/protocol/index.ts';

export const STAGE_SIZE = 40;

export class WorldController {
	readonly selectedCharacter = loadSelectedCharacter();
	readonly characterId = this.selectedCharacter?.id ?? '';
	readonly characterName = this.selectedCharacter?.name ?? '';

	status = $state<PlayConnectionStatus>('connecting');
	characterAttributes = $state<CharacterAttributes | undefined>(this.selectedCharacter?.attributes);
	localEntityId = $state('');
	stageId = $state('');
	stageName = $state('');
	stageConfig = $state<StagePresentationConfig>(DEFAULT_STAGE_CONFIG);
	tick = $state(0);
	entities = $state<EntitySnapshot[]>([]);
	localHealth = $derived(this.entities.find((e) => e.id === this.localEntityId)?.health);
	localStamina = $state<ResourceSnapshot | undefined>(undefined);
	localFocus = $state<ResourceSnapshot | undefined>(undefined);
	messages = $state<StageChatMessage[]>([]);
	disconnectReason = $state('');
	loggingOut = $state(false);
	isDead = $state(false);
	deathMessage = $state('You died');
	deathSubtitle = $state('');
	attackTargetId = $state('');
	recentHits = $state<Record<string, { damage: number; seq: number }>>({});
	recentAttacks = $state<Record<string, { seq: number }>>({});
	readonly apiBaseUrl = PUBLIC_API_URL;
	shopOpen = $state(false);
	shopMerchantName = $state('Shop Keeper');
	shopGreeting = $state('');
	merchantTargetId = $state('');
	merchantOffers = $state<MerchantOfferSnapshot[]>([]);
	lootOpen = $state(false);
	lootTargetId = $state('');
	lootName = $state('');
	lootItems = $state<InventorySlotSnapshot[]>([]);
	dialogueOpen = $state(false);
	dialogueSessionId = $state('');
	dialogueNpcId = $state('');
	dialogueNpcName = $state('');
	dialogueNodeId = $state('');
	dialogueText = $state('');
	dialogueResponses = $state<DialogueResponseOptionSnapshot[]>([]);
	dialogueIsTerminal = $state(false);
	inventoryOpen = $state(false);
	questLogOpen = $state(false);
	quests = $state<QuestEntrySnapshot[]>([]);
	activeQuestCount = $derived(this.quests.filter((q) => q.status === 'active').length);
	knowledgeOpen = $state(false);
	knowledgeTab = $state<'graph' | 'loadout'>('graph');
	inventoryCapacity = $state(20);
	inventorySlots = $state<InventorySlotSnapshot[]>([]);
	playerEquipment = $state<Record<string, ItemSummarySnapshot>>({});
	progression = $state<PlayerProgressionPayload | null>(null);
	progressionCatalog = $state<ProgressionCatalogSnapshot | null>(null);
	progressionFeedback = $state('');
	progressionFeedbackKind = $state<'info' | 'error'>('info');
	consumableCooldownUntil = $state(0);
	consumableCooldownSeconds = $state(0);
	techniqueCooldownDeadlines = $state<Record<string, number>>({});
	techniqueNowMs = $state(Date.now());
	techniqueToast = $state('');
	queuedTechniqueId = $derived(this.progression?.queued_technique_id ?? '');
	playerGold = $derived(totalCurrencyGold(this.inventorySlots));
	inventoryCount = $derived(totalInventoryCount(this.inventorySlots));

	private cooldownTimer: ReturnType<typeof setInterval> | null = null;
	private techCooldownTimer: ReturnType<typeof setInterval> | null = null;
	private techToastTimer: ReturnType<typeof setTimeout> | null = null;
	private nextMsgId = 1;
	private nextHitSeq = 1;
	private stageLoadSeq = 0;
	private intentionalExit = false;
	private readonly connection: GameConnection;

	constructor() {
		this.connection = new GameConnection({
			onOpen: () => {
				const token = authSession.session?.token;
				if (!token) {
					this.redirectOnAuthFailure('Your session is missing or expired. Please sign in again.');
					return;
				}
				if (!this.selectedCharacter) {
					this.returnToLobby();
					return;
				}
				this.connection.sendHandshake(token, this.selectedCharacter.id);
			},
			onMessage: (msg) => this.handleMessage(msg),
			onInvalidMessage: (raw) => {
				this.addLog('error', 'Server', `Unrecognized message: ${raw}`);
			},
			onError: () => {
				this.resetTransientConnectionState();
				if (this.intentionalExit) return;
				this.status = 'error';
				this.disconnectReason = 'WebSocket connection error.';
				this.addLog('error', 'System', 'WebSocket error');
			},
			onClose: (code, reason) => {
				this.stageLoadSeq++;
				this.entities = [];
				this.resetTransientConnectionState();
				if (this.intentionalExit) return;
				if (this.status !== 'error') {
					this.status = 'disconnected';
				}
				this.disconnectReason = reason
					? `${reason} (code ${code})`
					: `Connection closed (code ${code}).`;
				this.addLog('system', 'System', this.disconnectReason);
			}
		});
	}

	init(): void {
		if (authSession.isAuthenticated) {
			void this.hydrateCharacterAttributes();
			this.connect();
		}
	}

	destroy(): void {
		this.intentionalExit = true;
		this.stageLoadSeq++;
		this.stopCooldownTimer();
		this.stopTechCooldownTimer();
		if (this.techToastTimer !== null) {
			clearTimeout(this.techToastTimer);
			this.techToastTimer = null;
		}
		this.connection.destroy();
	}

	connect = (): void => {
		if (!authSession.session) return;
		if (!this.selectedCharacter) {
			this.returnToLobby();
			return;
		}
		this.intentionalExit = false;
		this.stageLoadSeq++;
		this.disconnectReason = '';
		this.status = 'connecting';
		this.stageId = '';
		this.stageName = '';
		this.stageConfig = DEFAULT_STAGE_CONFIG;
		this.entities = [];
		this.localEntityId = '';
		this.attackTargetId = '';
		this.recentHits = {};
		this.recentAttacks = {};
		this.tick = 0;
		this.isDead = false;
		this.shopOpen = false;
		this.clearDialogueState();
		this.questLogOpen = false;
		this.knowledgeOpen = false;
		this.progression = null;
		this.techniqueCooldownDeadlines = {};
		this.stopTechCooldownTimer();
		this.deathMessage = 'You died';
		this.deathSubtitle = '';
		void this.hydrateProgressionCatalog();
		this.connection.connect(PUBLIC_WS_URL);
	};

	returnToLobby = (): void => {
		this.intentionalExit = true;
		this.connection.disconnect('Returning to lobby');
		void goto(resolve('/lobby'));
	};

	logout = async (): Promise<void> => {
		if (this.loggingOut) return;
		this.loggingOut = true;
		this.intentionalExit = true;
		this.connection.disconnect('Logged out');
		await authSession.logout();
		await goto(resolve('/login'), { replaceState: true });
	};

	toggleInventory = (): void => {
		this.inventoryOpen = !this.inventoryOpen;
	};

	closeInventory = (): void => {
		this.inventoryOpen = false;
	};

	toggleKnowledge = (): void => {
		const next = !this.knowledgeOpen;
		if (next) {
			this.knowledgeTab = 'graph';
		}
		this.knowledgeOpen = next;
	};

	setKnowledgeTab = (tab: 'graph' | 'loadout'): void => {
		this.knowledgeTab = tab;
	};

	closeKnowledge = (): void => {
		this.knowledgeOpen = false;
	};

	toggleQuestLog = (): void => {
		this.questLogOpen = !this.questLogOpen;
	};

	closeQuestLog = (): void => {
		this.questLogOpen = false;
	};

	acceptQuest = (questId: string): void => {
		if (this.status !== 'in_stage' || this.isDead || !questId) return;
		this.connection.sendQuestAccept(questId);
	};

	abandonQuest = (questId: string): void => {
		if (this.status !== 'in_stage' || this.isDead || !questId) return;
		this.connection.sendQuestAbandon(questId);
	};

	completeQuest = (questId: string): void => {
		if (this.status !== 'in_stage' || this.isDead || !questId) return;
		this.connection.sendQuestComplete(questId);
	};

	discoverTechnique = (techniqueId: string): void => {
		if (this.status !== 'in_stage' || this.isDead) return;
		this.progressionFeedback = '';
		this.connection.sendTechniqueDiscover(techniqueId);
	};

	updateLoadout = (techniqueIds: string[]): void => {
		if (this.status !== 'in_stage' || this.isDead) return;
		this.progressionFeedback = '';
		this.connection.sendLoadoutUpdate(techniqueIds);
	};

	toggleTechnique = (techniqueId: string, active: boolean): void => {
		if (this.status !== 'in_stage' || this.isDead) return;
		this.progressionFeedback = '';
		this.connection.sendTechniqueToggle(techniqueId, active);
	};

	useTechnique = (techniqueId: string): void => {
		if (this.status !== 'in_stage' || this.isDead || !techniqueId) return;
		this.connection.sendTechniqueUse(techniqueId);
	};

	closeShop = (): void => {
		this.shopOpen = false;
	};

	closeLoot = (): void => {
		this.lootOpen = false;
	};

	chooseDialogueResponse = (responseId: string): void => {
		if (
			this.status !== 'in_stage' ||
			this.isDead ||
			!this.dialogueOpen ||
			!this.dialogueSessionId ||
			!this.dialogueNpcId ||
			!this.dialogueNodeId
		) {
			return;
		}
		this.connection.sendDialogueChoose(
			this.dialogueSessionId,
			this.dialogueNpcId,
			this.dialogueNodeId,
			responseId
		);
	};

	closeDialogue = (): void => {
		const activeSessionId = this.dialogueSessionId;
		this.clearDialogueState();
		if (activeSessionId && this.status === 'in_stage' && !this.isDead) {
			this.connection.sendDialogueClose(activeSessionId);
		}
	};

	private clearDialogueState(): void {
		this.dialogueOpen = false;
		this.dialogueSessionId = '';
		this.dialogueNpcId = '';
		this.dialogueNpcName = '';
		this.dialogueNodeId = '';
		this.dialogueText = '';
		this.dialogueResponses = [];
		this.dialogueIsTerminal = false;
	}

	move = (x: number, z: number, y?: number): void => {
		if (this.status !== 'in_stage' || this.isDead) return;
		this.shopOpen = false;
		this.lootOpen = false;
		this.connection.sendMove(x, z, y);
	};

	interact = (action: string, targetId: string): void => {
		if (this.status !== 'in_stage' || this.isDead) return;
		this.connection.sendInteract(action as InteractAction, targetId);
	};

	sendChat = (text: string): void => {
		if (this.status !== 'in_stage') return;
		this.connection.sendChat(text);
	};

	buyOffer = (offer: MerchantOfferSnapshot, quantity: number): void => {
		if (this.status !== 'in_stage' || this.isDead || !this.merchantTargetId) return;
		this.connection.sendMerchantBuy(this.merchantTargetId, offer.item.definition_id, quantity);
	};

	sellSlot = (slot: number, quantity: number): void => {
		if (this.status !== 'in_stage' || this.isDead || !this.merchantTargetId) return;
		this.connection.sendMerchantSell(this.merchantTargetId, slot, quantity);
	};

	equipSlot = (slot: number): void => {
		if (this.status !== 'in_stage' || this.isDead) return;
		this.connection.sendEquip(slot);
	};

	unequipSlot = (slot: string): void => {
		if (this.status !== 'in_stage' || this.isDead) return;
		this.connection.sendUnequip(slot);
	};

	useSlot = (slot: number): void => {
		if (this.status !== 'in_stage' || this.isDead || this.consumableCooldownSeconds > 0) return;
		this.connection.sendUse(slot);
	};

	dropSlot = (slot: number, quantity: number): void => {
		if (this.status !== 'in_stage' || this.isDead) return;
		this.connection.sendDrop(slot, quantity);
	};

	takeLoot = (slot: number, quantity: number): void => {
		if (this.status !== 'in_stage' || this.isDead || !this.lootTargetId) return;
		this.connection.sendContainerTake(this.lootTargetId, slot, quantity);
	};

	handleKeyDown = (event: KeyboardEvent): void => {
		if (event.key === 'Escape') {
			if (this.knowledgeOpen) {
				this.knowledgeOpen = false;
			} else if (this.dialogueOpen) {
				this.closeDialogue();
			} else if (this.questLogOpen) {
				this.questLogOpen = false;
			} else if (this.lootOpen) {
				this.lootOpen = false;
			} else if (this.shopOpen) {
				this.shopOpen = false;
			} else if (this.inventoryOpen) {
				this.inventoryOpen = false;
			}
			return;
		}
		const active = document.activeElement;
		if (
			active instanceof HTMLInputElement ||
			active instanceof HTMLTextAreaElement ||
			(active instanceof HTMLElement && active.isContentEditable)
		) {
			return;
		}
		if (event.key === 'i' || event.key === 'I') {
			this.inventoryOpen = !this.inventoryOpen;
		} else if (event.key === 'k' || event.key === 'K') {
			this.knowledgeOpen = !this.knowledgeOpen;
		} else if (event.key === 'j' || event.key === 'J') {
			this.questLogOpen = !this.questLogOpen;
		} else if (
			event.key >= '1' &&
			event.key <= '5' &&
			this.status === 'in_stage' &&
			!this.isDead &&
			!this.knowledgeOpen &&
			!this.dialogueOpen &&
			!this.inventoryOpen &&
			!this.shopOpen &&
			!this.lootOpen
		) {
			const idx = Number(event.key) - 1;
			const techId = this.progression?.loadout[idx];
			if (techId) {
				event.preventDefault();
				this.useTechnique(techId);
			}
		}
	};

	private entityLabel(id: string): string {
		return this.entities.find((e) => e.id === id)?.name || 'target';
	}

	private addLog(kind: StageChatMessage['kind'], sender: string, text: string): void {
		this.messages.push({
			id: this.nextMsgId++,
			sender,
			kind,
			text,
			timestamp: new SvelteDate().toLocaleTimeString()
		});
	}

	private redirectOnAuthFailure(message: string): void {
		if (this.intentionalExit) return;
		this.intentionalExit = true;
		this.connection.destroy();
		authSession.invalidateSession(message);
		void goto(resolve('/login'), { replaceState: true });
	}

	private stopCooldownTimer(): void {
		if (this.cooldownTimer !== null) {
			clearInterval(this.cooldownTimer);
			this.cooldownTimer = null;
		}
	}

	private stopTechCooldownTimer(): void {
		if (this.techCooldownTimer !== null) {
			clearInterval(this.techCooldownTimer);
			this.techCooldownTimer = null;
		}
	}

	private syncTechCooldowns(): void {
		const now = Date.now();
		this.techniqueNowMs = now;
		let anyActive = false;
		for (const deadline of Object.values(this.techniqueCooldownDeadlines)) {
			if (deadline > now) {
				anyActive = true;
				break;
			}
		}
		if (!anyActive) {
			this.stopTechCooldownTimer();
		}
	}

	private updateTechCooldownDeadlines(cooldownsMs: Record<string, number> | undefined): void {
		const now = Date.now();
		const next: Record<string, number> = {};
		let anyActive = false;
		if (cooldownsMs) {
			for (const [id, rem] of Object.entries(cooldownsMs)) {
				if (rem > 0) {
					next[id] = now + rem;
					anyActive = true;
				}
			}
		}
		this.techniqueCooldownDeadlines = next;
		this.techniqueNowMs = now;
		if (anyActive && this.techCooldownTimer === null) {
			this.techCooldownTimer = setInterval(() => this.syncTechCooldowns(), 100);
		} else if (!anyActive) {
			this.stopTechCooldownTimer();
		}
	}

	private showTechniqueToast(message: string): void {
		this.techniqueToast = message;
		if (this.techToastTimer !== null) {
			clearTimeout(this.techToastTimer);
		}
		this.techToastTimer = setTimeout(() => {
			this.techToastTimer = null;
			this.techniqueToast = '';
		}, 3000);
	}

	private syncCooldownSeconds(): void {
		const remMs = this.consumableCooldownUntil - Date.now();
		if (remMs <= 0) {
			this.consumableCooldownSeconds = 0;
			this.consumableCooldownUntil = 0;
			this.stopCooldownTimer();
			return;
		}
		this.consumableCooldownSeconds = Math.ceil(remMs / 1000);
	}

	private startConsumableCooldown(cooldownMs: number): void {
		if (cooldownMs <= 0) return;
		this.consumableCooldownUntil = Date.now() + cooldownMs;
		this.syncCooldownSeconds();
		if (this.cooldownTimer === null) {
			this.cooldownTimer = setInterval(() => this.syncCooldownSeconds(), 250);
		}
	}

	private resetTransientConnectionState(): void {
		this.isDead = false;
		this.shopOpen = false;
		this.clearDialogueState();
		this.questLogOpen = false;
		this.knowledgeOpen = false;
		this.progressionFeedback = '';
		this.attackTargetId = '';
		this.recentHits = {};
		this.recentAttacks = {};
		this.localStamina = undefined;
		this.localFocus = undefined;
		this.techniqueCooldownDeadlines = {};
		this.techniqueToast = '';
		this.stopTechCooldownTimer();
		this.consumableCooldownUntil = 0;
		this.consumableCooldownSeconds = 0;
		this.stopCooldownTimer();
	}

	private async hydrateProgressionCatalog(): Promise<void> {
		try {
			this.progressionCatalog = await fetchProgressionCatalog(PUBLIC_API_URL);
		} catch (err) {
			this.addLog(
				'error',
				'Progression',
				err instanceof Error ? err.message : 'Failed to load progression catalog.'
			);
		}
	}

	private async hydrateCharacterAttributes(): Promise<void> {
		if (this.characterAttributes || !authSession.session?.token || !this.characterId) return;
		try {
			const list = await fetchCharacters(PUBLIC_API_URL, authSession.session.token);
			const found = list.find((c) => c.id === this.characterId);
			if (found) {
				this.characterAttributes = found.attributes;
				saveSelectedCharacter({ id: found.id, name: found.name, attributes: found.attributes });
			}
		} catch {
			// Attribute fetch is best-effort for HUD display; never block stage connection.
		}
	}

	private handleMessage(msg: ServerMessage): void {
		switch (msg.action) {
			case Action.Handshake:
				this.addLog(
					'system',
					'System',
					`Connected as ${this.selectedCharacter?.name ?? 'unknown'}`
				);
				break;

			case Action.StageLoad: {
				const stageId = msg.payload.stage_id;
				const config = resolveStagePresentation(msg.payload, PUBLIC_API_URL);
				const seq = ++this.stageLoadSeq;
				this.stageId = stageId;
				this.stageName = msg.payload.stage_name;
				this.stageConfig = config;
				this.entities = [];
				this.localEntityId = '';
				this.localStamina = undefined;
				this.localFocus = undefined;
				this.attackTargetId = '';
				this.recentHits = {};
				this.shopOpen = false;
				this.merchantTargetId = '';
				this.merchantOffers = [];
				this.lootOpen = false;
				this.lootTargetId = '';
				this.lootItems = [];
				this.clearDialogueState();
				this.status = 'loading_stage';
				this.addLog('system', 'System', `Loading ${msg.payload.stage_name}...`);

				if (config.visualAssetUrl) {
					void loadStageVisualAsset(config.visualAssetUrl)
						.catch((err: unknown) => {
							if (seq !== this.stageLoadSeq || this.intentionalExit) return;
							this.addLog(
								'error',
								'Stage',
								err instanceof Error
									? `Failed to load stage visual: ${err.message}`
									: 'Failed to load stage visual.'
							);
						})
						.finally(() => {
							if (seq !== this.stageLoadSeq || this.intentionalExit || !this.connection.isOpen) {
								return;
							}
							this.connection.sendStageLoaded(stageId);
						});
				} else {
					this.connection.sendStageLoaded(stageId);
				}
				break;
			}

			case Action.Snapshot:
				if (this.status !== 'in_stage') {
					this.status = 'in_stage';
					this.addLog('system', 'System', `Entered ${this.stageName}`);
				}
				if (msg.payload.local_entity_id) {
					this.localEntityId = msg.payload.local_entity_id;
					this.isDead = false;
				}
				this.tick = msg.payload.tick;
				this.entities = msg.payload.entities;
				break;

			case Action.EntityDied:
				this.handleEntityDied(msg.payload.entity_id, msg.payload.killer_id);
				break;

			case Action.AttackStarted:
				if (this.localEntityId && msg.payload.attacker_id === this.localEntityId) {
					this.attackTargetId = msg.payload.target_id;
					this.addLog('system', 'Combat', `Attacking ${this.entityLabel(msg.payload.target_id)}.`);
				}
				break;

			case Action.AttackExecuted:
				this.recentHits = {
					...this.recentHits,
					[msg.payload.target_id]: { damage: msg.payload.damage, seq: this.nextHitSeq++ }
				};
				if (msg.payload.attacker_id) {
					this.recentAttacks = {
						...this.recentAttacks,
						[msg.payload.attacker_id]: { seq: this.nextHitSeq++ }
					};
				}
				if (this.localEntityId && msg.payload.attacker_id === this.localEntityId) {
					this.addLog(
						'system',
						'Combat',
						`You hit ${this.entityLabel(msg.payload.target_id)} for ${msg.payload.damage} damage.`
					);
				} else if (this.localEntityId && msg.payload.target_id === this.localEntityId) {
					this.addLog(
						'error',
						'Combat',
						`${this.entityLabel(msg.payload.attacker_id)} hit you for ${msg.payload.damage} damage.`
					);
				}
				break;

			case Action.AttackStopped:
				if (this.localEntityId && msg.payload.attacker_id === this.localEntityId) {
					if (this.attackTargetId === msg.payload.target_id) {
						this.attackTargetId = '';
					}
					const target = this.entities.find((e) => e.id === msg.payload.target_id);
					if (!target?.health || target.health.current > 0) {
						this.addLog(
							'system',
							'Combat',
							`Stopped attacking ${this.entityLabel(msg.payload.target_id)}.`
						);
					}
				}
				break;

			case Action.PlayerJoined:
				this.addLog('system', 'System', `${msg.payload.player_name} joined`);
				break;

			case Action.PlayerLeft:
				this.addLog('system', 'System', `Player ${msg.payload.character_id.slice(0, 8)} left`);
				break;

			case Action.PlayerRespawned:
				this.entities = this.entities.map((e) =>
					e.id === msg.payload.entity_id
						? {
								...e,
								position: msg.payload.position,
								rotation: msg.payload.rotation
							}
						: e
				);
				if (this.localEntityId && msg.payload.entity_id === this.localEntityId) {
					this.isDead = false;
					this.addLog('system', 'System', 'You respawned.');
				}
				break;

			case Action.PlayerResources:
				if (!this.localEntityId || msg.payload.entity_id === this.localEntityId) {
					if (msg.payload.stamina) {
						this.localStamina = msg.payload.stamina;
					}
					if (msg.payload.focus) {
						this.localFocus = msg.payload.focus;
					}
				}
				break;

			case Action.PlayerInventory:
				if (!this.localEntityId || msg.payload.entity_id === this.localEntityId) {
					this.inventoryCapacity = msg.payload.capacity;
					this.inventorySlots = msg.payload.slots;
					this.playerEquipment = msg.payload.equipment;
				}
				break;

			case Action.PlayerProgression:
				if (!this.localEntityId || msg.payload.entity_id === this.localEntityId) {
					this.progression = msg.payload;
					if (msg.payload.catalog) {
						this.progressionCatalog = msg.payload.catalog;
					}
					this.updateTechCooldownDeadlines(msg.payload.cooldowns_ms);
				}
				break;

			case Action.TechniqueUse:
				if (msg.payload.restored_health) {
					this.addLog('system', 'Technique', `Restored +${msg.payload.restored_health} HP.`);
					this.showTechniqueToast(`+${msg.payload.restored_health} HP`);
				}
				break;

			case Action.TechniqueDiscover:
				if (msg.payload.success) {
					const name =
						this.progressionCatalog?.techniques.find((t) => t.id === msg.payload.technique_id)
							?.name ?? msg.payload.technique_id;
					this.progressionFeedbackKind = 'info';
					this.progressionFeedback = `Discovered ${name}.`;
				}
				break;

			case Action.LoadoutUpdate:
				if (msg.payload.success) {
					this.progressionFeedbackKind = 'info';
					this.progressionFeedback = `Loadout saved (${msg.payload.loadout.length}/5 equipped).`;
				}
				break;

			case Action.TechniqueToggle: {
				const name =
					this.progressionCatalog?.techniques.find((t) => t.id === msg.payload.technique_id)
						?.name ?? msg.payload.technique_id;
				this.progressionFeedbackKind = 'info';
				this.progressionFeedback = `${name} ${msg.payload.active ? 'activated' : 'deactivated'}.`;
				break;
			}

			case Action.ContainerOpen:
			case Action.ContainerTake:
				this.lootTargetId = msg.payload.target_id;
				this.lootName = msg.payload.name;
				this.lootItems = msg.payload.items;
				this.lootOpen = msg.action === Action.ContainerOpen ? true : msg.payload.items.length > 0;
				this.shopOpen = false;
				if (msg.action === Action.ContainerOpen) {
					this.clearDialogueState();
				}
				break;

			case Action.DialogueState:
				this.shopOpen = false;
				this.lootOpen = false;
				this.dialogueSessionId = msg.payload.session_id;
				this.dialogueNpcId = msg.payload.npc_id;
				this.dialogueNpcName = msg.payload.npc_name;
				this.dialogueNodeId = msg.payload.node_id;
				this.dialogueText = msg.payload.text;
				this.dialogueResponses = msg.payload.responses;
				this.dialogueIsTerminal = msg.payload.is_terminal;
				this.dialogueOpen = true;
				break;

			case Action.DialogueEnded:
				if (this.dialogueSessionId && msg.payload.session_id !== this.dialogueSessionId) {
					break;
				}
				if (msg.payload.reason === 'completed' && this.dialogueIsTerminal && this.dialogueOpen) {
					// Keep informational/terminal node visible until the player clicks Close.
					this.dialogueSessionId = '';
				} else {
					this.clearDialogueState();
				}
				break;

			case Action.QuestState:
				this.quests = msg.payload.quests;
				break;

			case Action.QuestUpdated: {
				const prev = this.quests.find((q) => q.quest_id === msg.payload.quest.quest_id);
				this.upsertQuest(msg.payload.quest);
				if (msg.payload.quest.status === 'active' && (!prev || prev.status === 'abandoned')) {
					this.addLog('system', 'Quest', `Accepted ${msg.payload.quest.title}.`);
				}
				break;
			}

			case Action.QuestCompleted: {
				this.upsertQuest(msg.payload.quest);
				const rewardText =
					msg.payload.quest.rewards.length > 0
						? ` (${msg.payload.quest.rewards.map((r) => `${r.quantity}× ${r.name}`).join(', ')})`
						: '';
				this.addLog('system', 'Quest', `Completed ${msg.payload.quest.title}${rewardText}.`);
				break;
			}

			case Action.QuestAbandoned:
				this.upsertQuest(msg.payload.quest);
				this.addLog('system', 'Quest', `Abandoned ${msg.payload.quest.title}.`);
				break;

			case Action.InventoryUse:
				this.handleInventoryUse(
					msg.payload.health_restored,
					msg.payload.stamina_restored,
					msg.payload.cooldown_ms
				);
				break;

			case Action.InventoryDrop:
				this.addLog(
					'system',
					'Item',
					`Dropped ${msg.payload.quantity}× ${msg.payload.item_id.split('/').pop()?.replaceAll('_', ' ') ?? 'item'} into a Loot Bag.`
				);
				break;

			case Action.MerchantOpen:
			case Action.MerchantBuy:
				this.handleMerchantUpdate(
					msg.action,
					msg.payload.target_id,
					msg.payload.name,
					msg.payload.greeting,
					msg.payload.offers
				);
				break;

			case Action.ChatMessage:
				this.addLog(
					msg.payload.character_id === this.characterId ? 'you' : 'other',
					msg.payload.player_name,
					msg.payload.text
				);
				break;

			case Action.PlayerMove:
				if (!msg.payload.success) {
					this.addLog('error', 'Move', 'Movement failed.');
				}
				break;

			case Action.DoorOpen:
			case Action.DoorClose:
				this.addLog(
					msg.payload.success ? 'system' : 'error',
					'Interact',
					msg.payload.message || (msg.payload.success ? 'Interacted.' : 'Cannot interact.')
				);
				break;

			case Action.NPCTalk:
				if (!msg.payload.success) {
					this.addLog('error', 'Interact', msg.payload.message || 'Cannot talk right now.');
				}
				break;

			case Action.ContemplationOpen:
				if (msg.payload.success) {
					this.shopOpen = false;
					this.lootOpen = false;
					this.clearDialogueState();
					this.inventoryOpen = false;
					this.knowledgeTab = 'loadout';
					this.knowledgeOpen = true;
				} else {
					this.addLog('error', 'Interact', msg.payload.message || 'Cannot contemplate here.');
				}
				break;

			case Action.ItemPickup:
				if (!msg.payload.success || msg.payload.message) {
					this.addLog(
						msg.payload.success ? 'system' : 'error',
						'Interact',
						msg.payload.message || (msg.payload.success ? 'Interacted.' : 'Cannot interact.')
					);
				}
				break;

			case Action.TargetAttack:
				if (!msg.payload.success) {
					this.addLog('error', 'Combat', msg.payload.message || 'Cannot attack target.');
				} else if (msg.payload.message) {
					this.addLog('system', 'Combat', msg.payload.message);
				}
				break;

			case Action.Error:
				this.addLog('error', 'Error', `[${msg.payload.code}] ${msg.payload.message}`);
				if (this.knowledgeOpen) {
					this.progressionFeedbackKind = 'error';
					this.progressionFeedback = msg.payload.message;
				} else if (this.status === 'in_stage') {
					this.showTechniqueToast(msg.payload.message);
				}
				if (
					msg.payload.code === ErrorCode.Unauthorized ||
					msg.payload.code === ErrorCode.AuthTimeout
				) {
					this.redirectOnAuthFailure(
						`Authentication rejected (${msg.payload.message}). Please sign in again.`
					);
				}
				break;
		}
	}

	private handleEntityDied(entityId: string, killerId?: string): void {
		const diedEntity = this.entities.find((e) => e.id === entityId);
		this.entities = this.entities.map((e) =>
			e.id === entityId && e.health ? { ...e, health: { ...e.health, current: 0 } } : e
		);
		if (this.attackTargetId === entityId) {
			this.attackTargetId = '';
		}
		if (entityId in this.recentHits) {
			const rest = { ...this.recentHits };
			delete rest[entityId];
			this.recentHits = rest;
		}
		if (this.localEntityId && entityId === this.localEntityId && !this.isDead) {
			if (killerId) {
				const killer = this.entities.find((e) => e.id === killerId);
				this.deathMessage = 'You were killed';
				this.deathSubtitle = killer?.name ? `by ${killer.name}` : '';
				this.addLog(
					'system',
					'System',
					killer?.name ? `You were killed by ${killer.name}.` : 'You were killed.'
				);
			} else {
				this.deathMessage = 'You died';
				this.deathSubtitle = '';
				this.addLog('system', 'System', 'You died.');
			}
			this.isDead = true;
			this.shopOpen = false;
			this.clearDialogueState();
			return;
		}
		if (entityId !== this.localEntityId) {
			const diedName = diedEntity?.name || 'target';
			if (this.localEntityId && killerId === this.localEntityId) {
				this.addLog('system', 'Combat', `You killed ${diedName}.`);
			} else if (diedEntity?.name) {
				this.addLog('system', 'System', `${diedName} died.`);
			}
		}
	}

	private handleInventoryUse(
		healthRestored?: number,
		staminaRestored?: number,
		cooldownMs?: number
	): void {
		const gains: string[] = [];
		if (healthRestored) {
			gains.push(`+${healthRestored} HP`);
		}
		if (staminaRestored) {
			gains.push(`+${staminaRestored} Stamina`);
		}
		if (gains.length > 0) {
			this.addLog('system', 'Item', `Restored ${gains.join(', ')}.`);
		}
		if (cooldownMs) {
			this.startConsumableCooldown(cooldownMs);
		}
	}

	private handleMerchantUpdate(
		action: typeof Action.MerchantOpen | typeof Action.MerchantBuy,
		targetId: string,
		name: string | undefined,
		greeting: string | undefined,
		offers: MerchantOfferSnapshot[]
	): void {
		this.merchantTargetId = targetId;
		if (name) {
			this.shopMerchantName = name;
		}
		if (action === Action.MerchantOpen) {
			this.shopGreeting = greeting ?? '';
		} else if (greeting) {
			this.shopGreeting = greeting;
		}
		this.merchantOffers = offers;
		this.shopOpen = true;
		this.lootOpen = false;
		this.clearDialogueState();
	}

	private upsertQuest(entry: QuestEntrySnapshot): void {
		const idx = this.quests.findIndex((q) => q.quest_id === entry.quest_id);
		if (idx === -1) {
			this.quests = [...this.quests, entry];
			return;
		}
		this.quests = this.quests.map((q, i) => (i === idx ? entry : q));
	}
}
