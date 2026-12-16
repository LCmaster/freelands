<script lang="ts">
	import ItemIcon from '#lib/components/play/ItemIcon.svelte';
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import PlaqueHeader from '#lib/components/ui/PlaqueHeader.svelte';
	import { clampDropQuantity } from '#lib/game/shop.ts';
	import type { ItemSummarySnapshot } from '#lib/protocol/index.ts';

	interface Props {
		open: boolean;
		title: string;
		prompt: string;
		item: ItemSummarySnapshot | null;
		maxQuantity: number;
		subtitle?: string;
		unitGoldPrice?: number;
		goldSummaryLabel?: string;
		confirmVerb: string;
		confirmVariant?: 'brass' | 'crimson' | 'iron';
		disabled?: boolean;
		onConfirm: (quantity: number) => void;
		onCancel: () => void;
	}

	let {
		open,
		title,
		prompt,
		item,
		maxQuantity,
		subtitle = '',
		unitGoldPrice,
		goldSummaryLabel = 'Total',
		confirmVerb,
		confirmVariant = 'brass',
		disabled = false,
		onConfirm,
		onCancel
	}: Props = $props();

	let quantityInput = $state(1);

	$effect(() => {
		if (open) {
			void item?.definition_id;
			void title;
			quantityInput = 1;
		}
	});

	let maxQty = $derived(Math.max(1, Math.trunc(maxQuantity)));
	let effectiveQuantity = $derived(clampDropQuantity(quantityInput, maxQty));
	let totalGold = $derived(
		unitGoldPrice !== undefined ? unitGoldPrice * effectiveQuantity : undefined
	);

	function handleConfirm() {
		if (disabled || !open || !item) return;
		onConfirm(effectiveQuantity);
	}
</script>

{#if open && item && maxQuantity >= 2}
	<div class="fixed inset-0 z-40 flex items-center justify-center p-4">
		<button
			type="button"
			aria-label={`Cancel ${confirmVerb.toLowerCase()}`}
			onclick={onCancel}
			class="absolute inset-0 bg-black/65"
		></button>
		<div
			role="dialog"
			aria-modal="true"
			aria-label={title}
			class="fl-wood relative z-10 w-full max-w-xs border-2 border-[#7b6240] shadow-[0_20px_50px_rgba(0,0,0,0.92)]"
		>
			<div class="-mt-3.5 mb-1 flex justify-center">
				<PlaqueHeader {title} as="h3" size="sm" />
			</div>

			<div class="p-2.5">
				<LeatherWell class="p-3 text-xs text-[#ece4d3]">
					<div class="flex items-center gap-2.5 border-b border-[#4b3726] pb-2.5">
						<div
							class="flex h-11 w-11 shrink-0 items-center justify-center rounded-xs border border-[#8f6a3c] bg-[#1a120c]"
						>
							<ItemIcon {item} class="h-9 w-9" />
						</div>
						<div class="min-w-0">
							<h4 class="truncate font-display text-sm font-bold text-[#f2c86b] uppercase">
								{item.name}
							</h4>
							{#if subtitle}
								<p class="mt-0.5 text-[11px] text-[#c7b9a0]">{subtitle}</p>
							{/if}
						</div>
					</div>

					<div class="mt-3">
						<label for="stack-quantity-input" class="block text-[11px] font-medium text-[#d8cbb4]">
							{prompt}
						</label>

						<div class="mt-2 flex items-center gap-1.5">
							<button
								type="button"
								aria-label="Decrease quantity"
								disabled={effectiveQuantity <= 1}
								onclick={() => (quantityInput = clampDropQuantity(effectiveQuantity - 1, maxQty))}
								class="h-8 w-8 rounded-xs border border-[#5a422c] bg-[#1a130d] font-bold text-[#f2c86b] hover:border-[#b5873e] disabled:opacity-40"
							>
								−
							</button>
							<input
								id="stack-quantity-input"
								type="number"
								min="1"
								max={maxQty}
								value={effectiveQuantity}
								oninput={(e) => {
									const parsed = Number.parseInt(e.currentTarget.value, 10);
									quantityInput = Number.isNaN(parsed) ? 1 : clampDropQuantity(parsed, maxQty);
								}}
								onkeydown={(e) => {
									if (e.key === 'Enter') {
										e.preventDefault();
										handleConfirm();
									} else if (e.key === 'Escape') {
										e.preventDefault();
										e.stopPropagation();
										onCancel();
									}
								}}
								class="h-8 min-w-0 flex-1 rounded-xs border border-[#6e5237] bg-[#120d09] px-2 text-center font-display text-sm font-semibold text-[#f4dfb4] focus:border-[#e7bd6b] focus:ring-0 focus:outline-none"
							/>
							<button
								type="button"
								aria-label="Increase quantity"
								disabled={effectiveQuantity >= maxQty}
								onclick={() => (quantityInput = clampDropQuantity(effectiveQuantity + 1, maxQty))}
								class="h-8 w-8 rounded-xs border border-[#5a422c] bg-[#1a130d] font-bold text-[#f2c86b] hover:border-[#b5873e] disabled:opacity-40"
							>
								+
							</button>
						</div>

						<input
							type="range"
							aria-label="Quantity slider"
							min="1"
							max={maxQty}
							value={effectiveQuantity}
							oninput={(e) => {
								quantityInput = clampDropQuantity(Number(e.currentTarget.value), maxQty);
							}}
							class="mt-2.5 w-full accent-[#d4ab62]"
						/>

						<div class="mt-2 grid grid-cols-3 gap-1.5 text-[10px]">
							<button
								type="button"
								onclick={() => (quantityInput = 1)}
								class="rounded-xs border border-[#5a422c] bg-[#1a130d] py-1 font-display font-semibold text-[#dcd0ba] uppercase hover:border-[#b5873e] hover:text-[#f4d793]"
							>
								1
							</button>
							<button
								type="button"
								onclick={() => (quantityInput = Math.max(1, Math.floor(maxQty / 2)))}
								class="rounded-xs border border-[#5a422c] bg-[#1a130d] py-1 font-display font-semibold text-[#dcd0ba] uppercase hover:border-[#b5873e] hover:text-[#f4d793]"
							>
								Half
							</button>
							<button
								type="button"
								onclick={() => (quantityInput = maxQty)}
								class="rounded-xs border border-[#5a422c] bg-[#1a130d] py-1 font-display font-semibold text-[#dcd0ba] uppercase hover:border-[#b5873e] hover:text-[#f4d793]"
							>
								All ({maxQty})
							</button>
						</div>

						{#if totalGold !== undefined && unitGoldPrice !== undefined}
							<p class="mt-2.5 text-center font-display text-[11px] font-semibold text-[#f2c86b]">
								{goldSummaryLabel}: {totalGold}g
								<span class="font-sans font-normal text-[#b4a792]">({unitGoldPrice}g each)</span>
							</p>
						{/if}
					</div>

					<div class="mt-3 flex items-center justify-end gap-2 border-t border-[#4b3726] pt-2.5">
						<MetalButton variant="iron" size="sm" onclick={onCancel}>Cancel</MetalButton>
						<MetalButton variant={confirmVariant} size="sm" {disabled} onclick={handleConfirm}>
							{totalGold !== undefined
								? `${confirmVerb} ×${effectiveQuantity} (${totalGold}g)`
								: `${confirmVerb} ×${effectiveQuantity}`}
						</MetalButton>
					</div>
				</LeatherWell>
			</div>
		</div>
	</div>
{/if}
