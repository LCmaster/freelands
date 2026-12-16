<script module lang="ts">
	import type { ItemSummarySnapshot } from '#lib/protocol/index.ts';

	export type SelectedItemDetail =
		| { source: 'inventory'; slot: number; item: ItemSummarySnapshot }
		| { source: 'equipment'; slotKey: string; item: ItemSummarySnapshot };
</script>

<script lang="ts">
	import ItemIcon from '#lib/components/play/ItemIcon.svelte';
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import PlaqueHeader from '#lib/components/ui/PlaqueHeader.svelte';
	import {
		formatAttackSpeedTier,
		formatCooldownMs,
		formatItemSubtitle,
		formatMightScaling,
		formatWeightGrams,
		sellUnitPrice
	} from '#lib/game/shop.ts';
	import type { InventorySlotSnapshot } from '#lib/protocol/index.ts';

	interface Props {
		activeInspect: SelectedItemDetail | null;
		merchantOpen: boolean;
		cooldownSeconds: number;
		disabled: boolean;
		onUse?: (slot: number) => void;
		onEquip: (slot: number) => void;
		onUnequip: (slotKey: string) => void;
		onSell?: (entry: InventorySlotSnapshot) => void;
		onDrop?: (entry: InventorySlotSnapshot) => void;
	}

	let {
		activeInspect,
		merchantOpen,
		cooldownSeconds,
		disabled,
		onUse,
		onEquip,
		onUnequip,
		onSell,
		onDrop
	}: Props = $props();
</script>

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
									onclick={() => onSell({ slot: activeInspect.slot, item: activeInspect.item })}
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
									onclick={() => onDrop({ slot: activeInspect.slot, item: activeInspect.item })}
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
						Your pack and gear are empty. Defeat creatures, loot bags, or visit the Outfitter.
					</p>
				</div>
			{/if}
		</LeatherWell>
	</div>
</section>
