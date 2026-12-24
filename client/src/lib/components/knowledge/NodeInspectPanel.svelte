<script lang="ts">
	import DisciplineSigilSvg from './DisciplineSigilSvg.svelte';
	import TechniqueIcon from './TechniqueIcon.svelte';
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import ParchmentNote from '#lib/components/ui/ParchmentNote.svelte';
	import { formatProficiency, formatStratumLabel } from '#lib/knowledge/evaluation.ts';
	import type {
		DisciplinePresentation,
		EvaluatedKnowledgeNode,
		TechniqueSlotKind
	} from '#lib/knowledge/types.ts';

	interface Props {
		selectedNode: EvaluatedKnowledgeNode | null;
		disciplinesById: Record<string, DisciplinePresentation>;
		feedback: string;
		feedbackKind: 'info' | 'error';
		onSelectNode: (nodeId: string) => void;
		onDiscoverTechnique: (techniqueId: string) => void;
	}

	let {
		selectedNode,
		disciplinesById,
		feedback,
		feedbackKind,
		onSelectNode,
		onDiscoverTechnique
	}: Props = $props();

	const SLOT_LABELS: Record<TechniqueSlotKind, string> = {
		one_time: 'Active',
		active: 'Active',
		passive: 'Passive',
		sustained: 'Sustained',
		reactive: 'Reactive'
	};
</script>

<aside
	aria-label="Technique inspection"
	class="fl-wood flex h-full min-h-0 flex-col border-t-2 border-[#4d4338] lg:border-t-0 lg:border-l-2"
>
	<header class="fl-iron flex items-center justify-between border-x-0 border-t-0 px-3 py-1.5">
		<span class="h-1.5 w-1.5 rotate-45 bg-[#b8924c]"></span>
		<h3 class="fl-gold-text font-display text-[11px] font-bold tracking-[0.12em] uppercase">
			TECHNIQUE INSPECTION
		</h3>
		<span class="h-1.5 w-1.5 rotate-45 bg-[#b8924c]"></span>
	</header>

	<div class="flex-1 overflow-y-auto p-3">
		{#if feedback}
			<div
				role="status"
				class="mb-2.5 rounded-xs border px-2.5 py-1.5 text-[11px] {feedbackKind === 'error'
					? 'border-red-700/80 bg-red-950/60 text-red-200'
					: 'border-[#b88b42]/80 bg-[#3a2813]/90 text-[#f4dfb4]'}"
			>
				{feedback}
			</div>
		{/if}

		{#if selectedNode}
			{@const node = selectedNode.node}
			{@const tech = selectedNode.techniques[0]?.technique}
			<div class="space-y-3">
				<LeatherWell class="p-3">
					<div class="flex items-start justify-between gap-2">
						<div class="flex min-w-0 items-center gap-2.5">
							<div
								class="shrink-0 rounded-xs border border-[#7c6544] bg-[#140f0a] p-1 shadow-[inset_0_1px_4px_rgba(0,0,0,0.85)]"
							>
								<TechniqueIcon
									techniqueId={node.id}
									lifecycle={tech?.slotKind}
									effectKind={tech?.effectKind}
									class="h-10 w-10"
								/>
							</div>
							<h4 class="font-display text-sm leading-snug font-bold text-[#f2c86b]">
								{node.name}
							</h4>
						</div>
						<span
							class="inline-flex shrink-0 items-center gap-1 rounded-xs border px-2 py-0.5 text-[10px] font-semibold tracking-wider uppercase {selectedNode.state ===
							'discovered'
								? 'border-[#d8ad56] bg-[#4c3615] text-[#f9e1a0]'
								: selectedNode.state === 'available'
									? 'border-[#d4a34a] bg-[#36260f] text-[#f3ce7a]'
									: 'border-[#5a534c] bg-[#1a1816] text-[#aea396]'}"
						>
							<DisciplineSigilSvg stateBadge={selectedNode.state} class="h-3 w-3" />
							{selectedNode.state}
						</span>
					</div>

					<div class="mt-2 flex flex-wrap gap-1.5">
						<span
							class="rounded-xs border border-[#7c6544] bg-[#211910] px-1.5 py-0.5 text-[9px] font-semibold tracking-wider text-[#ebd198] uppercase"
						>
							{formatStratumLabel(selectedNode.stratum)} · Req {formatProficiency(
								selectedNode.requiredProficiency
							)}
						</span>
						{#if tech}
							<span
								class="rounded-xs border border-[#6e5b42] bg-[#241c13] px-1.5 py-0.5 text-[9px] font-semibold tracking-wider text-[#dfd0b4] uppercase"
							>
								{SLOT_LABELS[tech.slotKind]}
							</span>
							<span
								class="rounded-xs border border-[#564733] bg-[#1c1610] px-1.5 py-0.5 text-[9px] font-semibold tracking-wider text-[#c7b38b] uppercase"
							>
								Cap: {tech.globalCost}
							</span>
							{#if tech.resourceCost && tech.resource !== 'none'}
								<span
									class="rounded-xs border border-[#4c4236] bg-[#18130e] px-1.5 py-0.5 text-[9px] font-semibold tracking-wider text-[#bfb198] uppercase"
								>
									{tech.resourceCost}
									{tech.resource}
								</span>
							{/if}
							{#if tech.cooldownMs && tech.cooldownMs > 0}
								<span
									class="rounded-xs border border-[#4c4236] bg-[#18130e] px-1.5 py-0.5 text-[9px] font-semibold tracking-wider text-[#bfb198] uppercase"
								>
									{(tech.cooldownMs / 1000).toFixed(1)}s CD
								</span>
							{/if}
						{/if}
						{#each node.disciplineIds as dId (dId)}
							{@const disc = disciplinesById[dId]}
							{#if disc}
								<span
									class="inline-flex items-center gap-1 rounded-xs border bg-[#120e0b] px-1.5 py-0.5 text-[10px] text-[#e6dac3]"
									style="border-color: {disc.accentColor}88;"
								>
									<span style="color: {disc.accentColor};">
										<DisciplineSigilSvg sigil={disc.sigil} class="h-3 w-3" />
									</span>
									{disc.name}
								</span>
							{/if}
						{/each}
					</div>

					<ParchmentNote class="mt-2.5 px-3 py-2 text-[11px]">
						<p class="font-semibold text-[#2b1a0a]">{node.shortSummary}</p>
						<p class="mt-1 text-[#3a2613]">{node.description}</p>
						{#if tech?.effectSummary}
							<p class="mt-1.5 border-t border-[#bfa782]/60 pt-1 text-[10.5px] text-[#4b3117]">
								{tech.effectSummary}
							</p>
						{/if}
					</ParchmentNote>

					{#if tech?.requiredWeaponDisciplines && tech.requiredWeaponDisciplines.length > 0}
						<div class="mt-2 text-[10px] text-[#c7b38b]">
							Requires weapon:
							<span class="font-semibold text-[#f3dfb0]">
								{tech.requiredWeaponDisciplines
									.map((id) => disciplinesById[id]?.name ?? id)
									.join(', ')}
							</span>
						</div>
					{/if}
				</LeatherWell>

				<LeatherWell class="p-3 text-xs">
					<h5
						class="mb-1.5 border-b border-[#4c3826] pb-1 font-display text-[10px] font-bold tracking-[0.12em] text-[#d9b879] uppercase"
					>
						Discovery Requirements
					</h5>

					<ul class="space-y-1">
						{#each selectedNode.disciplineRequirements as req (req.disciplineId)}
							<li
								class="flex items-center justify-between gap-2 rounded-xs border px-2 py-1 text-[11px] {req.met
									? 'border-[#5a6646] bg-[#171d12]'
									: 'border-[#6d423a] bg-[#211412]'}"
							>
								<span class="truncate text-[#e6dac3]">{req.disciplineName}</span>
								<span class="shrink-0 font-mono text-[10px]">
									<span class={req.met ? 'text-emerald-300' : 'text-red-300'}>
										{formatProficiency(req.currentProficiency)}
									</span>
									<span class="text-[#8d806c]">
										/ {formatProficiency(req.requiredProficiency)}
									</span>
								</span>
							</li>
						{/each}
					</ul>

					{#if selectedNode.nodePrerequisites.length > 0}
						<div class="mt-2.5">
							<div class="mb-1 text-[10px] font-semibold tracking-wider text-[#c5b59a] uppercase">
								Prerequisites
							</div>
							<ul class="space-y-1">
								{#each selectedNode.nodePrerequisites as prereq (prereq.nodeId)}
									<li>
										<button
											type="button"
											onclick={() => onSelectNode(prereq.nodeId)}
											class="flex w-full items-center justify-between gap-2 rounded-xs border px-2 py-1 text-left text-[11px] {prereq.discovered
												? 'border-[#8f6f35] bg-[#261c10] text-[#f3dfb0]'
												: 'border-[#5c463c] bg-[#1d1513] text-[#d0c3b0]'}"
										>
											<span class="truncate">{prereq.nodeName}</span>
											<span
												class="shrink-0 text-[9px] font-semibold uppercase {prereq.discovered
													? 'text-emerald-300'
													: 'text-amber-300'}"
											>
												{prereq.discovered ? 'Known' : 'Missing'}
											</span>
										</button>
									</li>
								{/each}
							</ul>
						</div>
					{/if}

					<div class="mt-3 border-t border-[#4c3826] pt-2.5">
						{#if selectedNode.state === 'available'}
							<MetalButton
								variant="brass"
								size="sm"
								fullWidth
								onclick={() => onDiscoverTechnique(node.id)}
							>
								Discover Technique
							</MetalButton>
						{:else if selectedNode.state === 'discovered'}
							<div
								class="flex items-center gap-1.5 rounded-xs border border-[#9d7a39] bg-[#2a1f10] px-2.5 py-2 font-display text-[10px] text-[#f2dba4] uppercase"
							>
								<DisciplineSigilSvg stateBadge="discovered" class="h-3.5 w-3.5" />
								Technique Discovered
							</div>
						{:else}
							<p class="text-[11px] text-[#d8b8af]">
								Meet all proficiency and prerequisite requirements above to discover this technique.
							</p>
						{/if}
					</div>
				</LeatherWell>
			</div>
		{:else}
			<div class="flex h-full flex-col items-center justify-center p-6 text-center">
				<p class="font-display text-xs tracking-wider text-[#d4ab62] uppercase">
					Select a Technique
				</p>
				<p class="mt-1.5 text-[11px] text-[#a79981]">
					Click any technique node on the wheel to inspect its requirements and discover it.
				</p>
			</div>
		{/if}
	</div>
</aside>
