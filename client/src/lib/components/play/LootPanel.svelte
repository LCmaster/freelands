<script lang="ts">
	import QuantityModal from '#lib/components/play/QuantityModal.svelte';
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import OrnamentDivider from '#lib/components/ui/OrnamentDivider.svelte';
	import TimberPanel from '#lib/components/ui/TimberPanel.svelte';
	import { formatSlot, formatWeightGrams, itemIcon } from '#lib/game/shop.ts';
	import type { InventorySlotSnapshot } from '#lib/protocol/index.ts';

	interface Props {
		open: boolean;
		containerName: string;
		items: InventorySlotSnapshot[];
		disabled?: boolean;
		onTake: (slot: number, quantity: number) => void;
		onClose: () => void;
	}

	let { open, containerName, items, disabled = false, onTake, onClose }: Props = $props();

	let pendingTakeSlot = $state<number | null>(null);

	let activeTakeEntry = $derived.by(() => {
		if (pendingTakeSlot === null) return null;
		return (
			items.find((entry) => entry.slot === pendingTakeSlot && entry.item.quantity >= 2) ?? null
		);
	});

	$effect(() => {
		if (!open) {
			pendingTakeSlot = null;
		}
	});

	function requestTake(entry: InventorySlotSnapshot) {
		if (disabled) return;
		if (entry.item.quantity <= 1) {
			onTake(entry.slot, 1);
			return;
		}
		pendingTakeSlot = entry.slot;
	}

	function handleClose() {
		pendingTakeSlot = null;
		onClose();
	}
</script>

{#if open}
	<aside
		aria-label="Loot container"
		class="fixed top-16 left-3 z-30 w-80 max-w-[calc(100vw-1.5rem)]"
	>
		<TimberPanel class="p-2.5 shadow-[0_12px_32px_rgba(0,0,0,0.85)]">
			<LeatherWell class="p-3 text-xs text-[#ece4d3]">
				<div class="flex max-h-[calc(100vh-14rem)] flex-col gap-2.5">
					<div class="flex items-center justify-between gap-2">
						<OrnamentDivider label={containerName || 'Loot'} as="h2" />
						<MetalButton variant="iron" size="sm" onclick={handleClose}>Close</MetalButton>
					</div>

					<div class="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto pr-0.5">
						{#if items.length === 0}
							<p
								class="rounded-xs border border-dashed border-[#4c3422] bg-[#14100d]/50 px-3 py-4 text-center text-[#9e9079]"
							>
								Empty.
							</p>
						{:else}
							{#each items as entry (`${entry.slot}-${entry.item.definition_id}`)}
								<div
									class="flex items-center justify-between gap-2 rounded-xs border border-[#4c3422] bg-[#17120e]/85 p-2 shadow-inner"
								>
									<div class="min-w-0">
										<div
											class="flex items-center gap-1.5 font-display text-xs font-semibold text-[#f4d793]"
										>
											<span>{itemIcon(entry.item)}</span>
											<span class="truncate">{entry.item.name}</span>
											{#if entry.item.quantity > 1}
												<span class="text-[10px] text-[#e0c179]">×{entry.item.quantity}</span>
											{/if}
										</div>
										<div class="mt-0.5 flex flex-wrap gap-1.5 text-[10px] text-[#b8aa90]">
											<span>{formatSlot(entry.item.slot, entry.item.type)}</span>
											<span>{formatWeightGrams(entry.item.weight * entry.item.quantity)}</span>
										</div>
									</div>
									<MetalButton
										variant="brass"
										size="sm"
										{disabled}
										onclick={() => requestTake(entry)}
									>
										Take
									</MetalButton>
								</div>
							{/each}
						{/if}
					</div>
				</div>
			</LeatherWell>
		</TimberPanel>
	</aside>

	<QuantityModal
		open={Boolean(activeTakeEntry)}
		title="TAKE ITEMS"
		prompt="How many would you like to take?"
		item={activeTakeEntry?.item ?? null}
		maxQuantity={activeTakeEntry?.item.quantity ?? 1}
		subtitle={activeTakeEntry ? `In bag: ×${activeTakeEntry.item.quantity}` : ''}
		confirmVerb="Take"
		confirmVariant="brass"
		{disabled}
		onConfirm={(quantity) => {
			if (!activeTakeEntry) return;
			onTake(activeTakeEntry.slot, quantity);
			pendingTakeSlot = null;
		}}
		onCancel={() => (pendingTakeSlot = null)}
	/>
{/if}
