<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { PUBLIC_API_URL, PUBLIC_WS_URL } from '$app/env/public';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { authSession } from '#lib/auth/session.svelte.ts';
	import ConnectionOverlay from '#lib/components/play/ConnectionOverlay.svelte';
	import DeathOverlay from '#lib/components/play/DeathOverlay.svelte';
	import InventoryPanel from '#lib/components/play/InventoryPanel.svelte';
	import LootPanel from '#lib/components/play/LootPanel.svelte';
	import PlayHud, { type PlayConnectionStatus } from '#lib/components/play/PlayHud.svelte';
	import ShopPanel from '#lib/components/play/ShopPanel.svelte';
	import StageChat, { type StageChatMessage } from '#lib/components/play/StageChat.svelte';
	import ProtectedRouteGuard from '#lib/components/ui/ProtectedRouteGuard.svelte';
	import StageCanvas from '#lib/game/StageCanvas.svelte';
	import { loadSelectedCharacter, saveSelectedCharacter } from '#lib/characters/selection.ts';
	import { isMerchantEntity, totalCurrencyGold, totalInventoryCount } from '#lib/game/shop.ts';
	import { fetchCharacters, type CharacterAttributes } from '#lib/net/characters.ts';
	import { GameConnection } from '#lib/net/connection.ts';
	import {
		Action,
		ErrorCode,
		type EntitySnapshot,
		type InteractAction,
		type InventorySlotSnapshot,
		type ItemSummarySnapshot,
		type MerchantOfferSnapshot,
		type ResourceSnapshot,
		type ServerMessage
	} from '#lib/protocol/index.ts';

	const STAGE_SIZE = 40;

	let status = $state<PlayConnectionStatus>('connecting');
	const selectedCharacter = loadSelectedCharacter();
	const characterId = selectedCharacter?.id ?? '';
	let characterAttributes = $state<CharacterAttributes | undefined>(selectedCharacter?.attributes);
	let localEntityId = $state('');
	let stageName = $state('');
	let tick = $state(0);
	let entities = $state<EntitySnapshot[]>([]);
	let localHealth = $derived(entities.find((e) => e.id === localEntityId)?.health);
	let localStamina = $state<ResourceSnapshot | undefined>(undefined);
	let messages = $state<StageChatMessage[]>([]);
	let disconnectReason = $state('');
	let loggingOut = $state(false);
	let isDead = $state(false);
	let deathMessage = $state('You died');
	let deathSubtitle = $state('');
	let attackTargetId = $state('');
	let recentHits = $state<Record<string, { damage: number; seq: number }>>({});
	let shopOpen = $state(false);
	let shopMerchantName = $state('Shop Keeper');
	let shopGreeting = $state('');
	let merchantTargetId = $state('');
	let merchantOffers = $state<MerchantOfferSnapshot[]>([]);
	let lootOpen = $state(false);
	let lootTargetId = $state('');
	let lootName = $state('');
	let lootItems = $state<InventorySlotSnapshot[]>([]);
	let inventoryOpen = $state(false);
	let inventoryCapacity = $state(20);
	let inventorySlots = $state<InventorySlotSnapshot[]>([]);
	let playerEquipment = $state<Record<string, ItemSummarySnapshot>>({});
	let consumableCooldownUntil = $state(0);
	let consumableCooldownSeconds = $state(0);
	let playerGold = $derived(totalCurrencyGold(inventorySlots));
	let inventoryCount = $derived(totalInventoryCount(inventorySlots));

	let cooldownTimer: ReturnType<typeof setInterval> | null = null;

	function stopCooldownTimer() {
		if (cooldownTimer !== null) {
			clearInterval(cooldownTimer);
			cooldownTimer = null;
		}
	}

	function syncCooldownSeconds() {
		const remMs = consumableCooldownUntil - Date.now();
		if (remMs <= 0) {
			consumableCooldownSeconds = 0;
			consumableCooldownUntil = 0;
			stopCooldownTimer();
			return;
		}
		consumableCooldownSeconds = Math.ceil(remMs / 1000);
	}

	function startConsumableCooldown(cooldownMs: number) {
		if (cooldownMs <= 0) return;
		consumableCooldownUntil = Date.now() + cooldownMs;
		syncCooldownSeconds();
		if (cooldownTimer === null) {
			cooldownTimer = setInterval(syncCooldownSeconds, 250);
		}
	}

	let nextMsgId = 1;
	let nextHitSeq = 1;
	let intentionalExit = false;

	function entityLabel(id: string): string {
		return entities.find((e) => e.id === id)?.name || 'target';
	}

	function formatTime(): string {
		return new Date().toLocaleTimeString();
	}

	function addLog(kind: StageChatMessage['kind'], sender: string, text: string) {
		messages.push({
			id: nextMsgId++,
			sender,
			kind,
			text,
			timestamp: formatTime()
		});
	}

	function redirectOnAuthFailure(message: string) {
		if (intentionalExit) return;
		intentionalExit = true;
		connection.destroy();
		authSession.invalidateSession(message);
		void goto(resolve('/login'), { replaceState: true });
	}

	const connection = new GameConnection({
		onOpen: () => {
			const token = authSession.session?.token;
			if (!token) {
				redirectOnAuthFailure('Your session is missing or expired. Please sign in again.');
				return;
			}
			if (!selectedCharacter) {
				returnToLobby();
				return;
			}
			connection.sendHandshake(token, selectedCharacter.id);
		},
		onMessage: (msg: ServerMessage) => {
			switch (msg.action) {
				case Action.Handshake:
					addLog('system', 'System', `Connected as ${selectedCharacter?.name ?? 'unknown'}`);
					break;

				case Action.StageLoad:
					stageName = msg.payload.stage_name;
					entities = [];
					localEntityId = '';
					localStamina = undefined;
					attackTargetId = '';
					recentHits = {};
					shopOpen = false;
					merchantTargetId = '';
					merchantOffers = [];
					lootOpen = false;
					lootTargetId = '';
					lootItems = [];
					status = 'loading_stage';
					addLog('system', 'System', `Loading ${msg.payload.stage_name}...`);
					connection.sendStageLoaded(msg.payload.stage_id);
					break;

				case Action.Snapshot:
					if (status !== 'in_stage') {
						status = 'in_stage';
						addLog('system', 'System', `Entered ${stageName}`);
					}
					if (msg.payload.local_entity_id) {
						localEntityId = msg.payload.local_entity_id;
						isDead = false;
					}
					tick = msg.payload.tick;
					entities = msg.payload.entities;
					break;

				case Action.EntityDied: {
					const diedEntity = entities.find((e) => e.id === msg.payload.entity_id);
					entities = entities.map((e) =>
						e.id === msg.payload.entity_id && e.health
							? { ...e, health: { ...e.health, current: 0 } }
							: e
					);
					if (attackTargetId === msg.payload.entity_id) {
						attackTargetId = '';
					}
					if (msg.payload.entity_id in recentHits) {
						const rest = { ...recentHits };
						delete rest[msg.payload.entity_id];
						recentHits = rest;
					}
					if (localEntityId && msg.payload.entity_id === localEntityId && !isDead) {
						if (msg.payload.killer_id) {
							const killer = entities.find((e) => e.id === msg.payload.killer_id);
							deathMessage = 'You were killed';
							deathSubtitle = killer?.name ? `by ${killer.name}` : '';
							addLog(
								'system',
								'System',
								killer?.name ? `You were killed by ${killer.name}.` : 'You were killed.'
							);
						} else {
							deathMessage = 'You died';
							deathSubtitle = '';
							addLog('system', 'System', 'You died.');
						}
						isDead = true;
						shopOpen = false;
					} else if (msg.payload.entity_id !== localEntityId) {
						const diedName = diedEntity?.name || 'target';
						if (localEntityId && msg.payload.killer_id === localEntityId) {
							addLog('system', 'Combat', `You killed ${diedName}.`);
						} else if (diedEntity?.name) {
							addLog('system', 'System', `${diedName} died.`);
						}
					}
					break;
				}

				case Action.AttackStarted:
					if (localEntityId && msg.payload.attacker_id === localEntityId) {
						attackTargetId = msg.payload.target_id;
						addLog('system', 'Combat', `Attacking ${entityLabel(msg.payload.target_id)}.`);
					}
					break;

				case Action.AttackExecuted:
					recentHits = {
						...recentHits,
						[msg.payload.target_id]: { damage: msg.payload.damage, seq: nextHitSeq++ }
					};
					if (localEntityId && msg.payload.attacker_id === localEntityId) {
						addLog(
							'system',
							'Combat',
							`You hit ${entityLabel(msg.payload.target_id)} for ${msg.payload.damage} damage.`
						);
					} else if (localEntityId && msg.payload.target_id === localEntityId) {
						addLog(
							'error',
							'Combat',
							`${entityLabel(msg.payload.attacker_id)} hit you for ${msg.payload.damage} damage.`
						);
					}
					break;

				case Action.AttackStopped:
					if (localEntityId && msg.payload.attacker_id === localEntityId) {
						if (attackTargetId === msg.payload.target_id) {
							attackTargetId = '';
						}
						const target = entities.find((e) => e.id === msg.payload.target_id);
						if (!target?.health || target.health.current > 0) {
							addLog(
								'system',
								'Combat',
								`Stopped attacking ${entityLabel(msg.payload.target_id)}.`
							);
						}
					}
					break;

				case Action.PlayerJoined:
					addLog('system', 'System', `${msg.payload.player_name} joined`);
					break;

				case Action.PlayerLeft:
					addLog('system', 'System', `Player ${msg.payload.character_id.slice(0, 8)} left`);
					break;

				case Action.PlayerRespawned:
					entities = entities.map((e) =>
						e.id === msg.payload.entity_id
							? {
									...e,
									position: msg.payload.position,
									rotation: msg.payload.rotation
								}
							: e
					);
					if (localEntityId && msg.payload.entity_id === localEntityId) {
						isDead = false;
						addLog('system', 'System', 'You respawned.');
					}
					break;

				case Action.PlayerResources:
					if (!localEntityId || msg.payload.entity_id === localEntityId) {
						localStamina = msg.payload.stamina;
					}
					break;

				case Action.PlayerInventory:
					if (!localEntityId || msg.payload.entity_id === localEntityId) {
						inventoryCapacity = msg.payload.capacity;
						inventorySlots = msg.payload.slots;
						playerEquipment = msg.payload.equipment;
					}
					break;

				case Action.ContainerOpen:
				case Action.ContainerTake:
					lootTargetId = msg.payload.target_id;
					lootName = msg.payload.name;
					lootItems = msg.payload.items;
					lootOpen = msg.action === Action.ContainerOpen ? true : msg.payload.items.length > 0;
					shopOpen = false;
					break;

				case Action.InventoryUse: {
					const gains: string[] = [];
					if (msg.payload.health_restored) {
						gains.push(`+${msg.payload.health_restored} HP`);
					}
					if (msg.payload.stamina_restored) {
						gains.push(`+${msg.payload.stamina_restored} Stamina`);
					}
					if (gains.length > 0) {
						addLog('system', 'Item', `Restored ${gains.join(', ')}.`);
					}
					if (msg.payload.cooldown_ms) {
						startConsumableCooldown(msg.payload.cooldown_ms);
					}
					break;
				}

				case Action.InventoryDrop:
					addLog(
						'system',
						'Item',
						`Dropped ${msg.payload.quantity}× ${msg.payload.item_id.split('/').pop()?.replaceAll('_', ' ') ?? 'item'} into a Loot Bag.`
					);
					break;

				case Action.MerchantOpen:
				case Action.MerchantBuy:
					merchantTargetId = msg.payload.target_id;
					if (msg.payload.name) {
						shopMerchantName = msg.payload.name;
					}
					merchantOffers = msg.payload.offers;
					shopOpen = true;
					lootOpen = false;
					break;

				case Action.ChatMessage:
					addLog(
						msg.payload.character_id === characterId ? 'you' : 'other',
						msg.payload.player_name,
						msg.payload.text
					);
					break;

				case Action.PlayerMove:
					if (!msg.payload.success) {
						addLog('error', 'Move', 'Movement failed.');
					}
					break;

				case Action.DoorOpen:
				case Action.DoorClose:
					addLog(
						msg.payload.success ? 'system' : 'error',
						'Interact',
						msg.payload.message || (msg.payload.success ? 'Interacted.' : 'Cannot interact.')
					);
					break;

				case Action.NPCTalk: {
					const speaker = entities.find((e) => e.id === msg.payload.target_id);
					addLog(
						msg.payload.success ? 'system' : 'error',
						'Interact',
						msg.payload.message || (msg.payload.success ? 'Interacted.' : 'Cannot interact.')
					);
					if (msg.payload.success && isMerchantEntity(speaker)) {
						shopMerchantName = speaker?.name || 'Shop Keeper';
						shopGreeting = msg.payload.message || '';
						merchantTargetId = msg.payload.target_id;
						shopOpen = true;
						lootOpen = false;
						connection.sendMerchantOpen(msg.payload.target_id);
					}
					break;
				}

				case Action.ItemPickup:
					if (!msg.payload.success || msg.payload.message) {
						addLog(
							msg.payload.success ? 'system' : 'error',
							'Interact',
							msg.payload.message || (msg.payload.success ? 'Interacted.' : 'Cannot interact.')
						);
					}
					break;

				case Action.TargetAttack:
					if (!msg.payload.success) {
						addLog('error', 'Combat', msg.payload.message || 'Cannot attack target.');
					} else if (msg.payload.message) {
						addLog('system', 'Combat', msg.payload.message);
					}
					break;

				case Action.Error:
					addLog('error', 'Error', `[${msg.payload.code}] ${msg.payload.message}`);
					if (
						msg.payload.code === ErrorCode.Unauthorized ||
						msg.payload.code === ErrorCode.AuthTimeout
					) {
						redirectOnAuthFailure(
							`Authentication rejected (${msg.payload.message}). Please sign in again.`
						);
					}
					break;
			}
		},
		onInvalidMessage: (raw) => {
			addLog('error', 'Server', `Unrecognized message: ${raw}`);
		},
		onError: () => {
			isDead = false;
			shopOpen = false;
			attackTargetId = '';
			recentHits = {};
			consumableCooldownUntil = 0;
			consumableCooldownSeconds = 0;
			stopCooldownTimer();
			if (intentionalExit) return;
			status = 'error';
			disconnectReason = 'WebSocket connection error.';
			addLog('error', 'System', 'WebSocket error');
		},
		onClose: (code, reason) => {
			entities = [];
			isDead = false;
			shopOpen = false;
			attackTargetId = '';
			recentHits = {};
			consumableCooldownUntil = 0;
			consumableCooldownSeconds = 0;
			stopCooldownTimer();
			if (intentionalExit) return;
			if (status !== 'error') {
				status = 'disconnected';
			}
			disconnectReason = reason ? `${reason} (code ${code})` : `Connection closed (code ${code}).`;
			addLog('system', 'System', disconnectReason);
		}
	});

	function connectWorld() {
		if (!authSession.session) return;
		if (!selectedCharacter) {
			returnToLobby();
			return;
		}
		intentionalExit = false;
		disconnectReason = '';
		status = 'connecting';
		stageName = '';
		entities = [];
		localEntityId = '';
		attackTargetId = '';
		recentHits = {};
		tick = 0;
		isDead = false;
		shopOpen = false;
		deathMessage = 'You died';
		deathSubtitle = '';
		connection.connect(PUBLIC_WS_URL);
	}

	async function hydrateCharacterAttributes() {
		if (characterAttributes || !authSession.session?.token || !characterId) return;
		try {
			const list = await fetchCharacters(PUBLIC_API_URL, authSession.session.token);
			const found = list.find((c) => c.id === characterId);
			if (found) {
				characterAttributes = found.attributes;
				saveSelectedCharacter({ id: found.id, name: found.name, attributes: found.attributes });
			}
		} catch {
			// Attribute fetch is best-effort for HUD display; never block stage connection.
		}
	}

	onMount(() => {
		if (authSession.isAuthenticated) {
			void hydrateCharacterAttributes();
			connectWorld();
		}
	});

	onDestroy(() => {
		intentionalExit = true;
		stopCooldownTimer();
		connection.destroy();
	});

	function returnToLobby() {
		intentionalExit = true;
		connection.disconnect('Returning to lobby');
		void goto(resolve('/lobby'));
	}

	async function handleLogout() {
		if (loggingOut) return;
		loggingOut = true;
		intentionalExit = true;
		connection.disconnect('Logged out');
		await authSession.logout();
		await goto(resolve('/login'), { replaceState: true });
	}

	function handleMove(x: number, z: number) {
		if (status !== 'in_stage' || isDead) return;
		shopOpen = false;
		lootOpen = false;
		connection.sendMove(x, z);
	}

	function handleBuyOffer(offer: MerchantOfferSnapshot, quantity: number) {
		if (status !== 'in_stage' || isDead || !merchantTargetId) return;
		connection.sendMerchantBuy(merchantTargetId, offer.item.definition_id, quantity);
	}

	function handleSellSlot(slot: number, quantity: number) {
		if (status !== 'in_stage' || isDead || !merchantTargetId) return;
		connection.sendMerchantSell(merchantTargetId, slot, quantity);
	}

	function handleEquipSlot(slot: number) {
		if (status !== 'in_stage' || isDead) return;
		connection.sendEquip(slot);
	}

	function handleUnequipSlot(slot: string) {
		if (status !== 'in_stage' || isDead) return;
		connection.sendUnequip(slot);
	}

	function handleUseSlot(slot: number) {
		if (status !== 'in_stage' || isDead || consumableCooldownSeconds > 0) return;
		connection.sendUse(slot);
	}

	function handleDropSlot(slot: number, quantity: number) {
		if (status !== 'in_stage' || isDead) return;
		connection.sendDrop(slot, quantity);
	}

	function handleTakeLoot(slot: number, quantity: number) {
		if (status !== 'in_stage' || isDead || !lootTargetId) return;
		connection.sendContainerTake(lootTargetId, slot, quantity);
	}

	function handleWindowKeyDown(event: KeyboardEvent) {
		if (event.key === 'Escape') {
			if (lootOpen) {
				lootOpen = false;
			} else if (shopOpen) {
				shopOpen = false;
			} else if (inventoryOpen) {
				inventoryOpen = false;
			}
			return;
		}
		if (event.key !== 'i' && event.key !== 'I') return;
		const active = document.activeElement;
		if (
			active instanceof HTMLInputElement ||
			active instanceof HTMLTextAreaElement ||
			(active instanceof HTMLElement && active.isContentEditable)
		) {
			return;
		}
		inventoryOpen = !inventoryOpen;
	}

	function handleInteract(action: string, targetId: string) {
		if (status !== 'in_stage' || isDead) return;
		connection.sendInteract(action as InteractAction, targetId);
	}

	function handleSendChat(text: string) {
		if (status !== 'in_stage') return;
		connection.sendChat(text);
	}
</script>

<svelte:window onkeydown={handleWindowKeyDown} />

<svelte:head>
	<title>{stageName ? `${stageName} · Freelands` : 'Play · Freelands'}</title>
</svelte:head>

<ProtectedRouteGuard>
	{#if authSession.session}
		<div class="fixed inset-0 h-screen w-screen overflow-hidden bg-[#0e1013]">
			<StageCanvas
				{entities}
				{localEntityId}
				{localStamina}
				{attackTargetId}
				{recentHits}
				stageSize={STAGE_SIZE}
				interactive={status === 'in_stage' && !isDead}
				onMove={handleMove}
				onInteract={handleInteract}
			/>

			<PlayHud
				{status}
				{stageName}
				{tick}
				entityCount={entities.length}
				username={authSession.session.username}
				{loggingOut}
				{inventoryCount}
				{inventoryOpen}
				onToggleInventory={() => (inventoryOpen = !inventoryOpen)}
				onReturnToLobby={returnToLobby}
				onLogout={() => void handleLogout()}
			/>

			<ShopPanel
				open={shopOpen}
				merchantName={shopMerchantName}
				greeting={shopGreeting}
				gold={playerGold}
				offers={merchantOffers}
				disabled={isDead}
				onBuy={handleBuyOffer}
				onClose={() => (shopOpen = false)}
			/>

			<LootPanel
				open={lootOpen}
				containerName={lootName}
				items={lootItems}
				disabled={isDead}
				onTake={handleTakeLoot}
				onClose={() => (lootOpen = false)}
			/>

			<InventoryPanel
				open={inventoryOpen}
				characterName={selectedCharacter?.name ?? ''}
				health={localHealth}
				stamina={localStamina}
				attributes={characterAttributes}
				gold={playerGold}
				capacity={inventoryCapacity}
				slots={inventorySlots}
				equipment={playerEquipment}
				merchantOpen={shopOpen && Boolean(merchantTargetId)}
				cooldownSeconds={consumableCooldownSeconds}
				disabled={isDead}
				onUse={handleUseSlot}
				onEquip={handleEquipSlot}
				onUnequip={handleUnequipSlot}
				onSell={handleSellSlot}
				onDrop={handleDropSlot}
				onClose={() => (inventoryOpen = false)}
			/>

			<StageChat {messages} disabled={status !== 'in_stage' || isDead} onSend={handleSendChat} />

			{#if status !== 'in_stage' && !(isDead && status === 'loading_stage')}
				<ConnectionOverlay
					mode={status}
					{stageName}
					reason={disconnectReason}
					onReconnect={connectWorld}
					onReturnToLobby={returnToLobby}
				/>
			{/if}

			<DeathOverlay visible={isDead} message={deathMessage} subtitle={deathSubtitle} />
		</div>
	{/if}
</ProtectedRouteGuard>
