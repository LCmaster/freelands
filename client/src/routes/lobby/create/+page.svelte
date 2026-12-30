<script lang="ts">
	import { onMount } from 'svelte';
	import { PUBLIC_API_URL } from '$app/env/public';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { authSession } from '#lib/auth/session.svelte.ts';
	import { saveSelectedCharacter } from '#lib/characters/selection.ts';
	import CharacterPreview3D from '#lib/components/lobby/CharacterPreview3D.svelte';
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import ParchmentNote from '#lib/components/ui/ParchmentNote.svelte';
	import ProtectedRouteGuard from '#lib/components/ui/ProtectedRouteGuard.svelte';
	import TimberPanel from '#lib/components/ui/TimberPanel.svelte';
	import TopBeamBar from '#lib/components/ui/TopBeamBar.svelte';
	import {
		getAppearanceCatalog,
		getOutfitMeta,
		normalizeAppearance,
		randomizeAppearance,
		setAppearanceCatalog,
		type AppearanceCatalog,
		type CharacterAppearance
	} from '#lib/game/character-appearance.ts';
	import {
		ATTRIBUTE_KEYS,
		ATTRIBUTE_MAX,
		ATTRIBUTE_MIN,
		createCharacter,
		fetchAppearanceCatalog,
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
	let catalog = $state<AppearanceCatalog>(getAppearanceCatalog());
	let appearance = $state<CharacterAppearance>({ ...getAppearanceCatalog().default });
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
	const selectedOutfitMeta = $derived(getOutfitMeta(appearance.outfit, catalog));
	const showOutfitAccessories = $derived(
		Boolean(selectedOutfitMeta?.supports_pauldron || selectedOutfitMeta?.supports_hood)
	);
	const showAccentRow = $derived(
		(Boolean(selectedOutfitMeta?.supports_pauldron) && appearance.pauldron) ||
			(Boolean(selectedOutfitMeta?.supports_hood) && appearance.hood)
	);
	const hoodActive = $derived(Boolean(selectedOutfitMeta?.supports_hood) && appearance.hood);

	onMount(() => {
		fetchAppearanceCatalog(PUBLIC_API_URL)
			.then((remote) => {
				setAppearanceCatalog(remote);
				catalog = remote;
				appearance = normalizeAppearance(appearance, remote);
			})
			.catch(() => {
				// Keep bundled fallback catalog if unreachable.
			});
	});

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

	function handleRandomize() {
		appearance = randomizeAppearance(Math.random, catalog);
	}

	async function handleSubmit(event: SubmitEvent) {
		event.preventDefault();
		touched = true;
		submitError = null;
		const token = authSession.session?.token;
		if (!token || validationError || submitting) return;

		submitting = true;
		try {
			const created = await createCharacter(PUBLIC_API_URL, token, name, attrs, appearance);
			saveSelectedCharacter({
				id: created.id,
				name: created.name,
				attributes: created.attributes,
				appearance: created.appearance ?? appearance
			});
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
				class="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_at_center,_rgba(8,9,12,0.18)_0%,_rgba(6,8,10,0.78)_100%)]"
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
				class="relative z-10 mx-auto grid w-full max-w-7xl flex-1 grid-cols-1 items-start gap-5 px-4 py-6 sm:px-6 lg:grid-cols-[360px_1fr_340px] lg:items-center"
			>
				<!-- Left: Identity & Appearance -->
				<TimberPanel title="Identity & Appearance" class="p-4 pt-6 sm:p-5 sm:pt-7">
					<LeatherWell class="mt-2.5 space-y-3.5 p-3.5">
						<div>
							<label
								for="character-name"
								class="mb-1 block font-display text-[11px] font-semibold tracking-wider text-[#d6be92] uppercase"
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
								class="fl-input block w-full rounded-sm px-3 py-2 text-sm disabled:opacity-50"
							/>
							{#if touched && name.trim().length === 0}
								<p class="mt-1 text-[11px] text-[#e58a7a]">Character name cannot be empty.</p>
							{/if}
						</div>

						<!-- Body Type -->
						<div>
							<span
								class="mb-1 block font-display text-[10px] font-semibold tracking-wider text-[#d6be92] uppercase"
							>
								Body Type
							</span>
							<div class="grid grid-cols-2 gap-1.5">
								{#each catalog.bodies as opt (opt.id)}
									<button
										type="button"
										disabled={submitting}
										aria-pressed={appearance.body === opt.id}
										onclick={() => (appearance.body = opt.id)}
										class="cursor-pointer rounded-sm border px-2.5 py-1.5 text-xs font-semibold transition-colors {appearance.body ===
										opt.id
											? 'border-[#d4a84f] bg-[#7c5c22] text-[#fff2cc]'
											: 'border-[#4e4336] bg-[#1b140d]/90 text-[#d6cbb6] hover:border-[#8c7040]'}"
									>
										{opt.label}
									</button>
								{/each}
							</div>
						</div>

						<!-- Outfit & Ranger toggles -->
						<div>
							<span
								class="mb-1 block font-display text-[10px] font-semibold tracking-wider text-[#d6be92] uppercase"
							>
								Outfit
							</span>
							<div class="grid grid-cols-2 gap-1.5">
								{#each catalog.outfits as opt (opt.id)}
									<button
										type="button"
										disabled={submitting}
										aria-pressed={appearance.outfit === opt.id}
										onclick={() => {
											appearance.outfit = opt.id;
											if (!opt.supports_pauldron) appearance.pauldron = false;
											if (!opt.supports_hood) appearance.hood = false;
										}}
										class="cursor-pointer rounded-sm border px-2.5 py-1.5 text-xs font-semibold transition-colors {appearance.outfit ===
										opt.id
											? 'border-[#d4a84f] bg-[#7c5c22] text-[#fff2cc]'
											: 'border-[#4e4336] bg-[#1b140d]/90 text-[#d6cbb6] hover:border-[#8c7040]'}"
									>
										{opt.label}
									</button>
								{/each}
							</div>
							{#if showOutfitAccessories}
								<div class="mt-2 flex flex-wrap gap-3 text-[11px] text-[#d6cbb6]">
									{#if selectedOutfitMeta?.supports_pauldron}
										<label class="flex cursor-pointer items-center gap-1.5">
											<input
												type="checkbox"
												bind:checked={appearance.pauldron}
												disabled={submitting}
												class="rounded-xs border-[#6e5a3b] bg-[#14100c] text-[#c89b4b]"
											/>
											<span>Pauldron</span>
										</label>
									{/if}
									{#if selectedOutfitMeta?.supports_hood}
										<label class="flex cursor-pointer items-center gap-1.5">
											<input
												type="checkbox"
												bind:checked={appearance.hood}
												disabled={submitting}
												class="rounded-xs border-[#6e5a3b] bg-[#14100c] text-[#c89b4b]"
											/>
											<span>Hood</span>
										</label>
									{/if}
								</div>
							{/if}
						</div>

						<!-- Hair & Beard -->
						<div>
							<div class="mb-1 flex items-center justify-between">
								<span
									class="font-display text-[10px] font-semibold tracking-wider text-[#d6be92] uppercase"
								>
									Hairstyle
								</span>
								<label class="flex cursor-pointer items-center gap-1.5 text-[11px] text-[#d6cbb6]">
									<input
										type="checkbox"
										bind:checked={appearance.beard}
										disabled={submitting}
										class="rounded-xs border-[#6e5a3b] bg-[#14100c] text-[#c89b4b]"
									/>
									<span>Beard</span>
								</label>
							</div>
							<div class="grid grid-cols-3 gap-1">
								{#each catalog.hairs as opt (opt.id)}
									<button
										type="button"
										disabled={submitting || hoodActive}
										aria-pressed={appearance.hair === opt.id}
										onclick={() => (appearance.hair = opt.id)}
										class="cursor-pointer rounded-sm border px-2 py-1 text-[11px] font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-40 {appearance.hair ===
										opt.id
											? 'border-[#d4a84f] bg-[#7c5c22] text-[#fff2cc]'
											: 'border-[#4e4336] bg-[#1b140d]/90 text-[#d6cbb6] hover:border-[#8c7040]'}"
									>
										{opt.label}
									</button>
								{/each}
							</div>
						</div>

						<!-- Color Swatches -->
						<div class="space-y-2 border-t border-[#403022] pt-2.5">
							<div>
								<span
									class="mb-1 block text-[10px] font-semibold tracking-wider text-[#b8aa90] uppercase"
								>
									Skin Tone
								</span>
								<div class="flex flex-wrap gap-1.5">
									{#each catalog.skin_colors as sw (sw.id)}
										<button
											type="button"
											title={sw.label}
											aria-label={`Skin ${sw.label}`}
											aria-pressed={appearance.skin_color === sw.id}
											onclick={() => (appearance.skin_color = sw.id)}
											class="h-6 w-6 cursor-pointer rounded-full border-2 transition-transform hover:scale-110 {appearance.skin_color ===
											sw.id
												? 'scale-110 border-[#f4d793] shadow-[0_0_8px_rgba(244,215,147,0.7)]'
												: 'border-[#3a3026]'}"
											style:background-color={sw.hex}
										></button>
									{/each}
								</div>
							</div>

							<div>
								<span
									class="mb-1 block text-[10px] font-semibold tracking-wider text-[#b8aa90] uppercase"
								>
									Hair Color
								</span>
								<div class="flex flex-wrap gap-1.5">
									{#each catalog.hair_colors as sw (sw.id)}
										<button
											type="button"
											title={sw.label}
											aria-label={`Hair ${sw.label}`}
											aria-pressed={appearance.hair_color === sw.id}
											onclick={() => (appearance.hair_color = sw.id)}
											class="h-6 w-6 cursor-pointer rounded-full border-2 transition-transform hover:scale-110 {appearance.hair_color ===
											sw.id
												? 'scale-110 border-[#f4d793] shadow-[0_0_8px_rgba(244,215,147,0.7)]'
												: 'border-[#3a3026]'}"
											style:background-color={sw.hex}
										></button>
									{/each}
								</div>
							</div>

							<div>
								<span
									class="mb-1 block text-[10px] font-semibold tracking-wider text-[#b8aa90] uppercase"
								>
									Outfit Color
								</span>
								<div class="flex flex-wrap gap-1.5">
									{#each catalog.outfit_colors as sw (sw.id)}
										<button
											type="button"
											title={sw.label}
											aria-label={`Outfit ${sw.label}`}
											aria-pressed={appearance.outfit_color === sw.id}
											onclick={() => (appearance.outfit_color = sw.id)}
											class="h-6 w-6 cursor-pointer rounded-full border-2 transition-transform hover:scale-110 {appearance.outfit_color ===
											sw.id
												? 'scale-110 border-[#f4d793] shadow-[0_0_8px_rgba(244,215,147,0.7)]'
												: 'border-[#3a3026]'}"
											style:background-color={sw.hex}
										></button>
									{/each}
								</div>
							</div>

							{#if showAccentRow}
								<div>
									<span
										class="mb-1 block text-[10px] font-semibold tracking-wider text-[#b8aa90] uppercase"
									>
										Accent / Cloak Color
									</span>
									<div class="flex flex-wrap gap-1.5">
										{#each catalog.outfit_colors as sw (sw.id)}
											<button
												type="button"
												title={sw.label}
												aria-label={`Accent ${sw.label}`}
												aria-pressed={appearance.accent_color === sw.id}
												onclick={() => (appearance.accent_color = sw.id)}
												class="h-6 w-6 cursor-pointer rounded-full border-2 transition-transform hover:scale-110 {appearance.accent_color ===
												sw.id
													? 'scale-110 border-[#f4d793] shadow-[0_0_8px_rgba(244,215,147,0.7)]'
													: 'border-[#3a3026]'}"
												style:background-color={sw.hex}
											></button>
										{/each}
									</div>
								</div>
							{/if}
						</div>
					</LeatherWell>
				</TimberPanel>

				<!-- Center: Live 3D Turntable -->
				<div class="flex flex-col items-center gap-3">
					<CharacterPreview3D
						{appearance}
						apiBaseUrl={PUBLIC_API_URL}
						class="h-[380px] w-full max-w-[420px] sm:h-[440px]"
					/>
					<div
						class="fl-wood rounded-sm border border-[#a87e3b] px-6 py-2 text-center shadow-[0_10px_28px_rgba(0,0,0,0.88)]"
					>
						<p class="fl-gold-text font-display text-lg font-bold tracking-[0.1em] uppercase">
							{name.trim() || 'Unnamed Drifter'}
						</p>
						<p class="text-[10px] tracking-wider text-[#cbb894] uppercase">
							Drag character to rotate
						</p>
					</div>
					<MetalButton variant="iron" size="sm" disabled={submitting} onclick={handleRandomize}>
						Randomize Appearance
					</MetalButton>
				</div>

				<!-- Right: Attributes -->
				<TimberPanel title="Allocate Attributes" class="p-4 pt-6 sm:p-5 sm:pt-7">
					<LeatherWell class="mt-2.5 space-y-3 p-4">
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
											class="fl-iron h-6 w-6 cursor-pointer rounded-sm text-sm text-[#ecd091] disabled:cursor-not-allowed disabled:opacity-40"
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
											class="fl-iron h-6 w-6 cursor-pointer rounded-sm text-sm text-[#ecd091] disabled:cursor-not-allowed disabled:opacity-40"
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

				<div class="flex flex-col items-center gap-3 pb-4 lg:col-span-3">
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
