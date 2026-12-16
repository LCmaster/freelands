<script lang="ts">
	import CharacterFigure from '#lib/components/play/CharacterFigure.svelte';
	import ItemIcon from '#lib/components/play/ItemIcon.svelte';
	import QuantityModal from '#lib/components/play/QuantityModal.svelte';
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import PlaqueHeader from '#lib/components/ui/PlaqueHeader.svelte';
	import {
		EQUIPMENT_SLOT_ORDER,
		buildInventoryGrid,
		computeEffectiveAttackSpeedSec,
		computeEffectiveDamage,
		formatAttackSpeedTier,
		formatCooldownMs,
		formatItemSubtitle,
		formatMightScaling,
		formatSlot,
		formatWeightGrams,
		sellUnitPrice,
		totalEquippedMitigation,
		totalInventoryWeightGrams
	} from '#lib/game/shop.ts';
	import type { CharacterAttributes } from '#lib/net/characters.ts';
	import type {
		HealthSnapshot,
		InventorySlotSnapshot,
		ItemSummarySnapshot,
		ResourceSnapshot
	} from '#lib/protocol/index.ts';

	interface Props {
		open: boolean;
		characterName?: string;
		health?: HealthSnapshot;
		stamina?: ResourceSnapshot;
		attributes?: CharacterAttributes;
		gold: number;
		capacity: number;
		slots: InventorySlotSnapshot[];
		equipment: Record<string, ItemSummarySnapshot>;
		merchantOpen?: boolean;
		cooldownSeconds?: number;
		disabled?: boolean;
		onUse?: (slot: number) => void;
		onEquip: (slot: number) => void;
		onUnequip: (slot: string) => void;
		onSell?: (slot: number, quantity: number) => void;
		onDrop?: (slot: number, quantity: number) => void;
		onClose: () => void;
	}

	type SelectionTarget =
		{ source: 'inventory'; slot: number } | { source: 'equipment'; slotKey: string };

	type SelectedItemDetail =
		| { source: 'inventory'; slot: number; item: ItemSummarySnapshot }
		| { source: 'equipment'; slotKey: string; item: ItemSummarySnapshot };

	type PendingQuantityAction = { mode: 'drop' | 'sell'; slot: number };

	const PRIMARY_LEFT_SLOTS = [
		{ slotKey: 'head', label: 'HEAD' },
		{ slotKey: 'main_hand', label: 'MAIN HAND' }
	] as const;

	const PRIMARY_RIGHT_SLOTS = [
		{ slotKey: 'body', label: 'CHEST' },
		{ slotKey: 'off_hand', label: 'OFF HAND' },
		{ slotKey: 'feet', label: 'FEET' }
	] as const;

	const PRIMARY_SLOT_SET = new Set(['head', 'main_hand', 'body', 'off_hand', 'feet']);

	const ATTRIBUTE_SUMMARY_LIST: ReadonlyArray<{ key: keyof CharacterAttributes; label: string }> = [
		{ key: 'might', label: 'Might' },
		{ key: 'quickness', label: 'Quickness' },
		{ key: 'vigor', label: 'Vigor' },
		{ key: 'resolve', label: 'Resolve' },
		{ key: 'acuity', label: 'Acuity' }
	];

	let {
		open,
		characterName = '',
		health,
		stamina,
		attributes,
		gold,
		capacity,
		slots,
		equipment,
		merchantOpen = false,
		cooldownSeconds = 0,
		disabled = false,
		onUse,
		onEquip,
		onUnequip,
		onSell,
		onDrop,
		onClose
	}: Props = $props();

	let selectedTarget = $state<SelectionTarget | null>(null);
	let pendingAction = $state<PendingQuantityAction | null>(null);

	let activeQuantityAction = $derived.by(() => {
		const action = pendingAction;
		if (!action) return null;
		const entry = slots.find((itemSlot) => itemSlot.slot === action.slot);
		if (!entry || entry.item.quantity < 2) return null;
		if (action.mode === 'sell' && (!merchantOpen || !onSell || entry.item.type === 'currency')) {
			return null;
		}
		return { mode: action.mode, entry };
	});

	$effect(() => {
		if (!open || (pendingAction?.mode === 'sell' && !merchantOpen)) {
			pendingAction = null;
		}
	});

	let gridCells = $derived(buildInventoryGrid(capacity, slots));
	let totalWeightGrams = $derived(totalInventoryWeightGrams(slots));
	let totalMitigation = $derived(totalEquippedMitigation(equipment));
	let effectiveDamage = $derived(computeEffectiveDamage(equipment, attributes));
	let effectiveSpeedSec = $derived(computeEffectiveAttackSpeedSec(equipment, attributes));

	let extraEquippedSlots = $derived(
		EQUIPMENT_SLOT_ORDER.filter(
			(slotKey) => !PRIMARY_SLOT_SET.has(slotKey) && Boolean(equipment[slotKey])
		).map((slotKey) => ({ slotKey, item: equipment[slotKey] }))
	);

	let activeInspect = $derived.by<SelectedItemDetail | null>(() => {
		const target = selectedTarget;
		if (target?.source === 'inventory') {
			const match = slots.find((entry) => entry.slot === target.slot);
			if (match) {
				return { source: 'inventory', slot: match.slot, item: match.item };
			}
		} else if (target?.source === 'equipment') {
			const eqItem = equipment[target.slotKey];
			if (eqItem) {
				return { source: 'equipment', slotKey: target.slotKey, item: eqItem };
			}
		}

		const firstSlot = slots[0];
		if (firstSlot) {
			return { source: 'inventory', slot: firstSlot.slot, item: firstSlot.item };
		}

		for (const slotKey of EQUIPMENT_SLOT_ORDER) {
			const eqItem = equipment[slotKey];
			if (eqItem) {
				return { source: 'equipment', slotKey, item: eqItem };
			}
		}

		return null;
	});

	let healthPct = $derived(
		health && health.maximum > 0
			? Math.max(0, Math.min(100, (health.current / health.maximum) * 100))
			: 0
	);
	let staminaPct = $derived(
		stamina && stamina.maximum > 0
			? Math.max(0, Math.min(100, (stamina.current / stamina.maximum) * 100))
			: 0
	);

	function isSelectedInventory(slotIndex: number): boolean {
		return activeInspect?.source === 'inventory' && activeInspect.slot === slotIndex;
	}

	function isSelectedEquipment(slotKey: string): boolean {
		return activeInspect?.source === 'equipment' && activeInspect.slotKey === slotKey;
	}

	function handleInventoryDoubleClick(entry: InventorySlotSnapshot) {
		if (disabled) return;
		if (entry.item.type === 'equipment') {
			onEquip(entry.slot);
		} else if (entry.item.type === 'consumable' && onUse && cooldownSeconds <= 0) {
			onUse(entry.slot);
		}
	}

	function requestDrop(entry: InventorySlotSnapshot) {
		if (disabled || !onDrop) return;
		if (entry.item.quantity <= 1) {
			onDrop(entry.slot, 1);
			return;
		}
		selectedTarget = { source: 'inventory', slot: entry.slot };
		pendingAction = { mode: 'drop', slot: entry.slot };
	}

	function requestSell(entry: InventorySlotSnapshot) {
		if (disabled || !merchantOpen || !onSell || entry.item.type === 'currency') return;
		if (entry.item.quantity <= 1) {
			onSell(entry.slot, 1);
			return;
		}
		selectedTarget = { source: 'inventory', slot: entry.slot };
		pendingAction = { mode: 'sell', slot: entry.slot };
	}

	function confirmQuantityAction(quantity: number) {
		if (disabled || !activeQuantityAction) return;
		const { mode, entry } = activeQuantityAction;
		if (mode === 'sell') {
			onSell?.(entry.slot, quantity);
		} else {
			onDrop?.(entry.slot, quantity);
		}
		pendingAction = null;
	}

	function cancelQuantityAction() {
		pendingAction = null;
	}

	function handleClose() {
		pendingAction = null;
		onClose();
	}

	function handleInventoryContextMenu(event: MouseEvent, entry: InventorySlotSnapshot) {
		event.preventDefault();
		event.stopPropagation();
		requestDrop(entry);
	}
</script>

{#if open}
	<div
		class="pointer-events-none fixed inset-0 z-30 flex items-center p-3 sm:p-5 {merchantOpen
			? 'justify-center lg:justify-end lg:pr-5'
			: 'justify-center'}"
	>
		<aside
			aria-label="Character inventory"
			class="pointer-events-auto relative flex max-h-[calc(100vh-5.5rem)] w-full flex-col items-center {merchantOpen
				? 'max-w-[920px]'
				: 'max-w-[1060px]'}"
		>
			<!-- 3-Column Frame -->
			<div
				class="grid w-full grid-cols-1 items-start overflow-y-auto pt-1 lg:grid-cols-[270px_minmax(0,1fr)_272px] lg:overflow-visible"
			>
				<!-- Left + Middle Main Iron-Brass Window -->
				<div
					class="fl-frame-iron-brass fl-wood grid grid-cols-1 lg:col-span-2 lg:grid-cols-[260px_minmax(0,1fr)]"
				>
					<!-- Column 1: CHARACTER & EQUIPMENT -->
					<section
						aria-label="Character and equipment"
						class="flex flex-col border-b-2 border-[#3f3831] lg:border-r-2 lg:border-b-0"
					>
						<header
							class="fl-iron flex items-center justify-between border-x-0 border-t-0 px-3 py-1.5"
						>
							<span class="h-1.5 w-1.5 rotate-45 bg-[#b8924c]"></span>
							<h3
								class="fl-gold-text font-display text-[11px] font-bold tracking-[0.12em] uppercase"
							>
								CHARACTER &amp; EQUIPMENT
							</h3>
							<span class="h-1.5 w-1.5 rotate-45 bg-[#b8924c]"></span>
						</header>

						<div class="flex flex-1 flex-col gap-2.5 p-2.5">
							<!-- Paperdoll + Equipment Slots -->
							<LeatherWell class="p-2.5">
								<div class="grid grid-cols-[66px_minmax(0,1fr)_66px] items-start gap-1.5">
									<!-- Left Slots: HEAD, MAIN HAND -->
									<div class="flex flex-col items-center gap-3 pt-1">
										{#each PRIMARY_LEFT_SLOTS as slotDef (slotDef.slotKey)}
											{@const eqItem = equipment[slotDef.slotKey]}
											{@const selected = isSelectedEquipment(slotDef.slotKey)}
											<button
												type="button"
												onclick={() =>
													eqItem &&
													(selectedTarget = { source: 'equipment', slotKey: slotDef.slotKey })}
												ondblclick={() => eqItem && !disabled && onUnequip(slotDef.slotKey)}
												title={eqItem
													? `${eqItem.name} (Double-click to unequip)`
													: `${formatSlot(slotDef.slotKey)} (Empty)`}
												class="group flex w-full flex-col items-center text-center focus:outline-none"
											>
												<span
													class="mb-1 text-[9px] font-semibold tracking-wider text-[#c5ab7c] uppercase"
												>
													{slotDef.label}
												</span>
												<div
													class="flex h-[58px] w-[58px] items-center justify-center rounded-xs border transition-all {selected
														? 'border-[#f0c76e] bg-[#2f2216] shadow-[0_0_12px_rgba(240,199,110,0.4)] ring-1 ring-[#f4d793]/70'
														: eqItem
															? 'border-[#735539] bg-[#1a120c] group-hover:border-[#b88b42]'
															: 'border-[#4a3524] bg-[#140e0a]/90'}"
												>
													<div
														class="flex h-[50px] w-[50px] items-center justify-center rounded-[1px] border border-dashed border-[#6b4f35]/55"
													>
														<ItemIcon item={eqItem} emptySlot={slotDef.slotKey} class="h-10 w-10" />
													</div>
												</div>
												<span
													class="mt-1 line-clamp-2 min-h-[22px] text-[10px] leading-tight {eqItem
														? 'text-[#ece4d3]'
														: 'text-[#6c5b48]'}"
												>
													{eqItem ? eqItem.name : '—'}
												</span>
											</button>
										{/each}
									</div>

									<!-- Center Character Paperdoll -->
									<div class="flex flex-col items-center justify-center pt-3">
										<CharacterFigure {equipment} class="h-44 w-24" />
										{#if characterName}
											<span
												class="mt-1 max-w-full truncate font-display text-[11px] font-semibold tracking-wide text-[#e5c47b]"
											>
												{characterName}
											</span>
										{/if}
									</div>

									<!-- Right Slots: CHEST, OFF HAND, FEET -->
									<div class="flex flex-col items-center gap-2 pt-1">
										{#each PRIMARY_RIGHT_SLOTS as slotDef (slotDef.slotKey)}
											{@const eqItem = equipment[slotDef.slotKey]}
											{@const selected = isSelectedEquipment(slotDef.slotKey)}
											<button
												type="button"
												onclick={() =>
													eqItem &&
													(selectedTarget = { source: 'equipment', slotKey: slotDef.slotKey })}
												ondblclick={() => eqItem && !disabled && onUnequip(slotDef.slotKey)}
												title={eqItem
													? `${eqItem.name} (Double-click to unequip)`
													: `${formatSlot(slotDef.slotKey)} (Empty)`}
												class="group flex w-full flex-col items-center text-center focus:outline-none"
											>
												<span
													class="mb-1 text-[9px] font-semibold tracking-wider text-[#c5ab7c] uppercase"
												>
													{slotDef.label}
												</span>
												<div
													class="flex h-[58px] w-[58px] items-center justify-center rounded-xs border transition-all {selected
														? 'border-[#f0c76e] bg-[#2f2216] shadow-[0_0_12px_rgba(240,199,110,0.4)] ring-1 ring-[#f4d793]/70'
														: eqItem
															? 'border-[#735539] bg-[#1a120c] group-hover:border-[#b88b42]'
															: 'border-[#4a3524] bg-[#140e0a]/90'}"
												>
													<div
														class="flex h-[50px] w-[50px] items-center justify-center rounded-[1px] border border-dashed border-[#6b4f35]/55"
													>
														<ItemIcon item={eqItem} emptySlot={slotDef.slotKey} class="h-10 w-10" />
													</div>
												</div>
												<span
													class="mt-1 line-clamp-2 min-h-[22px] text-[10px] leading-tight {eqItem
														? 'text-[#ece4d3]'
														: 'text-[#6c5b48]'}"
												>
													{eqItem ? eqItem.name : '—'}
												</span>
											</button>
										{/each}
									</div>
								</div>

								{#if extraEquippedSlots.length > 0}
									<div class="mt-2 flex flex-wrap gap-1.5 border-t border-[#4b3827] pt-2">
										{#each extraEquippedSlots as eq (eq.slotKey)}
											{@const selected = isSelectedEquipment(eq.slotKey)}
											<button
												type="button"
												onclick={() =>
													(selectedTarget = { source: 'equipment', slotKey: eq.slotKey })}
												ondblclick={() => !disabled && onUnequip(eq.slotKey)}
												class="flex items-center gap-1.5 rounded-xs border px-2 py-1 text-[10px] {selected
													? 'border-[#f0c76e] bg-[#2f2216] text-[#f4d793]'
													: 'border-[#5a412c] bg-[#17110c] text-[#dcd0ba] hover:border-[#9e7744]'}"
											>
												<ItemIcon item={eq.item} class="h-4 w-4" />
												<span>{formatSlot(eq.slotKey)}: {eq.item.name}</span>
											</button>
										{/each}
									</div>
								{/if}
							</LeatherWell>

							<!-- STATS & ATTRIBUTES -->
							<LeatherWell class="px-2.5 py-2">
								<div class="mb-2 flex items-center gap-2">
									<div class="h-px flex-1 bg-gradient-to-r from-transparent to-[#7b6040]"></div>
									<span
										class="font-display text-[10px] font-bold tracking-[0.12em] text-[#d9b879] uppercase"
									>
										STATS &amp; ATTRIBUTES
									</span>
									<div class="h-px flex-1 bg-gradient-to-l from-transparent to-[#7b6040]"></div>
								</div>

								<!-- Live Resource Bars (Health & Stamina) -->
								<div class="grid grid-cols-2 gap-2">
									<div>
										<div class="mb-0.5 text-center text-[10px] font-medium text-[#d8cbb4]">
											Health
										</div>
										<div
											class="relative h-4 overflow-hidden rounded-xs border border-[#3a251c] bg-[#120b09]"
										>
											<div
												class="h-full bg-gradient-to-b from-[#cc423a] to-[#7c1d19] transition-[width] duration-150"
												style="width: {healthPct}%"
											></div>
											<span
												class="absolute inset-0 flex items-center justify-center text-[10px] font-semibold text-white drop-shadow-[0_1px_2px_rgba(0,0,0,0.95)]"
											>
												{health ? `${health.current}/${health.maximum}` : '—'}
											</span>
										</div>
									</div>

									<div>
										<div class="mb-0.5 text-center text-[10px] font-medium text-[#d8cbb4]">
											Stamina
										</div>
										<div
											class="relative h-4 overflow-hidden rounded-xs border border-[#24321e] bg-[#0b1109]"
										>
											<div
												class="h-full bg-gradient-to-b from-[#5ca844] to-[#2e6320] transition-[width] duration-150"
												style="width: {staminaPct}%"
											></div>
											<span
												class="absolute inset-0 flex items-center justify-center text-[10px] font-semibold text-white drop-shadow-[0_1px_2px_rgba(0,0,0,0.95)]"
											>
												{stamina ? `${stamina.current}/${stamina.maximum}` : '—'}
											</span>
										</div>
									</div>
								</div>

								<!-- 5 Character Attributes -->
								<div
									class="mt-2.5 grid grid-cols-5 gap-1 border-t border-[#4a3625] pt-2 text-center"
								>
									{#each ATTRIBUTE_SUMMARY_LIST as attr (attr.key)}
										<div>
											<div class="text-[9px] text-[#b4a186]">{attr.label}</div>
											<div class="font-display text-sm font-bold text-[#f2dfb7]">
												{attributes ? attributes[attr.key] : '—'}
											</div>
										</div>
									{/each}
								</div>

								<!-- Derived Combat Summary -->
								<div
									class="mt-1.5 border-t border-[#4a3625] pt-1.5 text-center text-[10px] text-[#c7b9a0]"
								>
									Base Damage: <strong class="text-[#f4d793]">{effectiveDamage}</strong>
									<span class="mx-1 text-[#755e43]">•</span>
									Attack Speed: <strong class="text-[#f4d793]">{effectiveSpeedSec}s</strong>
									<span class="mx-1 text-[#755e43]">•</span>
									Mitigation: <strong class="text-[#f4d793]">{totalMitigation}</strong>
								</div>
							</LeatherWell>
						</div>
					</section>

					<!-- Column 2: INVENTORY (20 SLOTS) -->
					<section aria-label="Inventory grid" class="flex flex-col">
						<header
							class="fl-iron flex items-center justify-between border-x-0 border-t-0 px-3 py-1.5"
						>
							<span class="h-1.5 w-1.5 rotate-45 bg-[#b8924c]"></span>
							<h3
								class="fl-gold-text font-display text-[11px] font-bold tracking-[0.12em] uppercase"
							>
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
										{@const selected = entry ? isSelectedInventory(entry.slot) : false}
										<div class="flex flex-col items-center">
											{#if entry}
												<button
													type="button"
													onclick={() =>
														(selectedTarget = { source: 'inventory', slot: entry.slot })}
													ondblclick={() => handleInventoryDoubleClick(entry)}
													oncontextmenu={(e) => handleInventoryContextMenu(e, entry)}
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
								<MetalButton variant="crimson" size="sm" onclick={handleClose}>Close</MetalButton>
							</div>
						</div>
					</section>
				</div>

				<!-- Column 3: ITEM INSPECT -->
				<section
					aria-label="Item inspect"
					class="fl-wood relative mt-2 border-2 border-[#5b5e63] shadow-[0_18px_42px_rgba(0,0,0,0.9)] lg:mt-5 lg:-ml-2"
				>
					<div class="-mt-3.5 mb-1 flex justify-center">
						<PlaqueHeader title="ITEM INSPECT" as="h3" size="sm" />
					</div>

					<div class="p-2.5">
						<LeatherWell class="flex min-h-[360px] flex-col justify-between p-3 text-xs">
							{#if activeInspect}
								{@const item = activeInspect.item}
								<div>
									<!-- Item Header -->
									<div class="flex items-start gap-2.5 border-b border-[#4b3726] pb-2.5">
										<div
											class="flex h-12 w-12 shrink-0 items-center justify-center rounded-xs border border-[#8f6a3c] bg-[#1a120c] shadow-inner"
										>
											<ItemIcon {item} class="h-10 w-10" />
										</div>
										<div class="min-w-0">
											<h4
												class="font-display text-sm leading-tight font-bold tracking-wide text-[#f2c86b] uppercase"
											>
												{item.name}
											</h4>
											<p class="mt-0.5 text-[11px] text-[#c7b9a0]">
												{formatItemSubtitle(item)}
											</p>
										</div>
									</div>

									<!-- Individual Instance ID Badge -->
									{#if item.instance_id}
										<div
											class="mt-2 truncate rounded-xs border border-[#493b2d] bg-[#14110f]/95 px-2 py-1 font-mono text-[10px] text-[#b4a792]"
											title={`Instance ID: ${item.instance_id}`}
										>
											ID: {item.instance_id}
										</div>
									{/if}

									<!-- Real Item Stats -->
									<dl class="mt-2.5 space-y-1 text-[11px]">
										{#if item.base_damage}
											<div class="flex justify-between gap-2">
												<dt class="text-[#a89a84]">Base Damage:</dt>
												<dd class="font-medium text-[#f4dfb4]">{item.base_damage} Physical</dd>
											</div>
										{/if}
										{#if item.might_scaling !== undefined && item.base_damage}
											<div class="flex justify-between gap-2">
												<dt class="text-[#a89a84]">Might Scaling:</dt>
												<dd class="font-medium text-[#f4dfb4]">
													{formatMightScaling(item.might_scaling)}
												</dd>
											</div>
										{/if}
										{#if item.attack_interval_ms}
											<div class="flex justify-between gap-2">
												<dt class="text-[#a89a84]">Attack Interval:</dt>
												<dd class="font-medium text-[#f4dfb4]">
													{formatCooldownMs(item.attack_interval_ms)} ({formatAttackSpeedTier(
														item.attack_interval_ms
													)})
												</dd>
											</div>
										{/if}
										{#if item.range}
											<div class="flex justify-between gap-2">
												<dt class="text-[#a89a84]">Attack Range:</dt>
												<dd class="font-medium text-[#f4dfb4]">{item.range}m</dd>
											</div>
										{/if}
										{#if item.mitigation}
											<div class="flex justify-between gap-2">
												<dt class="text-[#a89a84]">Armor Mitigation:</dt>
												<dd class="font-medium text-sky-300">+{item.mitigation}</dd>
											</div>
										{/if}
										{#if item.restore_health}
											<div class="flex justify-between gap-2">
												<dt class="text-[#a89a84]">Restores Health:</dt>
												<dd class="font-medium text-emerald-300">+{item.restore_health} HP</dd>
											</div>
										{/if}
										{#if item.restore_stamina}
											<div class="flex justify-between gap-2">
												<dt class="text-[#a89a84]">Restores Stamina:</dt>
												<dd class="font-medium text-yellow-300">+{item.restore_stamina} STA</dd>
											</div>
										{/if}
										{#if item.cooldown_ms}
											<div class="flex justify-between gap-2">
												<dt class="text-[#a89a84]">Cooldown:</dt>
												<dd class="font-medium text-[#f4dfb4]">
													{formatCooldownMs(item.cooldown_ms)}
												</dd>
											</div>
										{/if}
										<div class="flex justify-between gap-2">
											<dt class="text-[#a89a84]">Weight:</dt>
											<dd class="font-medium text-[#ece4d3]">
												{formatWeightGrams(item.weight * item.quantity)}
												{#if item.quantity > 1 && item.weight > 0}
													<span class="text-[#8e806b]">
														({formatWeightGrams(item.weight)} ea)
													</span>
												{/if}
											</dd>
										</div>
										<div class="flex justify-between gap-2">
											<dt class="text-[#a89a84]">
												{item.type === 'currency' ? 'Value:' : 'Sell Value:'}
											</dt>
											<dd class="font-medium text-[#f2c86b]">
												{item.type === 'currency'
													? `${item.quantity}g`
													: `${sellUnitPrice(item)}g${item.quantity > 1 ? ` (${sellUnitPrice(item) * item.quantity}g stack)` : ''}`}
											</dd>
										</div>
									</dl>

									<!-- Flavor Description -->
									{#if item.description}
										<p
											class="mt-3 border-t border-[#4b3726] pt-2.5 text-[11px] leading-relaxed text-[#cabda6] italic"
										>
											“{item.description}”
										</p>
									{/if}
								</div>

								<!-- Real Authoritative Actions -->
								<div class="mt-3 border-t border-[#4b3726] pt-2.5">
									<div class="flex flex-wrap items-center gap-1.5">
										{#if activeInspect.source === 'equipment'}
											<MetalButton
												variant="iron"
												size="sm"
												{disabled}
												onclick={() => onUnequip(activeInspect.slotKey)}
											>
												Unequip
											</MetalButton>
										{:else}
											{#if item.type === 'consumable' && onUse}
												<MetalButton
													variant="brass"
													size="sm"
													disabled={disabled || cooldownSeconds > 0}
													onclick={() => onUse(activeInspect.slot)}
												>
													{cooldownSeconds > 0 ? `Use (${cooldownSeconds}s)` : 'Use'}
												</MetalButton>
											{/if}
											{#if item.type === 'equipment'}
												<MetalButton
													variant="brass"
													size="sm"
													{disabled}
													onclick={() => onEquip(activeInspect.slot)}
												>
													Equip
												</MetalButton>
											{/if}
											{#if merchantOpen && onSell && item.type !== 'currency'}
												<MetalButton
													variant="brass"
													size="sm"
													{disabled}
													onclick={() =>
														requestSell({ slot: activeInspect.slot, item: activeInspect.item })}
												>
													{item.quantity > 1
														? `Sell (${sellUnitPrice(item)}g ea)`
														: `Sell (${sellUnitPrice(item)}g)`}
												</MetalButton>
											{/if}
											{#if onDrop}
												<MetalButton
													variant="crimson"
													size="sm"
													{disabled}
													onclick={() =>
														requestDrop({ slot: activeInspect.slot, item: activeInspect.item })}
												>
													Drop
												</MetalButton>
											{/if}
										{/if}
									</div>

									<p class="mt-2 text-[10px] tracking-tight text-[#9d8f79]">
										[CLICK] Inspect • [DBL-CLICK] {activeInspect.source === 'equipment'
											? 'Unequip'
											: 'Equip/Use'}
										{#if activeInspect.source === 'inventory' && onDrop}
											• [RIGHT-CLICK] Drop
										{/if}
									</p>
								</div>
							{:else}
								<div class="flex flex-1 flex-col items-center justify-center text-center">
									<p class="font-display text-xs text-[#d4ab62] uppercase">Nothing Selected</p>
									<p class="mt-1.5 text-[11px] leading-relaxed text-[#9e9079]">
										Your pack and gear are empty. Defeat creatures, loot bags, or visit the
										Outfitter.
									</p>
								</div>
							{/if}
						</LeatherWell>
					</div>
				</section>
			</div>
		</aside>
	</div>

	<QuantityModal
		open={Boolean(activeQuantityAction)}
		title={activeQuantityAction?.mode === 'sell' ? 'SELL ITEMS' : 'DROP ITEMS'}
		prompt={activeQuantityAction?.mode === 'sell'
			? 'How many would you like to sell?'
			: 'How many would you like to drop?'}
		item={activeQuantityAction?.entry.item ?? null}
		maxQuantity={activeQuantityAction?.entry.item.quantity ?? 1}
		subtitle={activeQuantityAction ? `In pack: ×${activeQuantityAction.entry.item.quantity}` : ''}
		unitGoldPrice={activeQuantityAction?.mode === 'sell'
			? sellUnitPrice(activeQuantityAction.entry.item)
			: undefined}
		goldSummaryLabel="Payout"
		confirmVerb={activeQuantityAction?.mode === 'sell' ? 'Sell' : 'Drop'}
		confirmVariant={activeQuantityAction?.mode === 'sell' ? 'brass' : 'crimson'}
		{disabled}
		onConfirm={confirmQuantityAction}
		onCancel={cancelQuantityAction}
	/>
{/if}
