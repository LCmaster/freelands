<script lang="ts">
	import { onDestroy } from 'svelte';
	import { PUBLIC_WS_URL } from '$app/env/public';

	type ConnectionStatus = 'disconnected' | 'connecting' | 'connected' | 'error';

	interface ChatMessage {
		id: number;
		sender: 'you' | 'server' | 'system';
		text: string;
		timestamp: string;
	}

	let wsUrl = $state(PUBLIC_WS_URL);
	let status = $state<ConnectionStatus>('disconnected');
	let messageInput = $state('');
	let messages = $state<ChatMessage[]>([]);
	let socket: WebSocket | null = null;
	let nextId = 1;

	function formatTime(): string {
		return new Date().toLocaleTimeString();
	}

	function addMessage(sender: ChatMessage['sender'], text: string) {
		messages.push({
			id: nextId++,
			sender,
			text,
			timestamp: formatTime()
		});
	}

	function connect() {
		if (
			socket &&
			(socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING)
		) {
			return;
		}

		status = 'connecting';
		addMessage('system', `Connecting to ${wsUrl}...`);

		try {
			const ws = new WebSocket(wsUrl);
			socket = ws;

			ws.addEventListener('open', () => {
				if (socket !== ws) return;
				status = 'connected';
				addMessage('system', 'Connected to WebSocket server');
			});

			ws.addEventListener('message', (event) => {
				if (socket !== ws) return;
				const text = typeof event.data === 'string' ? event.data : String(event.data);
				addMessage('server', text);
			});

			ws.addEventListener('error', () => {
				if (socket !== ws) return;
				status = 'error';
				addMessage('system', 'WebSocket error occurred');
			});

			ws.addEventListener('close', (event) => {
				if (socket !== ws) return;
				socket = null;
				if (status !== 'error') {
					status = 'disconnected';
				}
				const reason = event.reason ? ` (${event.reason})` : '';
				addMessage('system', `Disconnected [code: ${event.code}]${reason}`);
			});
		} catch (err) {
			status = 'error';
			const message = err instanceof Error ? err.message : String(err);
			addMessage('system', `Failed to connect: ${message}`);
			socket = null;
		}
	}

	function disconnect() {
		if (!socket) return;
		socket.close(1000, 'Client disconnected');
	}

	function sendMessage(event: SubmitEvent) {
		event.preventDefault();
		const trimmed = messageInput.trim();
		if (!trimmed || !socket || socket.readyState !== WebSocket.OPEN) {
			return;
		}

		socket.send(trimmed);
		addMessage('you', trimmed);
		messageInput = '';
	}

	function clearMessages() {
		messages = [];
	}

	onDestroy(() => {
		if (socket) {
			socket.close(1000, 'Page destroyed');
			socket = null;
		}
	});
</script>

<main class="mx-auto flex min-h-screen max-w-2xl flex-col gap-4 p-6">
	<header class="flex items-center justify-between border-b border-gray-200 pb-4">
		<div>
			<h1 class="text-2xl font-bold text-gray-900">Freelands WebSocket Chat Test</h1>
			<p class="text-sm text-gray-600">Test connecting and sending messages to the Go server</p>
		</div>
		<span
			class="rounded-full px-3 py-1 text-xs font-semibold uppercase"
			class:bg-green-100={status === 'connected'}
			class:text-green-800={status === 'connected'}
			class:bg-yellow-100={status === 'connecting'}
			class:text-yellow-800={status === 'connecting'}
			class:bg-red-100={status === 'error'}
			class:text-red-800={status === 'error'}
			class:bg-gray-100={status === 'disconnected'}
			class:text-gray-700={status === 'disconnected'}
		>
			{status}
		</span>
	</header>

	<section class="flex flex-wrap items-end gap-2">
		<label class="flex flex-1 flex-col gap-1 text-sm font-medium text-gray-700">
			<span>WebSocket URL</span>
			<input
				type="url"
				bind:value={wsUrl}
				disabled={status === 'connected' || status === 'connecting'}
				placeholder="ws://localhost:4321/ws"
				class="rounded-md border-gray-300 text-sm shadow-sm focus:border-indigo-500 focus:ring-indigo-500 disabled:bg-gray-100"
			/>
		</label>

		{#if status === 'connected' || status === 'connecting'}
			<button
				type="button"
				onclick={disconnect}
				class="rounded-md bg-red-600 px-4 py-2 text-sm font-medium text-white hover:bg-red-700"
			>
				Disconnect
			</button>
		{:else}
			<button
				type="button"
				onclick={connect}
				class="rounded-md bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-700"
			>
				Connect
			</button>
		{/if}

		<button
			type="button"
			onclick={clearMessages}
			class="rounded-md border border-gray-300 bg-white px-3 py-2 text-sm font-medium text-gray-700 hover:bg-gray-50"
		>
			Clear
		</button>
	</section>

	<section
		aria-label="Chat messages"
		class="flex h-96 flex-col gap-2 overflow-y-auto rounded-lg border border-gray-200 bg-gray-50 p-4"
	>
		{#if messages.length === 0}
			<p class="m-auto text-sm text-gray-400">
				No messages yet. Click Connect to open a WebSocket connection.
			</p>
		{:else}
			{#each messages as msg (msg.id)}
				<div
					class="rounded-md px-3 py-2 text-sm"
					class:self-end={msg.sender === 'you'}
					class:bg-indigo-600={msg.sender === 'you'}
					class:text-white={msg.sender === 'you'}
					class:self-start={msg.sender === 'server'}
					class:bg-white={msg.sender === 'server'}
					class:border={msg.sender === 'server'}
					class:border-gray-200={msg.sender === 'server'}
					class:text-gray-900={msg.sender === 'server'}
					class:self-center={msg.sender === 'system'}
					class:bg-gray-200={msg.sender === 'system'}
					class:text-gray-700={msg.sender === 'system'}
					class:text-xs={msg.sender === 'system'}
				>
					<div class="flex items-baseline gap-2">
						<span class="font-semibold capitalize">{msg.sender}</span>
						<span class="text-[11px] opacity-70">{msg.timestamp}</span>
					</div>
					<p class="mt-0.5 break-words">{msg.text}</p>
				</div>
			{/each}
		{/if}
	</section>

	<form onsubmit={sendMessage} class="flex gap-2">
		<input
			type="text"
			bind:value={messageInput}
			disabled={status !== 'connected'}
			placeholder={status === 'connected'
				? 'Type a message to send...'
				: 'Connect to send messages'}
			aria-label="Chat message"
			class="flex-1 rounded-md border-gray-300 text-sm shadow-sm focus:border-indigo-500 focus:ring-indigo-500 disabled:bg-gray-100"
		/>
		<button
			type="submit"
			disabled={status !== 'connected' || messageInput.trim().length === 0}
			class="rounded-md bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-700 disabled:cursor-not-allowed disabled:opacity-50"
		>
			Send
		</button>
	</form>
</main>
