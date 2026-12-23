<script lang="ts">
	import DisciplineSigilSvg from './DisciplineSigilSvg.svelte';
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import ParchmentNote from '#lib/components/ui/ParchmentNote.svelte';
	import { formatProficiency, formatStratumLabel } from '#lib/knowledge/evaluation.ts';
	import type {
		DisciplinePresentation,
		DisciplineSeamPresentation,
		EvaluatedKnowledgeNode,
		TechniqueSlotKind
	} from '#lib/knowledge/types.ts';

	interface Props {
		selectedNode: EvaluatedKnowledgeNode | null;
		selectedSeam?: DisciplineSeamPresentation | null;
		disciplinesById: Record<string, DisciplinePresentation>;
		nodeNamesById: Record<string, string>;
		feedback: string;
		feedbackKind: 'info' | 'error';
		onSelectNode: (nodeId: string) => void;
		onDiscoverNode: (nodeId: string) => void;
		onDiscoverTechnique: (techniqueId: string) => void;
	}

	let {
		selectedNode,
		selectedSeam = null,
		disciplinesById,
		nodeNamesById,
		feedback,
		feedbackKind,
		onSelectNode,
		onDiscoverNode,
		onDiscoverTechnique
	}: Props = $props();

	const SLOT_KIND_LABELS: Record<TechniqueSlotKind, string> = {
		one_time: 'One-Time',
		active: 'Active',
		passive: 'Passive Slot',
		sustained: 'Sustained',
		reactive: 'Reactive'
	};
</script>

<aside
	aria-label="Knowledge node inspection"
	class="fl-wood flex h-full min-h-0 flex-col border-t-2 border-[#4d4338] lg:border-t-0 lg:border-l-2"
>
	<header class="fl-iron flex items-center justify-between border-x-0 border-t-0 px-3 py-1.5">
		<span class="h-1.5 w-1.5 rotate-45 bg-[#b8924c]"></span>
		<h3 class="fl-gold-text font-display text-[11px] font-bold tracking-[0.12em] uppercase">
			NODE INSPECTION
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
			<div class="space-y-3">
				<!-- Node Header & State -->
				<LeatherWell class="p-3">
					<div class="flex items-start justify-between gap-2">
						<h4 class="font-display text-sm leading-snug font-bold text-[#f2c86b]">
							{node.name}
						</h4>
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
							{formatStratumLabel(selectedNode.stratum)}{selectedNode.state === 'pending'
								? ' · Pending Design'
								: ` · Req ${formatProficiency(selectedNode.requiredProficiency)}`}
						</span>
						{#if node.isPassive}
							<span
								class="rounded-xs border border-[#8e749e] bg-[#231b29] px-1.5 py-0.5 text-[9px] font-semibold tracking-wider text-[#dfd0ea] uppercase"
							>
								Passive (P)
							</span>
						{/if}
						{#if selectedNode.isHybrid}
							<span
								class="rounded-xs border border-[#9e7744]/80 bg-[#2a1f14] px-1.5 py-0.5 text-[9px] font-semibold tracking-wider text-[#ecc980] uppercase"
							>
								Hybrid Node
							</span>
						{/if}
						{#if selectedSeam}
							<span
								class="rounded-xs border border-[#b5873e]/80 bg-[#322312] px-1.5 py-0.5 text-[9px] font-semibold tracking-wide text-[#f2d084]"
								title={selectedSeam.theme}
							>
								Seam: {selectedSeam.archetypeName}
							</span>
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
					</ParchmentNote>
				</LeatherWell>

				<!-- Discovery Requirements (Explicitly Separated) -->
				<LeatherWell class="p-3 text-xs">
					<h5
						class="mb-1 border-b border-[#4c3826] pb-1 font-display text-[10px] font-bold tracking-[0.12em] text-[#d9b879] uppercase"
					>
						Discovery Requirements
					</h5>
					<p class="mb-2 text-[10px] text-[#9e9079] italic">
						Discovery requirements only — not specialization costs or technique allocations.
					</p>

					<!-- 1. Discipline Proficiency Requirements -->
					<div>
						<div class="mb-1 text-[10px] font-semibold tracking-wider text-[#c5b59a] uppercase">
							Discipline Proficiency
						</div>
						{#if selectedNode.disciplineRequirements.length === 0}
							<p class="text-[11px] text-[#9e9079] italic">No discipline threshold required.</p>
						{:else}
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
											{#if !req.met}
												<span class="ml-1 text-red-300">
													(+{formatProficiency(req.missingTenths)})
												</span>
											{/if}
										</span>
									</li>
								{/each}
							</ul>
						{/if}
					</div>

					<!-- 2. Prerequisite Knowledge Nodes -->
					<div class="mt-3">
						<div class="mb-1 text-[10px] font-semibold tracking-wider text-[#c5b59a] uppercase">
							Prerequisite Knowledge Nodes
						</div>
						{#if selectedNode.nodePrerequisites.length === 0}
							<p class="text-[11px] text-[#9e9079] italic">No prerequisite nodes required.</p>
						{:else}
							<ul class="space-y-1">
								{#each selectedNode.nodePrerequisites as prereq (prereq.nodeId)}
									<li>
										<button
											type="button"
											onclick={() => onSelectNode(prereq.nodeId)}
											class="flex w-full items-center justify-between gap-2 rounded-xs border px-2 py-1 text-left text-[11px] transition-colors {prereq.discovered
												? 'border-[#8f6f35] bg-[#261c10] text-[#f3dfb0] hover:border-[#d4ab62]'
												: 'border-[#5c463c] bg-[#1d1513] text-[#d0c3b0] hover:border-[#9e7744]'}"
										>
											<span class="truncate underline-offset-2 hover:underline">
												{prereq.nodeName}
											</span>
											<span
												class="shrink-0 text-[10px] font-semibold uppercase {prereq.discovered
													? 'text-emerald-300'
													: 'text-amber-300'}"
											>
												{prereq.discovered ? 'Discovered' : 'Missing'}
											</span>
										</button>
									</li>
								{/each}
							</ul>
						{/if}
					</div>

					<!-- State Action / Feedback -->
					<div class="mt-3 border-t border-[#4c3826] pt-2.5">
						{#if selectedNode.state === 'pending'}
							<div
								class="rounded-xs border border-[#7c6544] bg-[#221b14] px-2.5 py-2 text-[11px] text-[#dfc79f]"
							>
								<strong class="block font-display text-[10px] tracking-wider uppercase">
									Pending Design
								</strong>
								<p class="mt-1 text-[10px]">
									This structural slot is reserved for the Unarmed / Defense replacement redesign.
									It cannot be discovered until finalized.
								</p>
							</div>
						{:else if selectedNode.state === 'available'}
							<MetalButton
								variant="brass"
								size="sm"
								fullWidth
								onclick={() => onDiscoverNode(node.id)}
							>
								Discover Knowledge Node
							</MetalButton>
							<p class="mt-1.5 text-center text-[10px] text-[#a5967e] italic">
								Permanent discovery validated and persisted by the server.
							</p>
						{:else if selectedNode.state === 'locked'}
							<div
								class="rounded-xs border border-[#5d423b] bg-[#1d1311] px-2.5 py-2 text-[11px] text-[#d8b8af]"
							>
								<strong class="block font-display text-[10px] tracking-wider uppercase">
									Requirements Not Yet Met
								</strong>
								<ul class="mt-1 list-disc space-y-0.5 pl-4 text-[10px]">
									{#each selectedNode.missingDisciplineRequirements as miss (miss.disciplineId)}
										<li>
											Reach {miss.disciplineName}
											{formatProficiency(miss.requiredProficiency)} (need +{formatProficiency(
												miss.missingTenths
											)})
										</li>
									{/each}
									{#each selectedNode.missingNodePrerequisites as miss (miss.nodeId)}
										<li>Discover prerequisite node: {miss.nodeName}</li>
									{/each}
								</ul>
							</div>
						{:else}
							<div
								class="rounded-xs border border-[#9d7a39] bg-[#2a1f10] px-2.5 py-2 text-[11px] text-[#f2dba4]"
							>
								<div class="flex items-center gap-1.5 font-display text-[10px] uppercase">
									<DisciplineSigilSvg stateBadge="discovered" class="h-3.5 w-3.5" />
									Knowledge Discovered
								</div>
								{#if selectedNode.outgoingNodeIds.length > 0}
									<div class="mt-1.5">
										<span class="text-[10px] text-[#c7b698]">Leads toward:</span>
										<div class="mt-1 flex flex-wrap gap-1">
											{#each selectedNode.outgoingNodeIds as nextId (nextId)}
												<button
													type="button"
													onclick={() => onSelectNode(nextId)}
													class="rounded-xs border border-[#6e5534] bg-[#19130c] px-1.5 py-0.5 text-[10px] text-[#e7cf98] hover:border-[#d4ab62]"
												>
													{nodeNamesById[nextId] ?? nextId} →
												</button>
											{/each}
										</div>
									</div>
								{/if}
							</div>
						{/if}
					</div>
				</LeatherWell>

				<!-- Associated Techniques (Independent Entity Previews) -->
				<LeatherWell class="p-3 text-xs">
					<h5
						class="mb-1 border-b border-[#4c3826] pb-1 font-display text-[10px] font-bold tracking-[0.12em] text-[#d9b879] uppercase"
					>
						Techniques Made Available ({selectedNode.techniques.length})
					</h5>
					<p class="mb-2 text-[10px] leading-relaxed text-[#a89a84] italic">
						Techniques are separate from knowledge nodes and carry independent proficiency checks.
						Discovery does not equip a technique (specialization loadouts are managed separately at
						a Place of Contemplation).
					</p>

					{#if selectedNode.techniques.length === 0}
						<p class="text-[11px] text-[#9e9079] italic">
							This node grants foundational knowledge or unlocks deeper paths without directly
							exposing a technique.
						</p>
					{:else}
						<div class="space-y-2.5">
							{#each selectedNode.techniques as preview (preview.technique.id)}
								{@const tech = preview.technique}
								{@const otherSources = preview.sourceNodeIds.filter((id) => id !== node.id)}
								<div class="rounded-xs border border-[#5a452f] bg-[#16110c] p-2.5">
									<div class="flex items-start justify-between gap-2">
										<div>
											<div class="font-display text-xs font-bold text-[#f2d086]">
												{tech.name}
											</div>
											<div class="mt-0.5 flex flex-wrap gap-1 text-[9px] uppercase">
												<span
													class="rounded-xs border border-[#6e5b42] bg-[#241c13] px-1.5 py-0.5 text-[#dfd0b4]"
												>
													{SLOT_KIND_LABELS[tech.slotKind]}
												</span>
												<span
													class="rounded-xs border border-[#564733] bg-[#1c1610] px-1.5 py-0.5 text-[#c7b38b]"
												>
													Global Cost: {tech.globalCost}
												</span>
											</div>
										</div>
										<span
											class="shrink-0 rounded-xs border px-1.5 py-0.5 text-[9px] font-semibold uppercase {preview.discovered
												? 'border-[#b88f3d] bg-[#3f2d12] text-[#f7dda0]'
												: 'border-[#544c43] bg-[#1d1a18] text-[#aba092]'}"
										>
											{preview.discovered ? 'Discovered' : 'Undiscovered'}
										</span>
									</div>

									<p class="mt-1.5 text-[11px] leading-relaxed text-[#cbbca3]">
										{tech.description}
									</p>

									<!-- Independent Technique Proficiency Requirements -->
									<div class="mt-2 border-t border-[#3b2e21] pt-1.5">
										<div
											class="mb-1 text-[9px] font-semibold tracking-wider text-[#b5a488] uppercase"
										>
											Technique Requirements (Independent Check)
										</div>
										<ul class="space-y-0.5">
											{#each preview.disciplineRequirements as req (req.disciplineId)}
												<li class="flex justify-between gap-2 text-[10px]">
													<span class="text-[#d9cbb2]">{req.disciplineName}</span>
													<span class="font-mono {req.met ? 'text-emerald-300' : 'text-red-300'}">
														{formatProficiency(req.currentProficiency)} / {formatProficiency(
															req.requiredProficiency
														)}
													</span>
												</li>
											{/each}
										</ul>
									</div>

									{#if tech.disciplineAllocations.length > 0}
										<div class="mt-1.5 text-[9px] text-[#9f917a]">
											Preview Allocations:
											{tech.disciplineAllocations
												.map(
													(a) =>
														`${disciplinesById[a.disciplineId]?.name ?? a.disciplineId} ${a.amount}`
												)
												.join(' · ')}
										</div>
									{/if}

									{#if otherSources.length > 0}
										<div class="mt-1.5 flex flex-wrap items-center gap-1 text-[10px]">
											<span class="text-[#a8987e]">Also available via:</span>
											{#each otherSources as sourceId (sourceId)}
												<button
													type="button"
													onclick={() => onSelectNode(sourceId)}
													class="rounded-xs border border-[#6e5534] bg-[#21180f] px-1.5 py-0.5 text-[9px] text-[#e8cf95] hover:border-[#d4ab62]"
												>
													{nodeNamesById[sourceId] ?? sourceId}
												</button>
											{/each}
										</div>
									{/if}

									{#if selectedNode.state === 'discovered' && !preview.discovered && preview.allProficiencyRequirementsMet}
										<div class="mt-2">
											<MetalButton
												variant="iron"
												size="sm"
												fullWidth
												onclick={() => onDiscoverTechnique(tech.id)}
											>
												Discover Technique
											</MetalButton>
										</div>
									{/if}
								</div>
							{/each}
						</div>
					{/if}
				</LeatherWell>
			</div>
		{:else}
			<div class="flex h-full flex-col items-center justify-center p-6 text-center">
				<p class="font-display text-xs tracking-wider text-[#d4ab62] uppercase">Select a Node</p>
				<p class="mt-1.5 text-[11px] text-[#a79981]">
					Click any knowledge node on the atlas to inspect its prerequisites, discipline thresholds,
					and associated techniques.
				</p>
			</div>
		{/if}
	</div>
</aside>
