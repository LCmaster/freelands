<script lang="ts">
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import TechniqueIcon from './TechniqueIcon.svelte';
	import { formatProficiency } from '#lib/knowledge/evaluation.ts';
	import type {
		DisciplinePresentation,
		TechniqueReference,
		TechniqueSlotKind
	} from '#lib/knowledge/types.ts';
	import type { EquippedTechniqueStatusSnapshot } from '#lib/protocol/index.ts';

	interface Props {
		techniquesById: Record<string, TechniqueReference>;
		disciplinesById: Record<string, DisciplinePresentation>;
		proficiencies: Record<string, number>;
		globalCapacity: number;
		discoveredTechniqueIds: string[];
		equippedLoadout: string[];
		equippedStatus: EquippedTechniqueStatusSnapshot[];
		atPlaceOfContemplation: boolean;
		feedback: string;
		feedbackKind: 'info' | 'error';
		onSaveLoadout: (techniqueIds: string[]) => void;
		onToggleTechnique: (techniqueId: string, active: boolean) => void;
	}

	let {
		techniquesById,
		disciplinesById,
		proficiencies,
		globalCapacity,
		discoveredTechniqueIds,
		equippedLoadout,
		equippedStatus,
		atPlaceOfContemplation,
		feedback,
		feedbackKind,
		onSaveLoadout,
		onToggleTechnique
	}: Props = $props();

	let draftLoadout = $derived<string[]>([...equippedLoadout]);

	const SLOT_LABELS: Record<TechniqueSlotKind, string> = {
		one_time: 'Active',
		active: 'Active',
		passive: 'Passive',
		sustained: 'Sustained',
		reactive: 'Reactive'
	};

	let statusByTech = $derived.by(() => {
		const map: Record<string, EquippedTechniqueStatusSnapshot> = {};
		for (const s of equippedStatus) {
			map[s.technique_id] = s;
		}
		return map;
	});

	let draftGlobalUsed = $derived.by(() => {
		let total = 0;
		for (const id of draftLoadout) {
			total += techniquesById[id]?.globalCost ?? 0;
		}
		return total;
	});

	let draftAllocations = $derived.by(() => {
		const totals: Record<string, number> = {};
		for (const id of draftLoadout) {
			const tech = techniquesById[id];
			if (!tech) continue;
			for (const alloc of tech.disciplineAllocations) {
				totals[alloc.disciplineId] = (totals[alloc.disciplineId] ?? 0) + alloc.amount;
			}
		}
		return totals;
	});

	let hasDraftChanges = $derived(
		draftLoadout.length !== equippedLoadout.length ||
			draftLoadout.some((id, idx) => id !== equippedLoadout[idx])
	);

	let hasValidationIssue = $derived.by(() => {
		if (draftLoadout.length > 5) return true;
		if (draftGlobalUsed > globalCapacity) return true;
		for (const [dId, amt] of Object.entries(draftAllocations)) {
			if (amt > (proficiencies[dId] ?? 0)) return true;
		}
		for (const id of draftLoadout) {
			const tech = techniquesById[id];
			if (!tech) return true;
			for (const req of tech.proficiencyRequirements) {
				if ((proficiencies[req.disciplineId] ?? 0) < req.minProficiency) return true;
			}
		}
		return false;
	});

	function addToDraft(techId: string) {
		if (draftLoadout.includes(techId) || draftLoadout.length >= 5) return;
		draftLoadout = [...draftLoadout, techId];
	}

	function removeFromDraft(techId: string) {
		draftLoadout = draftLoadout.filter((id) => id !== techId);
	}

	function resetDraft() {
		draftLoadout = [...equippedLoadout];
	}
</script>

<div class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-3">
	<div
		class="rounded-xs border px-3 py-2 text-xs {atPlaceOfContemplation
			? 'border-emerald-600/70 bg-emerald-950/50 text-emerald-200'
			: 'border-amber-700/70 bg-amber-950/50 text-amber-200'}"
	>
		{#if atPlaceOfContemplation}
			<strong>At a Place of Contemplation:</strong> Save your 5-slot loadout atomically below.
		{:else}
			<strong>Not at a Place of Contemplation:</strong> Visit the Hall of Contemplation in Town Square
			and stand beside the Knowledge Astrolabe to change your equipped techniques.
		{/if}
	</div>

	{#if feedback}
		<div
			role="status"
			class="rounded-xs border px-3 py-2 text-xs {feedbackKind === 'error'
				? 'border-red-700/80 bg-red-950/60 text-red-200'
				: 'border-[#b88b42]/80 bg-[#3a2813]/90 text-[#f4dfb4]'}"
		>
			{feedback}
		</div>
	{/if}

	<div class="grid grid-cols-1 gap-3 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
		<LeatherWell class="p-3 text-xs">
			<div class="mb-2 flex items-center justify-between border-b border-[#4c3826] pb-1.5">
				<h4 class="font-display text-[11px] font-bold tracking-[0.12em] text-[#f2c86b] uppercase">
					Equipped Loadout ({draftLoadout.length} / 5)
				</h4>
				<span
					class="font-mono text-[11px] {draftGlobalUsed > globalCapacity
						? 'text-red-300'
						: 'text-[#e5cf9a]'}"
				>
					Capacity: {draftGlobalUsed} / {globalCapacity}
				</span>
			</div>

			{#if Object.keys(draftAllocations).length > 0}
				<div class="mb-3 flex flex-wrap gap-1.5">
					{#each Object.entries(draftAllocations) as [dId, amt] (dId)}
						{@const cur = proficiencies[dId] ?? 0}
						<span
							class="rounded-xs border px-2 py-0.5 font-mono text-[10px] {amt > cur
								? 'border-red-600/70 bg-red-950/50 text-red-200'
								: 'border-[#5a452f] bg-[#16110c] text-[#d9cbb2]'}"
						>
							{disciplinesById[dId]?.name ?? dId}: {formatProficiency(amt)} / {formatProficiency(
								cur
							)}
						</span>
					{/each}
				</div>
			{/if}

			{#if draftLoadout.length === 0}
				<p class="py-4 text-center text-[11px] text-[#9e9079] italic">
					No techniques equipped. Equip discovered techniques from the right column.
				</p>
			{:else}
				<div class="space-y-2">
					{#each draftLoadout as techId (techId)}
						{@const tech = techniquesById[techId]}
						{@const status = statusByTech[techId]}
						{@const isCommitted = equippedLoadout.includes(techId)}
						<div class="rounded-xs border border-[#5a452f] bg-[#16110c] p-2.5">
							<div class="flex items-start justify-between gap-2">
								<div class="flex min-w-0 items-start gap-2.5">
									<div
										class="shrink-0 rounded-xs border border-[#6e563a] bg-[#0f0b07] p-0.5 shadow-[inset_0_1px_3px_rgba(0,0,0,0.85)]"
									>
										<TechniqueIcon
											techniqueId={techId}
											lifecycle={tech?.slotKind}
											effectKind={tech?.effectKind}
											class="h-9 w-9"
										/>
									</div>
									<div class="min-w-0">
										<div class="font-display text-xs font-bold text-[#f2d086]">
											{tech?.name ?? techId}
										</div>
										{#if tech}
											<p class="mt-0.5 text-[10px] text-[#b9ab92]">
												{tech.effectSummary || tech.description}
											</p>
											<div class="mt-1 flex flex-wrap gap-1 text-[9px] uppercase">
												<span
													class="rounded-xs border border-[#6e5b42] bg-[#241c13] px-1.5 py-0.5 text-[#dfd0b4]"
												>
													{SLOT_LABELS[tech.slotKind]}
												</span>
												<span
													class="rounded-xs border border-[#564733] bg-[#1c1610] px-1.5 py-0.5 text-[#c7b38b]"
												>
													Cap: {tech.globalCost}
												</span>
												{#if isCommitted && status && !status.usable}
													<span
														class="rounded-xs border border-amber-600/80 bg-amber-950/70 px-1.5 py-0.5 text-amber-200"
													>
														{status.unavailable_reason ?? 'Incompatible weapon'}
													</span>
												{/if}
											</div>
										{/if}
									</div>
								</div>
								<div class="flex shrink-0 items-center gap-1.5">
									{#if isCommitted && tech?.slotKind === 'sustained'}
										{@const isActive = Boolean(status?.sustained_active)}
										<MetalButton
											variant="iron"
											size="sm"
											disabled={!isActive && status !== undefined && !status.usable}
											onclick={() => onToggleTechnique(techId, !isActive)}
										>
											{isActive ? 'Deactivate' : 'Activate'}
										</MetalButton>
									{/if}
									<MetalButton variant="crimson" size="sm" onclick={() => removeFromDraft(techId)}>
										Remove
									</MetalButton>
								</div>
							</div>
						</div>
					{/each}
				</div>
			{/if}

			<div class="mt-3 flex flex-wrap gap-2 border-t border-[#4c3826] pt-2.5">
				<MetalButton
					variant="brass"
					size="sm"
					disabled={!atPlaceOfContemplation || !hasDraftChanges || hasValidationIssue}
					onclick={() => onSaveLoadout(draftLoadout)}
				>
					Save Loadout
				</MetalButton>
				<MetalButton variant="iron" size="sm" disabled={!hasDraftChanges} onclick={resetDraft}>
					Reset
				</MetalButton>
			</div>
		</LeatherWell>

		<LeatherWell class="p-3 text-xs">
			<h4
				class="mb-2 border-b border-[#4c3826] pb-1.5 font-display text-[11px] font-bold tracking-[0.12em] text-[#f2c86b] uppercase"
			>
				Discovered Techniques ({discoveredTechniqueIds.length})
			</h4>

			{#if discoveredTechniqueIds.length === 0}
				<p class="py-4 text-center text-[11px] text-[#9e9079] italic">
					No techniques discovered yet. Discover techniques on the Knowledge Graph tab.
				</p>
			{:else}
				<div class="space-y-2">
					{#each discoveredTechniqueIds as techId (techId)}
						{@const tech = techniquesById[techId]}
						{@const inDraft = draftLoadout.includes(techId)}
						<div class="rounded-xs border border-[#4d4236] bg-[#14100c] p-2.5">
							<div class="flex items-start justify-between gap-2">
								<div class="flex min-w-0 items-start gap-2.5">
									<div
										class="shrink-0 rounded-xs border border-[#5c4a35] bg-[#0f0b07] p-0.5 shadow-[inset_0_1px_3px_rgba(0,0,0,0.85)]"
									>
										<TechniqueIcon
											techniqueId={techId}
											lifecycle={tech?.slotKind}
											effectKind={tech?.effectKind}
											class="h-9 w-9"
										/>
									</div>
									<div class="min-w-0">
										<div class="font-display text-xs font-bold text-[#ece4d3]">
											{tech?.name ?? techId}
										</div>
										{#if tech}
											<p class="mt-0.5 text-[10px] leading-relaxed text-[#b9ab92]">
												{tech.effectSummary || tech.description}
											</p>
											<div class="mt-1 flex flex-wrap gap-1.5 text-[9px] text-[#c7b38b]">
												<span>Cap: {tech.globalCost}</span>
												{#if tech.resourceCost && tech.resource !== 'none'}
													<span>· {tech.resourceCost} {tech.resource}</span>
												{/if}
												{#if tech.cooldownMs}
													<span>· {(tech.cooldownMs / 1000).toFixed(0)}s CD</span>
												{/if}
											</div>
										{/if}
									</div>
								</div>
								<MetalButton
									variant="iron"
									size="sm"
									disabled={inDraft || draftLoadout.length >= 5}
									onclick={() => addToDraft(techId)}
								>
									{inDraft ? 'Slotted' : 'Equip'}
								</MetalButton>
							</div>
						</div>
					{/each}
				</div>
			{/if}
		</LeatherWell>
	</div>
</div>
