<script lang="ts">
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import OrnamentDivider from '#lib/components/ui/OrnamentDivider.svelte';
	import TimberPanel from '#lib/components/ui/TimberPanel.svelte';
	import type { QuestEntrySnapshot } from '#lib/protocol/index.ts';

	interface Props {
		open: boolean;
		quests: QuestEntrySnapshot[];
		disabled?: boolean;
		onComplete: (questId: string) => void;
		onAbandon: (questId: string) => void;
		onClose: () => void;
	}

	let { open, quests, disabled = false, onComplete, onAbandon, onClose }: Props = $props();

	let activeQuests = $derived(quests.filter((q) => q.status === 'active'));
	let completedQuests = $derived(quests.filter((q) => q.status === 'completed'));
</script>

{#if open}
	<aside aria-label="Quest log" class="fixed top-16 right-3 z-30 w-96 max-w-[calc(100vw-1.5rem)]">
		<TimberPanel class="p-2.5 shadow-[0_12px_32px_rgba(0,0,0,0.85)]">
			<LeatherWell class="p-3 text-xs text-[#ece4d3]">
				<div class="flex max-h-[calc(100vh-8rem)] flex-col gap-3 overflow-y-auto">
					<div class="flex items-center justify-between gap-2">
						<OrnamentDivider label="Quest Log" as="h2" />
						<MetalButton variant="iron" size="sm" onclick={onClose}>Close</MetalButton>
					</div>

					{#if activeQuests.length === 0 && completedQuests.length === 0}
						<p
							class="rounded-xs border border-[#4c3422] bg-[#14100d]/70 px-3 py-4 text-center text-[12px] text-[#b8aa90]"
						>
							No quests recorded yet.
						</p>
					{/if}

					{#if activeQuests.length > 0}
						<section class="flex flex-col gap-2" aria-label="Active quests">
							<h3 class="text-[10px] font-semibold tracking-widest text-[#e8c67e] uppercase">
								Active ({activeQuests.length})
							</h3>
							{#each activeQuests as quest (quest.quest_id)}
								<article
									class="flex flex-col gap-2 rounded-xs border border-[#6e4d1e]/80 bg-[#1a130e]/90 p-2.5"
								>
									<div class="flex items-start justify-between gap-2">
										<h4 class="font-display text-[13px] font-semibold text-[#f4dfb4]">
											{quest.title}
										</h4>
										{#if quest.can_complete}
											<span
												class="shrink-0 rounded-xs border border-emerald-500/60 bg-emerald-950/70 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-300 uppercase"
											>
												Ready
											</span>
										{:else if quest.objectives.length > 0 && quest.objectives.every((o) => o.completed)}
											<span
												class="shrink-0 rounded-xs border border-[#d6ab56]/60 bg-[#3a2811]/80 px-1.5 py-0.5 text-[10px] font-semibold text-[#f0cf86] uppercase"
											>
												Return to NPC
											</span>
										{/if}
									</div>
									<p class="text-[11px] leading-relaxed text-[#cfc2a9]">
										{quest.description}
									</p>
									<ul class="flex flex-col gap-1 border-t border-[#4c3422]/70 pt-1.5">
										{#each quest.objectives as obj (obj.id)}
											<li class="flex items-center justify-between gap-2 text-[11px]">
												<span
													class={obj.completed ? 'text-emerald-300 line-through' : 'text-[#ece4d3]'}
												>
													{obj.description}
												</span>
												<span
													class="shrink-0 font-mono text-[11px] {obj.completed
														? 'text-emerald-300'
														: 'text-[#e8c67e]'}"
												>
													{obj.current} / {obj.required}
												</span>
											</li>
										{/each}
									</ul>
									{#if quest.rewards.length > 0}
										<div class="border-t border-[#4c3422]/70 pt-1.5 text-[11px] text-[#cfc2a9]">
											<span class="font-semibold text-[#e8c67e]">Rewards:</span>
											{quest.rewards.map((r) => `${r.quantity}× ${r.name}`).join(', ')}
										</div>
									{/if}
									<div class="flex justify-end gap-1.5 pt-0.5">
										{#if quest.can_complete}
											<MetalButton
												variant="brass"
												size="sm"
												{disabled}
												onclick={() => onComplete(quest.quest_id)}
											>
												Turn In
											</MetalButton>
										{/if}
										<MetalButton
											variant="crimson"
											size="sm"
											{disabled}
											onclick={() => onAbandon(quest.quest_id)}
										>
											Abandon
										</MetalButton>
									</div>
								</article>
							{/each}
						</section>
					{/if}

					{#if completedQuests.length > 0}
						<section class="flex flex-col gap-1.5" aria-label="Completed quests">
							<h3 class="text-[10px] font-semibold tracking-widest text-emerald-300/80 uppercase">
								Completed ({completedQuests.length})
							</h3>
							{#each completedQuests as quest (quest.quest_id)}
								<article
									class="flex items-center justify-between gap-2 rounded-xs border border-[#3a4a3a]/70 bg-[#141814]/80 px-2.5 py-1.5"
								>
									<span class="text-[12px] text-[#c7d9c7]">{quest.title}</span>
									<span class="text-[10px] font-semibold tracking-wide text-emerald-400 uppercase">
										Done
									</span>
								</article>
							{/each}
						</section>
					{/if}
				</div>
			</LeatherWell>
		</TimberPanel>
	</aside>
{/if}
