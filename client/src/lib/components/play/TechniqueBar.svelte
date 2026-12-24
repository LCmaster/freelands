<script lang="ts">
	import TechniqueIcon from '#lib/components/knowledge/TechniqueIcon.svelte';
	import type {
		EquippedTechniqueStatusSnapshot,
		ResourceSnapshot,
		TechniqueDefSnapshot
	} from '#lib/protocol/index.ts';

	interface Props {
		visible: boolean;
		stamina?: ResourceSnapshot;
		focus?: ResourceSnapshot;
		loadout: string[];
		equippedStatus: EquippedTechniqueStatusSnapshot[];
		techniquesById: Record<string, TechniqueDefSnapshot>;
		queuedTechniqueId: string;
		cooldownDeadlines: Record<string, number>;
		nowMs: number;
		toast: string;
		onUseTechnique: (techniqueId: string) => void;
	}

	let {
		visible,
		stamina,
		focus,
		loadout,
		equippedStatus,
		techniquesById,
		queuedTechniqueId,
		cooldownDeadlines,
		nowMs,
		toast,
		onUseTechnique
	}: Props = $props();

	let statusById = $derived.by(() => {
		const map: Record<string, EquippedTechniqueStatusSnapshot> = {};
		for (const s of equippedStatus) {
			map[s.technique_id] = s;
		}
		return map;
	});

	let staminaPct = $derived(
		stamina && stamina.maximum > 0
			? Math.max(0, Math.min(100, (stamina.current / stamina.maximum) * 100))
			: 0
	);

	let focusPct = $derived(
		focus && focus.maximum > 0
			? Math.max(0, Math.min(100, (focus.current / focus.maximum) * 100))
			: 0
	);

	function remainingSeconds(techId: string): number {
		const deadline = cooldownDeadlines[techId];
		if (!deadline || deadline <= nowMs) return 0;
		return (deadline - nowMs) / 1000;
	}

	function costLabel(tech: TechniqueDefSnapshot | undefined): string {
		if (!tech) return '';
		if (tech.lifecycle === 'passive') return 'PASSIVE';
		if (tech.lifecycle === 'sustained') return 'TOGGLE';
		if (tech.resource_cost && tech.resource !== 'none') {
			const unit = tech.resource === 'stamina' ? 'ST' : 'FO';
			return `${tech.resource_cost} ${unit}`;
		}
		return '';
	}
</script>

{#if visible}
	<div
		class="pointer-events-none fixed bottom-3 left-1/2 z-20 flex -translate-x-1/2 flex-col items-center gap-1.5"
	>
		{#if toast}
			<div
				role="status"
				class="rounded-sm border border-[#b88b42]/80 bg-[#1a130c]/95 px-3 py-1 text-[11px] font-medium text-[#f4dfb4] shadow-[0_6px_18px_rgba(0,0,0,0.85)]"
			>
				{toast}
			</div>
		{/if}

		<div
			class="fl-frame-iron-brass fl-wood pointer-events-auto flex flex-col gap-1.5 rounded-sm px-2.5 py-2 shadow-[0_10px_28px_rgba(0,0,0,0.85)]"
		>
			<!-- Private Stamina & Focus bars -->
			<div class="grid grid-cols-2 gap-2">
				<div class="flex flex-col gap-0.5">
					<div
						class="flex items-center justify-between text-[9px] font-semibold tracking-wider text-[#e2c278] uppercase"
					>
						<span>Stamina</span>
						<span class="font-mono text-[#f5e7c2]">
							{stamina ? `${stamina.current}/${stamina.maximum}` : '—'}
						</span>
					</div>
					<div class="relative h-2 overflow-hidden rounded-xs border border-[#5a4e3c] bg-[#14100c]">
						<div
							class="h-full bg-amber-500 transition-[width] duration-100 ease-out"
							style:width="{staminaPct}%"
						></div>
					</div>
				</div>

				<div class="flex flex-col gap-0.5">
					<div
						class="flex items-center justify-between text-[9px] font-semibold tracking-wider text-[#b7a5e8] uppercase"
					>
						<span>Focus</span>
						<span class="font-mono text-[#dfd8f5]">
							{focus ? `${focus.current}/${focus.maximum}` : '—'}
						</span>
					</div>
					<div class="relative h-2 overflow-hidden rounded-xs border border-[#4a435d] bg-[#121019]">
						<div
							class="h-full bg-indigo-400 transition-[width] duration-100 ease-out"
							style:width="{focusPct}%"
						></div>
					</div>
				</div>
			</div>

			<!-- 5 Technique Slots (Keys 1-5) -->
			<div class="flex items-center gap-1.5">
				{#each [0, 1, 2, 3, 4] as slotIndex (slotIndex)}
					{@const techId = loadout[slotIndex]}
					{@const tech = techId ? techniquesById[techId] : undefined}
					{@const status = techId ? statusById[techId] : undefined}
					{@const isQueued = Boolean(techId && queuedTechniqueId === techId)}
					{@const isSustainedActive = Boolean(status?.sustained_active)}
					{@const isIncompatible = Boolean(techId && status && !status.usable)}
					{@const isPassive = tech?.lifecycle === 'passive'}
					{@const remSec = techId ? remainingSeconds(techId) : 0}
					{@const onCooldown = remSec > 0}
					{@const title = tech
						? `${tech.name}${tech.effect_summary ? ` — ${tech.effect_summary}` : ''}${isIncompatible && status?.unavailable_reason ? ` (${status.unavailable_reason})` : ''}`
						: `Empty slot ${slotIndex + 1}`}

					{#if techId}
						<button
							type="button"
							{title}
							disabled={isPassive}
							onclick={() => onUseTechnique(techId)}
							class="relative flex h-16 w-[76px] flex-col items-center justify-between overflow-hidden rounded-xs border px-1 pt-1 pb-0.5 text-center transition-all focus-visible:ring-2 focus-visible:ring-[#f1c76e] focus-visible:outline-none {isQueued
								? 'animate-pulse border-[#f6cd72] bg-[#3f2d12] shadow-[0_0_12px_rgba(246,205,114,0.5)]'
								: isSustainedActive
									? 'border-[#e8be66] bg-[#352714] shadow-[0_0_10px_rgba(232,190,102,0.4)]'
									: isIncompatible
										? 'border-amber-700/70 bg-[#1a1410]/80 opacity-60'
										: isPassive
											? 'cursor-default border-[#5a4e68] bg-[#1e1824]/95'
											: 'border-[#6d5940] bg-[#1c150e] hover:border-[#d9ad5b] hover:bg-[#271d14]'}"
						>
							<span
								class="absolute top-0.5 left-0.5 z-10 rounded-xs bg-[#0d0a07]/90 px-1 font-mono text-[8.5px] leading-tight font-bold text-[#c7b38b]"
							>
								{slotIndex + 1}
							</span>
							<TechniqueIcon
								techniqueId={techId}
								lifecycle={tech?.lifecycle}
								effectKind={tech?.effect_kind}
								class="mt-0.5 h-8 w-8"
							/>
							<span
								class="w-full truncate font-display text-[8.5px] leading-none font-semibold text-[#f3dfb0]"
							>
								{tech?.name ?? techId}
							</span>
							<span
								class="font-mono text-[7.5px] leading-none font-semibold {isQueued
									? 'text-[#fde68a]'
									: isSustainedActive
										? 'text-emerald-300'
										: isIncompatible
											? 'text-amber-300'
											: 'text-[#b9a88c]'}"
							>
								{isQueued
									? 'QUEUED'
									: isSustainedActive
										? 'ON'
										: isIncompatible
											? 'WEAPON'
											: costLabel(tech)}
							</span>

							{#if onCooldown}
								<div
									class="absolute inset-0 z-20 flex items-center justify-center bg-[#090705]/75 font-mono text-xs font-bold text-[#f4dfb4]"
								>
									{remSec.toFixed(1)}s
								</div>
							{/if}
						</button>
					{:else}
						<div
							title="Empty technique slot {slotIndex + 1}"
							class="flex h-16 w-[76px] flex-col items-start justify-start rounded-xs border border-dashed border-[#463b2f] bg-[#120e0a]/80 p-1"
						>
							<span class="font-mono text-[8.5px] leading-none text-[#6e604c]">
								{slotIndex + 1}
							</span>
						</div>
					{/if}
				{/each}
			</div>
		</div>
	</div>
{/if}
