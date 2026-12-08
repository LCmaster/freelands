<script lang="ts">
	import { PUBLIC_API_URL } from '$app/env/public';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { authSession } from '#lib/auth/session.svelte.ts';
	import CharacterPortrait from '#lib/components/lobby/CharacterPortrait.svelte';
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import ParchmentNote from '#lib/components/ui/ParchmentNote.svelte';
	import ProtectedRouteGuard from '#lib/components/ui/ProtectedRouteGuard.svelte';
	import TimberPanel from '#lib/components/ui/TimberPanel.svelte';
	import TopBeamBar from '#lib/components/ui/TopBeamBar.svelte';
	import {
		ATTRIBUTE_KEYS,
		ATTRIBUTE_MAX,
		ATTRIBUTE_MIN,
		createCharacter,
		fetchCharacters,
		MAX_CHARACTER_SLOTS,
		pointsRemaining,
		validateCharacterDraft,
		type AttributeKey,
		type CharacterAttributes
	} from '#lib/net/characters.ts';

	const ATTRIBUTE_INFO: Record<AttributeKey, { label: string; hint: string }> = {
		vigor: { label: 'Vigor', hint: 'Max health, stamina capacity, wound resistance' },
		might: { label: 'Might', hint: 'Physical damage, bow draw, stagger resistance' },
		quickness: { label: 'Quickness', hint: 'Attack tempo, cast speed, disengage' },
		acuity: { label: 'Acuity', hint: 'Precision, critical chance, perception' },
		resolve: { label: 'Resolve', hint: 'Focus pool & recovery, status resistance' }
	};

	let name = $state('');
	let attrs = $state<CharacterAttributes>({
		vigor: ATTRIBUTE_MIN,
		might: ATTRIBUTE_MIN,
		quickness: ATTRIBUTE_MIN,
		acuity: ATTRIBUTE_MIN,
		resolve: ATTRIBUTE_MIN
	});
	let submitting = $state(false);
	let submitError = $state<string | null>(null);
	let touched = $state(false);
	let slotsFull = $state(false);

	const remaining = $derived(pointsRemaining(attrs));
	const validationError = $derived(validateCharacterDraft(name, attrs));

	// Block the page when the account already has all slots filled.
	$effect(() => {
		const token = authSession.session?.token;
		if (!token) return;
		fetchCharacters(PUBLIC_API_URL, token)
			.then((list) => {
				slotsFull = list.length >= MAX_CHARACTER_SLOTS;
			})
			.catch(() => {
				// The server re-validates on submit; ignore here.
			});
	});

	function adjust(key: AttributeKey, delta: number) {
		const next = attrs[key] + delta;
		if (next < ATTRIBUTE_MIN || next > ATTRIBUTE_MAX) return;
		if (delta > 0 && remaining <= 0) return;
		attrs[key] = next;
	}

	function resetAllocations() {
		for (const key of ATTRIBUTE_KEYS) attrs[key] = ATTRIBUTE_MIN;
	}

	async function handleSubmit(event: SubmitEvent) {
		event.preventDefault();
		touched = true;
		submitError = null;
		const token = authSession.session?.token;
		if (!token || validationError || submitting) return;

		submitting = true;
		try {
			await createCharacter(PUBLIC_API_URL, token, name, attrs);
			await goto(resolve('/lobby'));
		} catch (err) {
			submitError = err instanceof Error ? err.message : 'Failed to create character';
		} finally {
			submitting = false;
		}
	}
</script>

<svelte:head>
	<title>Forge Character · Freelands</title>
</svelte:head>

<ProtectedRouteGuard>
	{#if authSession.session}
		<div class="relative flex min-h-screen flex-col overflow-hidden bg-[#0e1013] text-[#ece4d3]">
			<div
				aria-hidden="true"
				class="pointer-events-none absolute inset-0 bg-cover bg-center bg-no-repeat"
				style="background-image: url('/ui/bg-lobby-camp.jpg');"
			></div>
			<div
				aria-hidden="true"
				class="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_at_center,_rgba(8,9,12,0.2)_0%,_rgba(6,8,10,0.75)_100%)]"
			></div>

			<TopBeamBar>
				{#snippet left()}
					<MetalButton variant="iron" size="sm" onclick={() => void goto(resolve('/lobby'))}>
						← Back to Lobby
					</MetalButton>
				{/snippet}
				{#snippet center()}
					<span
						class="fl-gold-text font-display text-base font-bold tracking-[0.14em] uppercase sm:text-lg"
					>
						Forge Your Drifter
					</span>
				{/snippet}
				{#snippet right()}
					<span class="fl-iron rounded-sm px-3 py-1.5 text-xs font-medium text-[#ecd091]">
						{authSession.session?.username}
					</span>
				{/snippet}
			</TopBeamBar>

			<form
				onsubmit={handleSubmit}
				novalidate
				class="relative z-10 mx-auto grid w-full max-w-6xl flex-1 grid-cols-1 items-center gap-6 px-4 py-8 sm:px-6 lg:grid-cols-[1fr_260px_1fr]"
			>
				<TimberPanel title="Identity" class="p-4 pt-6 sm:p-5 sm:pt-7">
					<LeatherWell class="mt-3 space-y-3 p-4">
						<label
							for="character-name"
							class="block font-display text-xs font-semibold tracking-wider text-[#d6be92] uppercase"
						>
							Character Name
						</label>
						<input
							id="character-name"
							type="text"
							bind:value={name}
							maxlength="24"
							autocomplete="off"
							placeholder="Enter character name..."
							disabled={submitting}
							aria-invalid={touched && name.trim().length === 0}
							class="fl-input block w-full rounded-sm px-3 py-2.5 text-sm disabled:opacity-50"
						/>
						{#if touched && name.trim().length === 0}
							<p class="text-[11px] text-[#e58a7a]">Character name cannot be empty.</p>
						{/if}
						<p class="text-[11px] text-[#9b907d]">
							Appearance and frontier origin will be available in a future milestone.
						</p>
					</LeatherWell>
				</TimberPanel>

				<div class="flex flex-col items-center gap-3">
					<CharacterPortrait class="h-72 w-auto drop-shadow-[0_10px_24px_rgba(0,0,0,0.9)]" />
					<p class="text-center text-[11px] tracking-wider text-[#cbb894] uppercase">
						{name.trim() || 'Unnamed Drifter'}
					</p>
				</div>

				<TimberPanel title="Allocate Attributes" class="p-4 pt-6 sm:p-5 sm:pt-7">
					<LeatherWell class="mt-3 space-y-3 p-4">
						<div class="text-center">
							<p
								class="fl-gold-text font-display text-lg font-bold tracking-wider uppercase"
								aria-live="polite"
							>
								{remaining} points remaining
							</p>
							<p class="text-[11px] text-[#9b907d]">
								Base {ATTRIBUTE_MIN} · Maximum {ATTRIBUTE_MAX}
							</p>
						</div>

						{#each ATTRIBUTE_KEYS as key (key)}
							<div>
								<div class="flex items-center justify-between gap-2">
									<span
										class="font-display text-xs font-semibold tracking-wider text-[#dcd2be] uppercase"
									>
										{ATTRIBUTE_INFO[key].label}
									</span>
									<div class="flex items-center gap-2">
										<button
											type="button"
											aria-label={`Decrease ${ATTRIBUTE_INFO[key].label}`}
											disabled={submitting || attrs[key] <= ATTRIBUTE_MIN}
											onclick={() => adjust(key, -1)}
											class="fl-iron h-6 w-6 rounded-sm text-sm text-[#ecd091] disabled:cursor-not-allowed disabled:opacity-40"
										>
											−
										</button>
										<span class="w-6 text-center font-mono text-sm text-[#f2dba4]"
											>{attrs[key]}</span
										>
										<button
											type="button"
											aria-label={`Increase ${ATTRIBUTE_INFO[key].label}`}
											disabled={submitting || attrs[key] >= ATTRIBUTE_MAX || remaining <= 0}
											onclick={() => adjust(key, 1)}
											class="fl-iron h-6 w-6 rounded-sm text-sm text-[#ecd091] disabled:cursor-not-allowed disabled:opacity-40"
										>
											+
										</button>
									</div>
								</div>
								<p class="text-[10px] text-[#9b907d]">{ATTRIBUTE_INFO[key].hint}</p>
							</div>
						{/each}

						<ParchmentNote title="Static Attributes">
							<p>Attributes are fixed after creation. Distribute all points carefully.</p>
						</ParchmentNote>
					</LeatherWell>
				</TimberPanel>

				<div class="flex flex-col items-center gap-3 lg:col-span-3">
					{#if slotsFull}
						<p role="alert" class="text-sm text-[#e58a7a]">
							All {MAX_CHARACTER_SLOTS} character slots are in use.
						</p>
					{:else if touched && validationError}
						<p role="alert" class="text-sm text-[#e58a7a]">{validationError}</p>
					{/if}
					{#if submitError}
						<p role="alert" class="text-sm text-[#e58a7a]">{submitError}</p>
					{/if}
					<div class="flex flex-wrap justify-center gap-3">
						<MetalButton variant="iron" disabled={submitting} onclick={resetAllocations}>
							Reset Allocations
						</MetalButton>
						<MetalButton variant="brass" size="lg" type="submit" disabled={submitting || slotsFull}>
							{submitting ? 'Forging...' : 'Forge Character'}
						</MetalButton>
					</div>
				</div>
			</form>
		</div>
	{/if}
</ProtectedRouteGuard>
