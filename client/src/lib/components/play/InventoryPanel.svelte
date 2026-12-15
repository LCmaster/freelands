<script lang="ts">
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import OrnamentDivider from '#lib/components/ui/OrnamentDivider.svelte';
	import TimberPanel from '#lib/components/ui/TimberPanel.svelte';
	import {
		formatSlot,
		totalInventoryCount,
		totalInventoryWeight,
		type InventoryEntry,
		type ItemCategory
	} from '#lib/game/shop.ts';

	interface Props {
		open: boolean;
		items: InventoryEntry[];
		onClose: () => void;
	}

	let { open, items, onClose }: Props = $props();

	let selectedCategory = $state<'all' | ItemCategory>('all');

	let filteredItems = $derived(
		selectedCategory === 'all'
			? items
			: items.filter((entry) => entry.item.category === selectedCategory)
	);
	let itemCount = $derived(totalInventoryCount(items));
	let totalWeight = $derived(totalInventoryWeight(items));
</script>

{#if open}
	<aside
		aria-label="Character inventory"
		class="fixed top-16 right-3 z-30 w-80 max-w-[calc(100vw-1.5rem)]"
	>
		<TimberPanel class="p-2.5 shadow-[0_12px_32px_rgba(0,0,0,0.85)]">
			<LeatherWell class="p-3 text-xs text-[#ece4d3]">
				<div class="flex max-h-[calc(100vh-22rem)] flex-col gap-2.5">
					<div class="flex items-center justify-between gap-2">
						<OrnamentDivider label="Inventory" as="h2" />
						<MetalButton variant="iron" size="sm" onclick={onClose}>Close</MetalButton>
					</div>

					<div class="flex gap-1.5" role="tablist" aria-label="Inventory item categories">
						{#each [{ id: 'all', label: 'All' }, { id: 'weapons', label: 'Weapons' }, { id: 'armor', label: 'Armor' }] as tab (tab.id)}
							<button
								type="button"
								role="tab"
								aria-selected={selectedCategory === tab.id}
								onclick={() => (selectedCategory = tab.id as 'all' | ItemCategory)}
								class="flex-1 rounded-xs border px-2 py-1 font-display text-[11px] font-semibold tracking-wider uppercase transition-colors {selectedCategory ===
								tab.id
									? 'border-[#d4ab62] bg-[#6e4d1e]/80 text-[#f4d793]'
									: 'border-[#4c3422] bg-[#1a1410]/80 text-[#b8aa90] hover:border-[#8f6a43] hover:text-[#ece4d3]'}"
							>
								{tab.label}
							</button>
						{/each}
					</div>

					<div class="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto pr-0.5">
						{#if items.length === 0}
							<p
								class="rounded-xs border border-dashed border-[#4c3422] bg-[#14100d]/50 px-3 py-5 text-center text-[#9e9079]"
							>
								Your pack is empty. Visit the Outfitter in Town Square to pick up starter gear.
							</p>
						{:else if filteredItems.length === 0}
							<p
								class="rounded-xs border border-dashed border-[#4c3422] bg-[#14100d]/50 px-3 py-4 text-center text-[#9e9079]"
							>
								No {selectedCategory} in your pack.
							</p>
						{:else}
							{#each filteredItems as entry (entry.item.id)}
								<div class="rounded-xs border border-[#4c3422] bg-[#17120e]/85 p-2.5 shadow-inner">
									<div class="flex items-start justify-between gap-2">
										<div class="font-display text-xs font-semibold text-[#f4d793]">
											{entry.item.name}
										</div>
										<span
											class="shrink-0 rounded-xs border border-[#b88b42]/70 bg-[#5c3e14]/70 px-1.5 py-0.5 text-[10px] font-bold text-[#f4d793]"
										>
											×{entry.quantity}
										</span>
									</div>
									<div
										class="mt-0.5 flex flex-wrap items-center gap-1.5 text-[10px] text-[#b8aa90]"
									>
										<span
											class="rounded-xs border border-[#565b64]/70 bg-[#1e2228]/80 px-1.5 py-0.5 uppercase"
										>
											{formatSlot(entry.item.slot)}
										</span>
										<span>{(entry.item.weight * entry.quantity).toFixed(1)} lb</span>
									</div>
									<p class="mt-1.5 text-[11px] leading-snug text-[#c5b9a3]">
										{entry.item.description}
									</p>
								</div>
							{/each}
						{/if}
					</div>

					<div
						class="flex items-center justify-between border-t border-[#4c3422] pt-2 text-[11px] text-[#b8aa90]"
					>
						<span>{itemCount} {itemCount === 1 ? 'item' : 'items'}</span>
						<span>Total weight: {totalWeight.toFixed(1)} lb</span>
					</div>
				</div>
			</LeatherWell>
		</TimberPanel>
	</aside>
{/if}
