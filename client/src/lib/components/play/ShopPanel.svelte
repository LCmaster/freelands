<script lang="ts">
	import QuantityModal from '#lib/components/play/QuantityModal.svelte';
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import OrnamentDivider from '#lib/components/ui/OrnamentDivider.svelte';
	import TimberPanel from '#lib/components/ui/TimberPanel.svelte';
	import {
		formatCooldownMs,
		formatPrice,
		formatSlot,
		formatWeightGrams,
		itemIcon,
		maxBuyableQuantity,
		type ItemCategoryFilter
	} from '#lib/game/shop.ts';
	import type { MerchantOfferSnapshot } from '#lib/protocol/index.ts';

	interface Props {
		open: boolean;
		merchantName: string;
		greeting: string;
		gold: number;
		offers: MerchantOfferSnapshot[];
		disabled?: boolean;
		onBuy: (offer: MerchantOfferSnapshot, quantity: number) => void;
		onClose: () => void;
	}

	let {
		open,
		merchantName,
		greeting,
		gold,
		offers,
		disabled = false,
		onBuy,
		onClose
	}: Props = $props();

	const CATEGORY_TABS: ReadonlyArray<{ id: ItemCategoryFilter; label: string }> = [
		{ id: 'all', label: 'All' },
		{ id: 'weapons', label: 'Weapons' },
		{ id: 'armor', label: 'Armor' },
		{ id: 'consumables', label: 'Consumables' },
		{ id: 'materials', label: 'Materials' }
	];

	let selectedCategory = $state<ItemCategoryFilter>('all');
	let pendingBuyDefId = $state<string | null>(null);

	let activeBuyOffer = $derived.by(() => {
		if (!pendingBuyDefId) return null;
		const offer = offers.find((entry) => entry.item.definition_id === pendingBuyDefId) ?? null;
		if (!offer || maxBuyableQuantity(offer, gold) < 2) return null;
		return offer;
	});
	let activeMaxBuy = $derived(activeBuyOffer ? maxBuyableQuantity(activeBuyOffer, gold) : 1);

	$effect(() => {
		if (!open) {
			pendingBuyDefId = null;
		}
	});

	function requestBuy(offer: MerchantOfferSnapshot) {
		if (disabled) return;
		const maxQty = maxBuyableQuantity(offer, gold);
		if (maxQty <= 0) return;
		if (maxQty === 1) {
			onBuy(offer, 1);
			return;
		}
		pendingBuyDefId = offer.item.definition_id;
	}

	function handleClose() {
		pendingBuyDefId = null;
		onClose();
	}

	let visibleTabs = $derived.by(() => {
		const present = new Set(offers.map((offer) => offer.item.category).filter(Boolean));
		return CATEGORY_TABS.filter((tab) => tab.id === 'all' || present.has(tab.id));
	});

	$effect(() => {
		if (!visibleTabs.some((tab) => tab.id === selectedCategory)) {
			selectedCategory = 'all';
		}
	});

	let filteredOffers = $derived(
		selectedCategory === 'all'
			? offers
			: offers.filter((offer) => offer.item.category === selectedCategory)
	);
</script>

{#if open}
	<aside
		aria-label="Merchant shop"
		class="fixed top-16 left-3 z-30 w-88 max-w-[calc(100vw-1.5rem)]"
	>
		<TimberPanel class="p-2.5 shadow-[0_12px_32px_rgba(0,0,0,0.85)]">
			<LeatherWell class="p-3 text-xs text-[#ece4d3]">
				<div class="flex max-h-[calc(100vh-8rem)] flex-col gap-2.5">
					<div class="flex items-center justify-between gap-2">
						<OrnamentDivider label={merchantName || 'Outfitter'} as="h2" />
						<div class="flex items-center gap-2">
							<span class="font-display text-[11px] font-semibold text-[#f4d793]">
								{gold}g
							</span>
							<MetalButton variant="iron" size="sm" onclick={handleClose}>Close</MetalButton>
						</div>
					</div>

					{#if greeting}
						<p
							class="rounded-xs border border-[#4c3422] bg-[#14100d]/70 px-2.5 py-1.5 text-[11px] leading-relaxed text-[#d6cbb6] italic"
						>
							{greeting}
						</p>
					{/if}

					<div class="flex gap-1" role="tablist" aria-label="Shop item categories">
						{#each visibleTabs as tab (tab.id)}
							<button
								type="button"
								role="tab"
								aria-selected={selectedCategory === tab.id}
								onclick={() => (selectedCategory = tab.id as ItemCategoryFilter)}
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
						{#if filteredOffers.length === 0}
							<p
								class="rounded-xs border border-dashed border-[#4c3422] bg-[#14100d]/50 px-3 py-4 text-center text-[#9e9079]"
							>
								No wares available in this category.
							</p>
						{:else}
							{#each filteredOffers as offer (offer.item.definition_id)}
								{@const outOfStock = offer.stock === 0}
								{@const cannotAfford = gold < offer.price}
								<div class="rounded-xs border border-[#4c3422] bg-[#17120e]/85 p-2.5 shadow-inner">
									<div class="flex items-start justify-between gap-2">
										<div class="min-w-0">
											<div
												class="flex items-center gap-1.5 font-display text-xs font-semibold text-[#f4d793]"
											>
												<span>{itemIcon(offer.item)}</span>
												<span class="truncate">{offer.item.name}</span>
											</div>
											<div
												class="mt-0.5 flex flex-wrap items-center gap-1.5 text-[10px] text-[#b8aa90]"
											>
												<span
													class="rounded-xs border border-[#565b64]/70 bg-[#1e2228]/80 px-1.5 py-0.5 uppercase"
												>
													{formatSlot(offer.item.slot, offer.item.type)}
												</span>
												<span>{formatWeightGrams(offer.item.weight)}</span>
												{#if offer.item.base_damage}
													<span class="text-amber-300">DMG {offer.item.base_damage}</span>
												{/if}
												{#if offer.item.mitigation}
													<span class="text-sky-300">ARM +{offer.item.mitigation}</span>
												{/if}
												{#if offer.item.restore_health}
													<span class="text-emerald-300">HP +{offer.item.restore_health}</span>
												{/if}
												{#if offer.item.restore_stamina}
													<span class="text-yellow-300">STA +{offer.item.restore_stamina}</span>
												{/if}
												{#if offer.item.cooldown_ms}
													<span class="text-[#9e9079]"
														>CD {formatCooldownMs(offer.item.cooldown_ms)}</span
													>
												{/if}
												<span>
													{offer.stock < 0
														? 'Stock: ∞'
														: outOfStock
															? 'Sold Out'
															: `Stock: ${offer.stock}`}
												</span>
											</div>
										</div>

										<div class="flex shrink-0 items-center gap-2">
											<span
												class="font-display text-[11px] font-semibold {cannotAfford
													? 'text-rose-300'
													: 'text-emerald-300'}"
											>
												{formatPrice(offer.price)}
											</span>
											<MetalButton
												variant="brass"
												size="sm"
												disabled={disabled || outOfStock || cannotAfford}
												onclick={() => requestBuy(offer)}
											>
												Buy
											</MetalButton>
										</div>
									</div>

									{#if offer.item.description}
										<p class="mt-1.5 text-[11px] leading-snug text-[#c5b9a3]">
											{offer.item.description}
										</p>
									{/if}
								</div>
							{/each}
						{/if}
					</div>
				</div>
			</LeatherWell>
		</TimberPanel>
	</aside>

	<QuantityModal
		open={Boolean(activeBuyOffer)}
		title="BUY ITEMS"
		prompt="How many would you like to buy?"
		item={activeBuyOffer?.item ?? null}
		maxQuantity={activeMaxBuy}
		subtitle={activeBuyOffer
			? activeBuyOffer.stock < 0
				? 'Stock: ∞'
				: `In stock: ${activeBuyOffer.stock}`
			: ''}
		unitGoldPrice={activeBuyOffer?.price}
		goldSummaryLabel="Total cost"
		confirmVerb="Buy"
		confirmVariant="brass"
		{disabled}
		onConfirm={(quantity) => {
			if (!activeBuyOffer) return;
			onBuy(activeBuyOffer, quantity);
			pendingBuyDefId = null;
		}}
		onCancel={() => (pendingBuyDefId = null)}
	/>
{/if}
