<script lang="ts">
	import DisciplineSigilSvg from './DisciplineSigilSvg.svelte';
	import {
		formatProficiency,
		formatStratumLabel,
		getStratumForProficiency
	} from '#lib/knowledge/evaluation.ts';
	import type { DisciplinePresentation, Stratum } from '#lib/knowledge/types.ts';
	import type { DisciplineMasterySnapshot, MasteryEffectSnapshot } from '#lib/protocol/index.ts';

	interface Props {
		disciplines: DisciplinePresentation[];
		proficiencies: Record<string, number>;
		masteries?: DisciplineMasterySnapshot[];
		activeFilterId: string | null;
		highestStratum: Stratum;
		globalCapacity: number;
		globalUsed?: number;
		discoveredNodeCount: number;
		totalNodeCount: number;
		onToggleFilter: (disciplineId: string) => void;
		onClearFilter: () => void;
	}

	let {
		disciplines,
		proficiencies,
		masteries = [],
		activeFilterId,
		highestStratum,
		globalCapacity,
		globalUsed = 0,
		discoveredNodeCount,
		totalNodeCount,
		onToggleFilter,
		onClearFilter
	}: Props = $props();

	let masteryByDiscipline = $derived.by(() => {
		const map: Record<string, DisciplineMasterySnapshot> = {};
		for (const m of masteries) {
			map[m.discipline_id] = m;
		}
		return map;
	});

	function formatEffect(effect: MasteryEffectSnapshot): string {
		if (effect.endpoints_pending) return `${effect.label} (endpoints pending)`;
		if (effect.qualitative) return `${effect.label} (qualitative)`;
		if (effect.current_percent !== undefined) {
			const sign = effect.current_percent >= 0 ? '+' : '';
			const maxStr =
				effect.max_percent !== undefined
					? ` / ${effect.max_percent >= 0 ? '+' : ''}${effect.max_percent.toFixed(0)}%`
					: '';
			return `${effect.label}: ${sign}${effect.current_percent.toFixed(1)}%${maxStr}`;
		}
		return effect.label;
	}

	function shortEffectValue(effect: MasteryEffectSnapshot): string {
		if (effect.endpoints_pending) return 'Pending';
		if (effect.qualitative) return 'Qual.';
		if (effect.current_percent !== undefined) {
			const sign = effect.current_percent >= 0 ? '+' : '';
			return `${sign}${effect.current_percent.toFixed(1)}%`;
		}
		return '—';
	}
</script>

<div class="fl-iron border-x-0 px-3 py-2">
	<div class="flex flex-wrap items-center justify-between gap-2 pb-1.5">
		<div class="flex flex-wrap items-center gap-2 text-[11px]">
			<span
				class="rounded-xs border border-[#b88b42]/70 bg-[#3a2813]/85 px-2 py-0.5 font-display font-semibold tracking-wider text-[#f3d48c] uppercase"
			>
				Highest Stratum: {formatStratumLabel(highestStratum)}
			</span>
			<span
				class="rounded-xs border border-[#6e5a3e] bg-[#17120d]/90 px-2 py-0.5 text-[#dfd2b8]"
				title="Global specialization capacity derived from highest Stratum reached (max 100 at 80.0 proficiency)."
			>
				{#if globalUsed > 0 || totalNodeCount > 0}
					Capacity: <strong class="text-[#f3d48c]">{globalUsed} / {globalCapacity}</strong>
					<span class="ml-1 text-[#9e9079]">({Math.max(0, globalCapacity - globalUsed)} left)</span>
				{:else}
					Capacity: <strong class="text-[#f3d48c]">{globalCapacity}</strong>
				{/if}
			</span>
			{#if totalNodeCount > 0}
				<span class="rounded-xs border border-[#4c4236] bg-[#13100d]/90 px-2 py-0.5 text-[#bfb198]">
					Nodes: <strong class="text-[#ece4d3]">{discoveredNodeCount}/{totalNodeCount}</strong> Discovered
				</span>
			{/if}
		</div>

		{#if activeFilterId}
			<button
				type="button"
				onclick={onClearFilter}
				class="rounded-xs border border-[#9e7744] bg-[#2a1f14] px-2 py-0.5 text-[10px] font-medium tracking-wider text-[#f4d793] uppercase hover:bg-[#3a2b1c]"
			>
				Clear Discipline Filter ×
			</button>
		{/if}
	</div>

	<div class="grid grid-cols-3 gap-1 sm:grid-cols-5 lg:grid-cols-9">
		{#each disciplines as discipline (discipline.id)}
			{@const value = proficiencies[discipline.id] ?? 0}
			{@const stratum = getStratumForProficiency(value)}
			{@const isActive = activeFilterId === discipline.id}
			{@const mastery = masteryByDiscipline[discipline.id]}
			{@const tooltip = mastery
				? `${discipline.name} — ${formatProficiency(value)} (${formatStratumLabel(stratum)})\n• ${formatEffect(mastery.primary)}\n• ${formatEffect(mastery.secondary)}`
				: `${discipline.name} — ${formatProficiency(value)} (${formatStratumLabel(stratum)}). Click to highlight sector.`}
			<button
				type="button"
				onclick={() => onToggleFilter(discipline.id)}
				aria-pressed={isActive}
				title={tooltip}
				class="group flex items-center gap-1.5 rounded-xs border px-1.5 py-1 text-left transition-all focus:ring-1 focus:ring-[#e8c16b] focus:outline-none {isActive
					? 'border-[#f0c76e] bg-[#302215] shadow-[0_0_10px_rgba(240,199,110,0.3)]'
					: 'border-[#4d4236] bg-[#15120f]/90 hover:border-[#947244] hover:bg-[#1e1812]'}"
			>
				<span
					class="flex h-5 w-5 shrink-0 items-center justify-center rounded-xs border bg-[#0e0b08]"
					style="border-color: {discipline.accentColor}88; color: {discipline.accentColor};"
				>
					<DisciplineSigilSvg sigil={discipline.sigil} class="h-3.5 w-3.5" />
				</span>
				<div class="min-w-0 flex-1">
					<div class="truncate text-[9.5px] leading-tight font-semibold text-[#ece4d3]">
						{discipline.name}
					</div>
					<div class="flex items-baseline justify-between gap-1 text-[9px] leading-tight">
						<span class="font-mono font-semibold text-[#f1cc7a]">
							{formatProficiency(value)}
						</span>
						<span class="truncate text-[8px] text-[#a79981]">
							{formatStratumLabel(stratum)}
						</span>
					</div>
					{#if mastery}
						<div class="mt-0.5 truncate font-mono text-[8px] text-[#9b8d75]">
							{shortEffectValue(mastery.primary)} · {shortEffectValue(mastery.secondary)}
						</div>
					{/if}
				</div>
			</button>
		{/each}
	</div>
</div>
