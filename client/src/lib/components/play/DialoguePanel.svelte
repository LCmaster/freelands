<script lang="ts">
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import OrnamentDivider from '#lib/components/ui/OrnamentDivider.svelte';
	import TimberPanel from '#lib/components/ui/TimberPanel.svelte';
	import type { DialogueResponseOptionSnapshot } from '#lib/protocol/index.ts';

	interface Props {
		open: boolean;
		npcName: string;
		text: string;
		responses: DialogueResponseOptionSnapshot[];
		isTerminal: boolean;
		disabled?: boolean;
		onChoose: (responseId: string) => void;
		onClose: () => void;
	}

	let {
		open,
		npcName,
		text,
		responses,
		isTerminal,
		disabled = false,
		onChoose,
		onClose
	}: Props = $props();

	let showTerminalClose = $derived(isTerminal || responses.length === 0);
</script>

{#if open}
	<aside aria-label="NPC dialogue" class="fixed top-16 left-3 z-30 w-96 max-w-[calc(100vw-1.5rem)]">
		<TimberPanel class="p-2.5 shadow-[0_12px_32px_rgba(0,0,0,0.85)]">
			<LeatherWell class="p-3 text-xs text-[#ece4d3]">
				<div class="flex max-h-[calc(100vh-8rem)] flex-col gap-3">
					<div class="flex items-center justify-between gap-2">
						<OrnamentDivider label={npcName || 'NPC'} as="h2" />
						<MetalButton variant="iron" size="sm" onclick={onClose}>Close</MetalButton>
					</div>

					<p
						class="rounded-xs border border-[#4c3422] bg-[#14100d]/75 px-3 py-2.5 text-[12px] leading-relaxed text-[#ede4d2]"
					>
						{text}
					</p>

					{#if showTerminalClose}
						<div class="flex justify-end">
							<MetalButton variant="brass" size="sm" onclick={onClose}>Close</MetalButton>
						</div>
					{:else}
						<div class="flex flex-col gap-1.5" role="group" aria-label="Dialogue responses">
							{#each responses as option (option.id)}
								<button
									type="button"
									{disabled}
									onclick={() => onChoose(option.id)}
									class="w-full rounded-xs border border-[#6e4d1e]/80 bg-[#1f1711]/90 px-3 py-2 text-left text-[12px] leading-snug text-[#f4dfb4] transition-colors hover:border-[#d4ab62] hover:bg-[#3a2813]/90 focus-visible:ring-2 focus-visible:ring-[#f1c76e] focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
								>
									{option.text}
								</button>
							{/each}
						</div>
					{/if}
				</div>
			</LeatherWell>
		</TimberPanel>
	</aside>
{/if}
