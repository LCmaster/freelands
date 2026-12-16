<script lang="ts">
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import OrnamentDivider from '#lib/components/ui/OrnamentDivider.svelte';
	import TimberPanel from '#lib/components/ui/TimberPanel.svelte';
	import {
		EQUIPMENT_SLOT_ORDER,
		formatSlot,
		formatWeightGrams,
		itemIcon,
		sellUnitPrice,
		totalEquippedMitigation,
		totalInventoryCount,
		totalInventoryWeightGrams,
		type ItemCategoryFilter
	} from '#lib/game/shop.ts';
	import type { InventorySlotSnapshot, ItemSummarySnapshot } from '#lib/protocol/index.ts';

	interface Props {
		open: boolean;
		gold: number;
		capacity: number;
		slots: InventorySlotSnapshot[];
		equipment: Record<string, ItemSummarySnapshot>;
		merchantOpen?: boolean;
		onEquip: (slot: number) => void;
		onUnequip: (slot: string) => void;
		onSell?: (slot: number, quantity: number) => void;
		onClose: () => void;
	}

	let {
		open,
		gold,
		capacity,
		slots,
		equipment,
		merchantOpen = false,
		onEquip,
		onUnequip,
		onSell,
		onClose
	}: Props = $props();

	let selectedCategory = $state<ItemCategoryFilter>('all');

	let filteredSlots = $derived(
		selectedCategory === 'all'
			? slots
			: slots.filter((entry) => entry.item.category === selectedCategory)
	);
	let equippedEntries = $derived(
		EQUIPMENT_SLOT_ORDER.filter((slotKey) => Boolean(equipment[slotKey])).map((slotKey) => ({
			slotKey,
			item: equipment[slotKey]
		}))
	);
	let itemCount = $derived(totalInventoryCount(slots));
	let totalWeightGrams = $derived(totalInventoryWeightGrams(slots));
	let totalMitigation = $derived(totalEquippedMitigation(equipment));
</script>

{#if open}
	<aside
		aria-label="Character inventory"
		class="fixed top-16 right-3 z-30 w-88 max-w-[calc(100vw-1.5rem)]"
	>
		<TimberPanel class="p-2.5 shadow-[0_12px_32px_rgba(0,0,0,0.85)]">
			<LeatherWell class="p-3 text-xs text-[#ece4d3]">
				<div class="flex max-h-[calc(100vh-14rem)] flex-col gap-2.5">
					<div class="flex items-center justify-between gap-2">
						<OrnamentDivider label="Inventory" as="h2" />
						<div class="flex items-center gap-2">
							<span
								class="rounded-xs border border-[#b88b42]/70 bg-[#5c3e14]/70 px-2 py-0.5 font-display text-[11px] font-semibold text-[#f4d793]"
							>
								{gold}g
							</span>
							<MetalButton variant="iron" size="sm" onclick={onClose}>Close</MetalButton>
						</div>
					</div>

					<!-- Equipped gear -->
					<div class="rounded-xs border border-[#4c3422] bg-[#14100d]/70 p-2">
						<div
							class="mb-1.5 flex items-center justify-between text-[10px] tracking-wider text-[#b8aa90] uppercase"
						>
							<span class="font-display font-semibold text-[#d4ab62]">Equipped</span>
							<span>Armor: {totalMitigation}</span>
						</div>
						{#if equippedEntries.length === 0}
							<p class="text-[11px] text-[#8d7f68]">Unarmed — equip gear from your pack below.</p>
						{:else}
							<div class="flex flex-col gap-1.5">
								{#each equippedEntries as eq (eq.slotKey)}
									<div
										class="flex items-center justify-between gap-2 rounded-xs border border-[#3e2b1d] bg-[#1a1410]/90 px-2 py-1"
									>
										<div class="min-w-0">
											<div class="flex items-center gap-1.5">
												<span>{itemIcon(eq.item)}</span>
												<span
													class="truncate font-display text-[11px] font-semibold text-[#f4d793]"
												>
													{eq.item.name}
												</span>
											</div>
											<div class="flex flex-wrap gap-1.5 text-[10px] text-[#b8aa90]">
												<span>{formatSlot(eq.slotKey)}</span>
												{#if eq.item.base_damage}
													<span class="text-amber-300">DMG {eq.item.base_damage}</span>
												{/if}
												{#if eq.item.mitigation}
													<span class="text-sky-300">ARM +{eq.item.mitigation}</span>
												{/if}
											</div>
										</div>
										<MetalButton variant="iron" size="sm" onclick={() => onUnequip(eq.slotKey)}>
											Unequip
										</MetalButton>
									</div>
								{/each}
							</div>
						{/if}
					</div>

					<div class="flex gap-1" role="tablist" aria-label="Inventory item categories">
						{#each [{ id: 'all', label: 'All' }, { id: 'weapons', label: 'Weapons' }, { id: 'armor', label: 'Armor' }, { id: 'materials', label: 'Materials' }] as tab (tab.id)}
							<button
								type="button"
								role="tab"
								aria-selected={selectedCategory === tab.id}
								onclick={() => (selectedCategory = tab.id as ItemCategoryFilter)}
								class="flex-1 rounded-xs border px-1.5 py-1 font-display text-[10px] font-semibold tracking-wider uppercase transition-colors {selectedCategory ===
								tab.id
									? 'border-[#d4ab62] bg-[#6e4d1e]/80 text-[#f4d793]'
									: 'border-[#4c3422] bg-[#1a1410]/80 text-[#b8aa90] hover:border-[#8f6a43] hover:text-[#ece4d3]'}"
							>
								{tab.label}
							</button>
						{/each}
					</div>

					<div class="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto pr-0.5">
						{#if slots.length === 0}
							<p
								class="rounded-xs border border-dashed border-[#4c3422] bg-[#14100d]/50 px-3 py-5 text-center text-[#9e9079]"
							>
								Your pack is empty. Defeat creatures, search containers, or visit the Outfitter.
							</p>
						{:else if filteredSlots.length === 0}
							<p
								class="rounded-xs border border-dashed border-[#4c3422] bg-[#14100d]/50 px-3 py-4 text-center text-[#9e9079]"
							>
								No {selectedCategory} in your pack.
							</p>
						{:else}
							{#each filteredSlots as entry (entry.slot)}
								<div class="rounded-xs border border-[#4c3422] bg-[#17120e]/85 p-2.5 shadow-inner">
									<div class="flex items-start justify-between gap-2">
										<div class="min-w-0">
											<div
												class="flex items-center gap-1.5 font-display text-xs font-semibold text-[#f4d793]"
											>
												<span>{itemIcon(entry.item)}</span>
												<span class="truncate">{entry.item.name}</span>
											</div>
											<div
												class="mt-0.5 flex flex-wrap items-center gap-1.5 text-[10px] text-[#b8aa90]"
											>
												<span
													class="rounded-xs border border-[#565b64]/70 bg-[#1e2228]/80 px-1.5 py-0.5 uppercase"
												>
													{formatSlot(entry.item.slot, entry.item.type)}
												</span>
												<span>{formatWeightGrams(entry.item.weight * entry.item.quantity)}</span>
												{#if entry.item.base_damage}
													<span class="text-amber-300">DMG {entry.item.base_damage}</span>
												{/if}
												{#if entry.item.mitigation}
													<span class="text-sky-300">ARM +{entry.item.mitigation}</span>
												{/if}
											</div>
										</div>
										<div class="flex shrink-0 items-center gap-1.5">
											{#if entry.item.max_stack > 1}
												<span
													class="rounded-xs border border-[#b88b42]/70 bg-[#5c3e14]/70 px-1.5 py-0.5 text-[10px] font-bold text-[#f4d793]"
												>
													×{entry.item.quantity}
												</span>
											{:else if entry.item.instance_id}
												<span
													title={`Instance ${entry.item.instance_id}`}
													class="rounded-xs border border-[#4c3422] bg-[#14100d]/80 px-1 py-0.5 font-mono text-[9px] text-[#9e9079]"
												>
													#{entry.item.instance_id.slice(0, 6)}
												</span>
											{/if}
										</div>
									</div>
									{#if entry.item.description}
										<p class="mt-1.5 text-[11px] leading-snug text-[#c5b9a3]">
											{entry.item.description}
										</p>
									{/if}
									{#if entry.item.type === 'equipment' || (merchantOpen && onSell && entry.item.type !== 'currency')}
										<div class="mt-2 flex items-center justify-end gap-1.5">
											{#if entry.item.type === 'equipment'}
												<MetalButton variant="brass" size="sm" onclick={() => onEquip(entry.slot)}>
													Equip
												</MetalButton>
											{/if}
											{#if merchantOpen && onSell && entry.item.type !== 'currency'}
												<MetalButton
													variant="iron"
													size="sm"
													onclick={() => onSell(entry.slot, entry.item.quantity)}
												>
													Sell ({sellUnitPrice(entry.item) * entry.item.quantity}g)
												</MetalButton>
											{/if}
										</div>
									{/if}
								</div>
							{/each}
						{/if}
					</div>

					<div
						class="flex items-center justify-between border-t border-[#4c3422] pt-2 text-[11px] text-[#b8aa90]"
					>
						<span
							>Slots: {slots.length}/{capacity} ({itemCount}
							{itemCount === 1 ? 'item' : 'items'})</span
						>
						<span>{formatWeightGrams(totalWeightGrams)}</span>
					</div>
				</div>
			</LeatherWell>
		</TimberPanel>
	</aside>
{/if}
