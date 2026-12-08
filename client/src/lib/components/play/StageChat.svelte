<script lang="ts">
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import TimberPanel from '#lib/components/ui/TimberPanel.svelte';

	export interface StageChatMessage {
		id: number;
		sender: string;
		kind: 'you' | 'other' | 'system' | 'error';
		text: string;
		timestamp: string;
	}

	interface Props {
		messages: StageChatMessage[];
		disabled: boolean;
		onSend: (text: string) => void;
	}

	let { messages, disabled, onSend }: Props = $props();
	let messageInput = $state('');

	function handleSubmit(event: SubmitEvent) {
		event.preventDefault();
		const trimmed = messageInput.trim();
		if (!trimmed || disabled) return;
		onSend(trimmed);
		messageInput = '';
	}
</script>

<section aria-label="Stage chat" class="fixed right-3 bottom-3 z-20 w-80 sm:w-88">
	<TimberPanel class="p-2.5">
		<LeatherWell class="flex h-60 flex-col p-2.5 text-xs">
			<div class="flex flex-1 flex-col gap-1 overflow-y-auto pr-1">
				{#if messages.length === 0}
					<p class="m-auto text-center text-[#9e9079]">
						Click the ground to move, or click objects to interact.
					</p>
				{:else}
					{#each messages as msg (msg.id)}
						<div class="break-words">
							<span class="text-[#7d7261]">[{msg.timestamp}]</span>
							{#if msg.kind === 'system'}
								<span class="text-[#c5b9a3]"> {msg.text}</span>
							{:else if msg.kind === 'error'}
								<span class="text-red-400"> {msg.text}</span>
							{:else}
								<span
									class="font-semibold"
									class:text-[#ebd093]={msg.kind === 'you'}
									class:text-emerald-300={msg.kind === 'other'}
								>
									{msg.sender}:
								</span>
								<span class="text-[#ece4d3]"> {msg.text}</span>
							{/if}
						</div>
					{/each}
				{/if}
			</div>

			<form onsubmit={handleSubmit} class="mt-2 flex gap-1.5">
				<input
					type="text"
					bind:value={messageInput}
					{disabled}
					placeholder={disabled ? 'Connecting to stage...' : 'Speak in area...'}
					aria-label="Chat message"
					class="fl-input flex-1 rounded-sm px-2.5 py-1 text-xs disabled:opacity-50"
				/>
				<MetalButton
					variant="brass"
					size="sm"
					type="submit"
					disabled={disabled || messageInput.trim().length === 0}
				>
					Send
				</MetalButton>
			</form>
		</LeatherWell>
	</TimberPanel>
</section>
