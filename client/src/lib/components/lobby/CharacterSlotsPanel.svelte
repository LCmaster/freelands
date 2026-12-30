<script lang="ts">
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import TimberPanel from '#lib/components/ui/TimberPanel.svelte';
	import { summarizeAppearance } from '#lib/game/character-appearance.ts';
	import { MAX_CHARACTER_SLOTS as MAX_SLOTS, type Character } from '#lib/net/characters.ts';

	interface Props {
		characters: Character[];
		loading: boolean;
		error: string | null;
		selectedId: string | null;
		deletingId?: string | null;
		onSelect: (id: string) => void;
		onDelete?: (id: string) => void;
		onRetry: () => void;
		onCreate: () => void;
	}

	let {
		characters,
		loading,
		error,
		selectedId,
		deletingId = null,
		onSelect,
		onDelete,
		onRetry,
		onCreate
	}: Props = $props();

	let confirmingDeleteId = $state<string | null>(null);
</script>

<TimberPanel title="Character Slots" class="p-4 pt-6 sm:p-5 sm:pt-7">
	<p
		class="text-center font-display text-[11px] font-semibold tracking-[0.14em] text-[#d6be92] uppercase"
	>
		Your Characters ({characters.length} / {MAX_SLOTS} Slots)
	</p>

	<LeatherWell class="mt-3 space-y-3 p-3.5">
		{#if loading}
			<p class="py-4 text-center text-xs text-[#b2a286]">Gathering your characters...</p>
		{:else if error}
			<div class="space-y-2 py-2 text-center">
				<p class="text-xs text-[#e58a7a]">{error}</p>
				<button
					type="button"
					class="fl-iron rounded-sm px-3 py-1 text-xs text-[#ecd091]"
					onclick={onRetry}
				>
					Retry
				</button>
			</div>
		{:else}
			{#each characters as character (character.id)}
				{@const selected = character.id === selectedId}
				{@const isConfirming = confirmingDeleteId === character.id}
				{@const isDeleting = deletingId === character.id}
				<div
					class="rounded-sm border bg-[#1b140d]/90 p-3 {selected
						? 'border-[#c89b4b] shadow-[0_0_16px_rgba(200,155,75,0.2)]'
						: 'border-[#4e4336]'}"
				>
					<button
						type="button"
						onclick={() => onSelect(character.id)}
						aria-pressed={selected}
						class="w-full cursor-pointer text-left"
					>
						<div class="flex items-center justify-between gap-2">
							<div class="flex items-center gap-3">
								<div
									class="fl-iron flex h-11 w-11 shrink-0 items-center justify-center rounded-sm border border-[#9c783b]"
								>
									<span class="font-display text-lg font-bold text-[#ecd091]">
										{character.name.slice(0, 1).toUpperCase()}
									</span>
								</div>
								<div>
									<p class="font-display text-sm font-bold tracking-wide text-[#f2dba4] uppercase">
										{character.name}
									</p>
									<p class="text-[10px] text-[#b2a286]">
										{summarizeAppearance(character.appearance)}
									</p>
								</div>
							</div>
							{#if selected}
								<span
									class="fl-brass-tag rounded-sm px-2 py-0.5 text-[10px] font-bold tracking-wider uppercase"
								>
									Selected
								</span>
							{/if}
						</div>
					</button>

					{#if onDelete}
						<div class="mt-2 flex items-center justify-end gap-2 border-t border-[#3b2f23] pt-2">
							{#if isConfirming}
								<span class="mr-auto text-[10px] text-[#e58a7a]">Delete permanently?</span>
								<button
									type="button"
									disabled={isDeleting}
									onclick={() => (confirmingDeleteId = null)}
									class="cursor-pointer rounded-xs border border-[#565b64] px-2 py-0.5 text-[10px] text-[#d6cbb6] hover:bg-white/10"
								>
									Cancel
								</button>
								<button
									type="button"
									disabled={isDeleting}
									onclick={() => {
										confirmingDeleteId = null;
										onDelete?.(character.id);
									}}
									class="cursor-pointer rounded-xs border border-[#b91c1c] bg-[#7f1d1d] px-2 py-0.5 text-[10px] font-semibold text-white hover:bg-[#991b1b] disabled:opacity-50"
								>
									{isDeleting ? 'Deleting...' : 'Confirm Delete'}
								</button>
							{:else}
								<button
									type="button"
									disabled={isDeleting}
									onclick={() => (confirmingDeleteId = character.id)}
									class="cursor-pointer text-[10px] text-[#9b907d] hover:text-[#e58a7a]"
								>
									Delete
								</button>
							{/if}
						</div>
					{/if}
				</div>
			{:else}
				<p class="py-2 text-center text-xs text-[#b2a286]">
					You have no characters yet. Forge one to enter the frontier.
				</p>
			{/each}

			{#if characters.length < MAX_SLOTS}
				<button
					type="button"
					onclick={onCreate}
					class="fl-iron flex w-full cursor-pointer items-center gap-3 rounded-sm px-3.5 py-3 text-left hover:brightness-125"
				>
					<span class="font-display text-lg font-bold text-[#c89b4b]">+</span>
					<div>
						<p class="font-display text-xs font-semibold tracking-wider text-[#dcd2be] uppercase">
							Forge New Character
						</p>
						<p class="text-[11px] text-[#9b907d]">Choose a name, appearance, and attributes</p>
					</div>
				</button>
			{/if}

			{#each Array(Math.max(0, MAX_SLOTS - characters.length - 1)).keys() as i (i)}
				<div
					class="flex items-center justify-center gap-2 rounded-sm border border-dashed border-[#4e4336] bg-[#14100c]/55 px-3 py-5 text-center"
				>
					<span class="font-display text-sm text-[#6b5f50]">+</span>
					<span class="font-display text-xs tracking-[0.14em] text-[#756958] uppercase">
						Empty Slot
					</span>
				</div>
			{/each}
		{/if}
	</LeatherWell>
</TimberPanel>
