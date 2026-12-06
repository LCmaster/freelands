<script lang="ts">
	import { onDestroy } from 'svelte';
	import { PUBLIC_API_URL, PUBLIC_WS_URL } from '$app/env/public';
	import StageCanvas from '#lib/game/StageCanvas.svelte';
	import { loginAccount, logoutAccount, registerAccount } from '#lib/net/auth.ts';
	import { GameConnection } from '#lib/net/connection.ts';
	import {
		Action,
		ErrorCode,
		type EntitySnapshot,
		type InteractAction,
		type ServerMessage
	} from '#lib/protocol/index.ts';

	type ConnectionStatus = 'disconnected' | 'connecting' | 'loading_stage' | 'in_stage' | 'error';

	interface ChatMessage {
		id: number;
		sender: string;
		kind: 'you' | 'other' | 'system' | 'error';
		text: string;
		timestamp: string;
	}

	const STAGE_SIZE = 40;

	let username = $state('Aldric');
	let password = $state('');
	let authToken = $state('');
	let authBusy = $state(false);
	let autoLoadStage = $state(true);
	let status = $state<ConnectionStatus>('disconnected');
	let playerId = $state('');
	let stageId = $state('');
	let stageName = $state('');
	let tick = $state(0);
	let entities = $state<EntitySnapshot[]>([]);
	let messageInput = $state('');
	let messages = $state<ChatMessage[]>([]);

	let nextMsgId = 1;

	function formatTime(): string {
		return new Date().toLocaleTimeString();
	}

	function addLog(kind: ChatMessage['kind'], sender: string, text: string) {
		messages.push({
			id: nextMsgId++,
			sender,
			kind,
			text,
			timestamp: formatTime()
		});
	}

	const connection = new GameConnection({
		onOpen: () => {
			connection.sendHandshake(authToken);
		},
		onMessage: (msg: ServerMessage) => {
			switch (msg.action) {
				case Action.Handshake:
					playerId = msg.payload.player_id;
					addLog('system', 'System', `Connected as ${msg.payload.player_name}`);
					break;

				case Action.StageLoad:
					stageId = msg.payload.stage_id;
					stageName = msg.payload.stage_name;
					entities = [];
					status = 'loading_stage';
					if (autoLoadStage) {
						confirmStageLoaded();
					} else {
						addLog('system', 'System', `Ready to spawn in ${stageName}`);
					}
					break;

				case Action.Snapshot:
					if (status !== 'in_stage') {
						status = 'in_stage';
						addLog('system', 'System', `Entered ${stageName}`);
					}
					tick = msg.payload.tick;
					entities = msg.payload.entities;
					break;

				case Action.PlayerJoined:
					addLog('system', 'System', `${msg.payload.player_name} joined`);
					break;

				case Action.PlayerLeft:
					addLog('system', 'System', `Player ${msg.payload.player_id.slice(0, 8)} left`);
					break;

				case Action.ChatMessage:
					addLog(
						msg.payload.player_id === playerId ? 'you' : 'other',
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
				case Action.NPCTalk:
					addLog(
						msg.payload.success ? 'system' : 'error',
						'Interact',
						msg.payload.message || (msg.payload.success ? 'Interacted.' : 'Cannot interact.')
					);
					break;

				case Action.Error:
					if (
						msg.payload.code === ErrorCode.Unauthorized ||
						msg.payload.code === ErrorCode.AuthTimeout
					) {
						authToken = '';
					}
					addLog('error', 'Error', `[${msg.payload.code}] ${msg.payload.message}`);
					break;
			}
		},
		onInvalidMessage: (raw) => {
			addLog('error', 'Server', `Unrecognized message: ${raw}`);
		},
		onError: () => {
			status = 'error';
			addLog('error', 'System', 'WebSocket error');
		},
		onClose: (code, reason) => {
			if (status !== 'error') {
				status = 'disconnected';
			}
			entities = [];
			addLog(
				'system',
				'System',
				reason ? `Disconnected (${code}: ${reason})` : `Disconnected (${code})`
			);
		}
	});

	function confirmStageLoaded() {
		if (!stageId) return;
		addLog('system', 'System', `Loading ${stageName}...`);
		connection.sendStageLoaded(stageId);
	}

	async function authenticateAndConnect(mode: 'login' | 'register') {
		if (authBusy) return;

		const trimmedUser = username.trim();
		if (!trimmedUser) {
			addLog('error', 'Auth', 'Username is required.');
			return;
		}
		if (!password) {
			addLog('error', 'Auth', 'Password is required.');
			return;
		}
		if (mode === 'register' && password.length < 8) {
			addLog('error', 'Auth', 'Password must be at least 8 characters.');
			return;
		}

		authBusy = true;
		status = 'connecting';
		stageId = '';
		stageName = '';
		entities = [];
		tick = 0;

		try {
			if (mode === 'register') {
				await registerAccount(PUBLIC_API_URL, trimmedUser, password);
				addLog('system', 'Auth', `Registered account ${trimmedUser}`);
			}
			const session = await loginAccount(PUBLIC_API_URL, trimmedUser, password);
			authToken = session.token;
			connection.connect(PUBLIC_WS_URL);
		} catch (err) {
			status = 'error';
			addLog('error', 'Auth', err instanceof Error ? err.message : String(err));
		} finally {
			authBusy = false;
		}
	}

	function handleLoginSubmit(event: SubmitEvent) {
		event.preventDefault();
		void authenticateAndConnect('login');
	}

	function logout() {
		const token = authToken;
		authToken = '';
		if (token) {
			void logoutAccount(PUBLIC_API_URL, token).catch(() => {});
		}
		connection.disconnect('Logged out');
	}

	function handleMove(x: number, z: number) {
		if (status !== 'in_stage') return;
		connection.sendMove(x, z);
	}

	function handleInteract(action: string, targetId: string) {
		if (status !== 'in_stage') return;
		connection.sendInteract(action as InteractAction, targetId);
	}

	function sendChat(event: SubmitEvent) {
		event.preventDefault();
		const trimmed = messageInput.trim();
		if (!trimmed || status !== 'in_stage') return;
		connection.sendChat(trimmed);
		messageInput = '';
	}

	onDestroy(() => {
		connection.destroy();
	});
</script>

<div class="fixed inset-0 h-screen w-screen overflow-hidden">
	<StageCanvas
		{entities}
		localPlayerId={playerId}
		stageSize={STAGE_SIZE}
		interactive={status === 'in_stage'}
		onMove={handleMove}
		onInteract={handleInteract}
	/>

	<!-- Minimal top-left auth / stage HUD -->
	<div class="pointer-events-none fixed top-3 left-3 flex flex-wrap items-center gap-2">
		<div
			class="pointer-events-auto flex flex-wrap items-center gap-2 rounded bg-black/70 px-3 py-2 text-xs text-white"
		>
			<span class="font-semibold uppercase">{status.replace('_', ' ')}</span>
			{#if stageName}
				<span class="text-gray-300">| {stageName} · tick {tick} · {entities.length} entities</span>
			{/if}

			{#if status === 'disconnected' || status === 'error'}
				<form onsubmit={handleLoginSubmit} class="flex flex-wrap items-center gap-2">
					<input
						type="text"
						bind:value={username}
						disabled={authBusy}
						placeholder="Username"
						aria-label="Username"
						class="w-28 rounded border-gray-600 bg-gray-900 px-2 py-1 text-xs text-white disabled:opacity-50"
					/>
					<input
						type="password"
						bind:value={password}
						disabled={authBusy}
						placeholder="Password"
						aria-label="Password"
						class="w-28 rounded border-gray-600 bg-gray-900 px-2 py-1 text-xs text-white disabled:opacity-50"
					/>
					<label class="flex items-center gap-1 text-gray-300">
						<input
							type="checkbox"
							bind:checked={autoLoadStage}
							disabled={authBusy}
							class="rounded border-gray-600"
						/>
						<span>Auto</span>
					</label>
					<button
						type="submit"
						disabled={authBusy}
						class="rounded bg-indigo-600 px-2.5 py-1 font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
					>
						Login
					</button>
					<button
						type="button"
						disabled={authBusy}
						onclick={() => void authenticateAndConnect('register')}
						class="rounded bg-slate-600 px-2.5 py-1 font-medium text-white hover:bg-slate-500 disabled:opacity-50"
					>
						Register
					</button>
				</form>
			{:else}
				{#if status === 'loading_stage'}
					<button
						type="button"
						onclick={confirmStageLoaded}
						class="rounded bg-emerald-600 px-2.5 py-1 font-medium text-white hover:bg-emerald-500"
					>
						Spawn
					</button>
				{/if}
				<button
					type="button"
					onclick={logout}
					class="rounded bg-red-600 px-2.5 py-1 font-medium text-white hover:bg-red-500"
				>
					Logout
				</button>
			{/if}
		</div>
	</div>

	<!-- Lower-right chat overlay -->
	<section
		aria-label="Stage chat"
		class="fixed right-3 bottom-3 flex h-64 w-80 flex-col rounded bg-black/70 p-2 text-xs text-white"
	>
		<div class="flex flex-1 flex-col gap-1 overflow-y-auto pr-1">
			{#if messages.length === 0}
				<p class="m-auto text-gray-400">Login or register, then click the ground to move.</p>
			{:else}
				{#each messages as msg (msg.id)}
					<div class="break-words">
						<span class="text-gray-400">[{msg.timestamp}]</span>
						{#if msg.kind === 'system'}
							<span class="text-gray-300"> {msg.text}</span>
						{:else if msg.kind === 'error'}
							<span class="text-red-400"> {msg.text}</span>
						{:else}
							<span
								class="font-semibold"
								class:text-indigo-300={msg.kind === 'you'}
								class:text-emerald-300={msg.kind === 'other'}
							>
								{msg.sender}:
							</span>
							<span> {msg.text}</span>
						{/if}
					</div>
				{/each}
			{/if}
		</div>

		<form onsubmit={sendChat} class="mt-2 flex gap-1.5">
			<input
				type="text"
				bind:value={messageInput}
				disabled={status !== 'in_stage'}
				placeholder={status === 'in_stage' ? 'Chat...' : 'Not in stage'}
				aria-label="Chat message"
				class="flex-1 rounded border-gray-600 bg-gray-900/90 px-2 py-1 text-xs text-white placeholder-gray-400 disabled:opacity-50"
			/>
			<button
				type="submit"
				disabled={status !== 'in_stage' || messageInput.trim().length === 0}
				class="rounded bg-indigo-600 px-2.5 py-1 font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
			>
				Send
			</button>
		</form>
	</section>
</div>
