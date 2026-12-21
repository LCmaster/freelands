<script lang="ts">
	import DisciplineSigilSvg from './DisciplineSigilSvg.svelte';
	import {
		formatProficiency,
		formatStratumLabel,
		getStratumForProficiency
	} from '#lib/knowledge/evaluation.ts';
	import type {
		DisciplinePresentation,
		Stratum,
		ThematicTriadPresentation
	} from '#lib/knowledge/types.ts';

	interface Props {
		disciplines: DisciplinePresentation[];
		triads: ThematicTriadPresentation[];
		proficiencies: Record<string, number>;
		activeFilterId: string | null;
		highestStratum: Stratum;
		globalCapacity: number;
		discoveredNodeCount: number;
		totalNodeCount: number;
		onToggleFilter: (disciplineId: string) => void;
		onClearFilter: () => void;
	}

	let {
		disciplines,
		triads,
		proficiencies,
		activeFilterId,
		highestStratum,
		globalCapacity,
		discoveredNodeCount,
		totalNodeCount,
		onToggleFilter,
		onClearFilter
	}: Props = $props();

	let disciplinesById = $derived.by(() => {
		const map: Record<string, DisciplinePresentation> = {};
		for (const d of disciplines) {
			map[d.id] = d;
		}
		return map;
	});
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
				title="Global specialization capacity derived from highest Stratum reached (loadout management is not part of this preview)."
			>
				Global Capacity: <strong class="text-[#f3d48c]">{globalCapacity}</strong>
			</span>
			<span class="rounded-xs border border-[#4c4236] bg-[#13100d]/90 px-2 py-0.5 text-[#bfb198]">
				Nodes: <strong class="text-[#ece4d3]">{discoveredNodeCount}/{totalNodeCount}</strong> Discovered
			</span>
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

	<div class="grid grid-cols-1 gap-2 lg:grid-cols-3">
		{#each triads as triad (triad.id)}
			<div
				class="rounded-xs border bg-[#120f0c]/65 p-1"
				style="border-color: {triad.accentColor}44;"
			>
				<div
					class="mb-1 flex items-center justify-between px-1 text-[9px] font-semibold tracking-[0.12em] uppercase"
					style="color: {triad.accentColor};"
				>
					<span>{triad.name}</span>
				</div>
				<div class="grid grid-cols-3 gap-1">
					{#each triad.disciplineIds as dId (dId)}
						{@const discipline = disciplinesById[dId]}
						{#if discipline}
							{@const value = proficiencies[discipline.id] ?? 0}
							{@const stratum = getStratumForProficiency(value)}
							{@const isActive = activeFilterId === discipline.id}
							<button
								type="button"
								onclick={() => onToggleFilter(discipline.id)}
								aria-pressed={isActive}
								title={`${discipline.name} — ${formatProficiency(value)} (${formatStratumLabel(stratum)}). Click to highlight sector.`}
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
										<span class="truncate text-[8.5px] text-[#a79981]">
											{formatStratumLabel(stratum)}
										</span>
									</div>
								</div>
							</button>
						{/if}
					{/each}
				</div>
			</div>
		{/each}
	</div>
</div>
