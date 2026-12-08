<script lang="ts">
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import TimberPanel from '#lib/components/ui/TimberPanel.svelte';

	interface Props {
		mode: 'connecting' | 'loading_stage' | 'disconnected' | 'error';
		stageName: string;
		reason: string;
		onReconnect: () => void;
		onReturnToLobby: () => void;
	}

	let { mode, stageName, reason, onReconnect, onReturnToLobby }: Props = $props();

	const plaqueTitle = $derived(
		mode === 'connecting' || mode === 'loading_stage' ? 'Entering Frontier' : 'Connection Closed'
	);
</script>

<div
	role="dialog"
	aria-modal="true"
	aria-label="World connection status"
	class="fixed inset-0 z-30 flex items-center justify-center bg-black/75 px-4 backdrop-blur-sm"
>
	<TimberPanel title={plaqueTitle} class="w-full max-w-md p-5 pt-7">
		<LeatherWell class="text-center">
			{#if mode === 'connecting' || mode === 'loading_stage'}
				<div
					aria-hidden="true"
					class="mx-auto mb-4 h-8 w-8 animate-spin rounded-full border-2 border-[#d4ab62] border-t-transparent"
				></div>
				<h2 class="font-display text-xl font-semibold text-[#ecd091]">
					{#if mode === 'loading_stage' && stageName}
						Loading {stageName}...
					{:else}
						Connecting to Freelands...
					{/if}
				</h2>
				<p class="mt-2 text-sm text-[#b9ab94]">
					{#if mode === 'loading_stage'}
						Preparing stage entities and world synchronization.
					{:else}
						Authenticating your WebSocket session.
					{/if}
				</p>
				<div class="mt-5 flex justify-center">
					<MetalButton variant="iron" size="sm" onclick={onReturnToLobby}>
						Cancel &amp; Return to Lobby
					</MetalButton>
				</div>
			{:else}
				<h2 class="font-display text-xl font-semibold text-[#ecd091]">Disconnected from World</h2>
				<p class="mt-2 text-sm text-[#cbbda4]">
					{reason || 'The connection to the game server was closed.'}
				</p>
				<div class="mt-6 flex flex-wrap justify-center gap-3">
					<MetalButton variant="brass" onclick={onReconnect}>Reconnect</MetalButton>
					<MetalButton variant="iron" onclick={onReturnToLobby}>Return to Lobby</MetalButton>
				</div>
			{/if}
		</LeatherWell>
	</TimberPanel>
</div>
