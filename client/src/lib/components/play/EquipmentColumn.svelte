<script lang="ts">
	import CharacterFigure from '#lib/components/play/CharacterFigure.svelte';
	import ItemIcon from '#lib/components/play/ItemIcon.svelte';
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import {
		EQUIPMENT_SLOT_ORDER,
		computeEffectiveAttackSpeedSec,
		computeEffectiveDamage,
		formatSlot,
		totalEquippedMitigation
	} from '#lib/game/shop.ts';
	import type { CharacterAttributes } from '#lib/net/characters.ts';
	import type {
		HealthSnapshot,
		ItemSummarySnapshot,
		ResourceSnapshot
	} from '#lib/protocol/index.ts';

	interface Props {
		characterName?: string;
		health?: HealthSnapshot;
		stamina?: ResourceSnapshot;
		attributes?: CharacterAttributes;
		equipment: Record<string, ItemSummarySnapshot>;
		selectedSlotKey: string | null;
		disabled?: boolean;
		onSelectSlot: (slotKey: string) => void;
		onUnequip: (slotKey: string) => void;
	}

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
		characterName = '',
		health,
		stamina,
		attributes,
		equipment,
		selectedSlotKey,
		disabled = false,
		onSelectSlot,
		onUnequip
	}: Props = $props();

	let totalMitigation = $derived(totalEquippedMitigation(equipment));
	let effectiveDamage = $derived(computeEffectiveDamage(equipment, attributes));
	let effectiveSpeedSec = $derived(computeEffectiveAttackSpeedSec(equipment, attributes));

	let extraEquippedSlots = $derived(
		EQUIPMENT_SLOT_ORDER.filter(
			(slotKey) => !PRIMARY_SLOT_SET.has(slotKey) && Boolean(equipment[slotKey])
		).map((slotKey) => ({ slotKey, item: equipment[slotKey] }))
	);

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
</script>

{#snippet primarySlotButton(slotKey: string, label: string)}
	{@const eqItem = equipment[slotKey]}
	{@const selected = selectedSlotKey === slotKey}
	<button
		type="button"
		onclick={() => eqItem && onSelectSlot(slotKey)}
		ondblclick={() => eqItem && !disabled && onUnequip(slotKey)}
		title={eqItem ? `${eqItem.name} (Double-click to unequip)` : `${formatSlot(slotKey)} (Empty)`}
		class="group flex w-full flex-col items-center text-center focus:outline-none"
	>
		<span class="mb-1 text-[9px] font-semibold tracking-wider text-[#c5ab7c] uppercase">
			{label}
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
				<ItemIcon item={eqItem} emptySlot={slotKey} class="h-10 w-10" />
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
{/snippet}

<section
	aria-label="Character and equipment"
	class="flex flex-col border-b-2 border-[#3f3831] lg:border-r-2 lg:border-b-0"
>
	<header class="fl-iron flex items-center justify-between border-x-0 border-t-0 px-3 py-1.5">
		<span class="h-1.5 w-1.5 rotate-45 bg-[#b8924c]"></span>
		<h3 class="fl-gold-text font-display text-[11px] font-bold tracking-[0.12em] uppercase">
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
						{@render primarySlotButton(slotDef.slotKey, slotDef.label)}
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
						{@render primarySlotButton(slotDef.slotKey, slotDef.label)}
					{/each}
				</div>
			</div>

			{#if extraEquippedSlots.length > 0}
				<div class="mt-2 flex flex-wrap gap-1.5 border-t border-[#4b3827] pt-2">
					{#each extraEquippedSlots as eq (eq.slotKey)}
						{@const selected = selectedSlotKey === eq.slotKey}
						<button
							type="button"
							onclick={() => onSelectSlot(eq.slotKey)}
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
				<span class="font-display text-[10px] font-bold tracking-[0.12em] text-[#d9b879] uppercase">
					STATS &amp; ATTRIBUTES
				</span>
				<div class="h-px flex-1 bg-gradient-to-l from-transparent to-[#7b6040]"></div>
			</div>

			<!-- Live Resource Bars (Health & Stamina) -->
			<div class="grid grid-cols-2 gap-2">
				<div>
					<div class="mb-0.5 text-center text-[10px] font-medium text-[#d8cbb4]">Health</div>
					<div class="relative h-4 overflow-hidden rounded-xs border border-[#3a251c] bg-[#120b09]">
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
					<div class="mb-0.5 text-center text-[10px] font-medium text-[#d8cbb4]">Stamina</div>
					<div class="relative h-4 overflow-hidden rounded-xs border border-[#24321e] bg-[#0b1109]">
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
			<div class="mt-2.5 grid grid-cols-5 gap-1 border-t border-[#4a3625] pt-2 text-center">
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
			<div class="mt-1.5 border-t border-[#4a3625] pt-1.5 text-center text-[10px] text-[#c7b9a0]">
				Base Damage: <strong class="text-[#f4d793]">{effectiveDamage}</strong>
				<span class="mx-1 text-[#755e43]">•</span>
				Attack Speed: <strong class="text-[#f4d793]">{effectiveSpeedSec}s</strong>
				<span class="mx-1 text-[#755e43]">•</span>
				Mitigation: <strong class="text-[#f4d793]">{totalMitigation}</strong>
			</div>
		</LeatherWell>
	</div>
</section>
