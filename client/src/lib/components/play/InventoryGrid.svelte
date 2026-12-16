<script lang="ts">
	import ItemIcon from '#lib/components/play/ItemIcon.svelte';
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import {
		buildInventoryGrid,
		formatWeightGrams,
		totalInventoryWeightGrams
	} from '#lib/game/shop.ts';
	import type { InventorySlotSnapshot } from '#lib/protocol/index.ts';

	interface Props {
		gold: number;
		capacity: number;
		slots: InventorySlotSnapshot[];
		selectedSlot: number | null;
		onSelectSlot: (slot: number) => void;
		onDoubleClickSlot: (entry: InventorySlotSnapshot) => void;
		onContextMenuSlot: (event: MouseEvent, entry: InventorySlotSnapshot) => void;
		onClose: () => void;
	}

	let {
		gold,
		capacity,
		slots,
		selectedSlot,
		onSelectSlot,
		onDoubleClickSlot,
		onContextMenuSlot,
		onClose
	}: Props = $props();

	let gridCells = $derived(buildInventoryGrid(capacity, slots));
	let totalWeightGrams = $derived(totalInventoryWeightGrams(slots));
</script>

<section aria-label="Inventory grid" class="flex flex-col">
	<header class="fl-iron flex items-center justify-between border-x-0 border-t-0 px-3 py-1.5">
		<span class="h-1.5 w-1.5 rotate-45 bg-[#b8924c]"></span>
		<h3 class="fl-gold-text font-display text-[11px] font-bold tracking-[0.12em] uppercase">
			INVENTORY ({capacity} SLOTS)
		</h3>
		<span
			class="rounded-xs border border-[#b88b42]/70 bg-[#5c3e14]/75 px-2 py-0.5 font-display text-[10px] font-semibold text-[#f4d793]"
		>
			{gold}g
		</span>
	</header>

	<div class="flex flex-1 flex-col justify-between p-2.5">
		<!-- 5x4 Stitched Leather Grid -->
		<LeatherWell class="p-2.5">
			<div class="grid grid-cols-5 gap-2">
				{#each gridCells as cell (cell.index)}
					{@const entry = cell.entry}
					{@const selected = entry ? selectedSlot === entry.slot : false}
					<div class="flex flex-col items-center">
						{#if entry}
							<button
								type="button"
								onclick={() => onSelectSlot(entry.slot)}
								ondblclick={() => onDoubleClickSlot(entry)}
								oncontextmenu={(e) => onContextMenuSlot(e, entry)}
								title={entry.item.name}
								class="group relative flex aspect-square w-full items-center justify-center rounded-xs border transition-all focus:outline-none {selected
									? 'border-[#f0c76e] bg-[#312316] shadow-[0_0_14px_rgba(240,199,110,0.45)] ring-1 ring-[#f4d793]/75'
									: 'border-[#5a422c] bg-[#1a130d]/95 hover:border-[#b5873e]'}"
							>
								<div
									class="flex h-[calc(100%-6px)] w-[calc(100%-6px)] items-center justify-center rounded-[1px] border border-dashed {selected
										? 'border-[#e6be6a]/70'
										: 'border-[#6d5137]/50'}"
								>
									<ItemIcon item={entry.item} class="h-10 w-10 sm:h-11 sm:w-11" />
								</div>

								{#if entry.item.max_stack > 1 || entry.item.quantity > 1}
									<span
										class="absolute right-1 bottom-1 rounded-xs border border-[#56442c] bg-[#0e0b08]/95 px-1 py-[1px] text-[10px] leading-none font-bold text-[#f4dfb4] shadow"
									>
										×{entry.item.quantity}
									</span>
								{/if}
							</button>
							<span
								class="mt-1 line-clamp-2 min-h-[24px] text-center text-[10px] leading-tight {selected
									? 'font-medium text-[#f4d793]'
									: 'text-[#dcd0ba]'}"
							>
								{entry.item.name}
							</span>
						{:else}
							<div
								aria-label={`Empty inventory slot ${cell.index + 1}`}
								class="flex aspect-square w-full items-center justify-center rounded-xs border border-[#443121] bg-[#150f0b]/90 shadow-inner"
							>
								<div
									class="h-[calc(100%-6px)] w-[calc(100%-6px)] rounded-[1px] border border-dashed border-[#5c442e]/40"
								></div>
							</div>
							<span class="mt-1 min-h-[24px]"></span>
						{/if}
					</div>
				{/each}
			</div>
		</LeatherWell>

		<!-- Inventory Footer -->
		<div
			class="mt-2.5 flex items-center justify-between gap-2 rounded-xs border border-[#4c3422] bg-[#140f0b]/90 px-3 py-2"
		>
			<div class="flex flex-wrap items-center gap-2 text-[11px]">
				<span class="font-display font-semibold tracking-wider text-[#d4ab62] uppercase">
					CAPACITY: {slots.length} / {capacity} SLOTS
				</span>
				<span class="text-[#9e9079]">• {formatWeightGrams(totalWeightGrams)}</span>
			</div>
			<MetalButton variant="crimson" size="sm" onclick={onClose}>Close</MetalButton>
		</div>
	</div>
</section>
