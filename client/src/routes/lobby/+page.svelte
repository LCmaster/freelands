<script lang="ts">
	import { onMount } from 'svelte';
	import { PUBLIC_API_URL } from '$app/env/public';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { authSession } from '#lib/auth/session.svelte.ts';
	import CharacterPreview3D from '#lib/components/lobby/CharacterPreview3D.svelte';
	import CharacterSlotsPanel from '#lib/components/lobby/CharacterSlotsPanel.svelte';
	import CharacterSummaryPanel from '#lib/components/lobby/CharacterSummaryPanel.svelte';
	import ServerStatusBadge from '#lib/components/lobby/ServerStatusBadge.svelte';
	import FreelandsCrest from '#lib/components/ui/FreelandsCrest.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import ProtectedRouteGuard from '#lib/components/ui/ProtectedRouteGuard.svelte';
	import TopBeamBar from '#lib/components/ui/TopBeamBar.svelte';
	import {
		clearSelectedCharacter,
		loadSelectedCharacter,
		saveSelectedCharacter
	} from '#lib/characters/selection.ts';
	import {
		getAppearanceCatalog,
		setAppearanceCatalog,
		summarizeAppearance,
		type AppearanceCatalog
	} from '#lib/game/character-appearance.ts';
	import {
		deleteCharacter,
		fetchAppearanceCatalog,
		fetchCharacters,
		type Character
	} from '#lib/net/characters.ts';
	import { fetchServerStatus, type ServerStatus } from '#lib/net/server-status.ts';

	let serverStatus = $state<ServerStatus | null>(null);
	let statusLoading = $state(true);
	let loggingOut = $state(false);
	let characters = $state<Character[]>([]);
	let charactersLoading = $state(true);
	let charactersError = $state<string | null>(null);
	let appearanceCatalog = $state<AppearanceCatalog>(getAppearanceCatalog());
	let deletingId = $state<string | null>(null);
	let selectedCharacterId = $state<string | null>(loadSelectedCharacter()?.id ?? null);

	let selectedCharacter = $derived(characters.find((c) => c.id === selectedCharacterId) ?? null);

	async function refreshServerStatus() {
		statusLoading = true;
		serverStatus = await fetchServerStatus(PUBLIC_API_URL);
		statusLoading = false;
	}

	onMount(() => {
		void refreshServerStatus();
		fetchAppearanceCatalog(PUBLIC_API_URL)
			.then((remote) => {
				setAppearanceCatalog(remote);
				appearanceCatalog = remote;
			})
			.catch(() => {
				// Keep bundled fallback catalog if unreachable.
			});
	});

	async function enterWorld() {
		const chosen = selectedCharacter;
		if (!chosen) return;
		saveSelectedCharacter({
			id: chosen.id,
			name: chosen.name,
			attributes: chosen.attributes,
			...(chosen.appearance ? { appearance: chosen.appearance } : {})
		});
		await goto(resolve('/play'));
	}

	async function handleDeleteCharacter(id: string) {
		const token = authSession.session?.token;
		if (!token || deletingId) return;
		deletingId = id;
		charactersError = null;
		try {
			await deleteCharacter(PUBLIC_API_URL, token, id);
			characters = characters.filter((c) => c.id !== id);
			if (selectedCharacterId === id) {
				selectedCharacterId = characters[0]?.id ?? null;
				if (!selectedCharacterId) {
					clearSelectedCharacter();
				}
			}
		} catch (err) {
			charactersError = err instanceof Error ? err.message : 'Failed to delete character';
		} finally {
			deletingId = null;
		}
	}

	async function handleLogout() {
		if (loggingOut) return;
		loggingOut = true;
		await authSession.logout();
		await goto(resolve('/login'), { replaceState: true });
	}

	async function loadCharacters(token: string) {
		charactersLoading = true;
		charactersError = null;
		try {
			characters = await fetchCharacters(PUBLIC_API_URL, token);
			if (characters.length === 0) {
				await goto(resolve('/lobby/create'), { replaceState: true });
				return;
			}
			if (!characters.some((c) => c.id === selectedCharacterId)) {
				selectedCharacterId = characters[0]?.id ?? null;
			}
		} catch (err) {
			characters = [];
			charactersError = err instanceof Error ? err.message : 'Failed to load characters';
		} finally {
			charactersLoading = false;
		}
	}

	$effect(() => {
		const token = authSession.session?.token;
		if (token) void loadCharacters(token);
	});
</script>

<svelte:head>
	<title>Lobby · Freelands</title>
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
				class="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_at_center,_rgba(8,9,12,0.06)_0%,_rgba(6,8,10,0.62)_100%)]"
			></div>

			<TopBeamBar>
				{#snippet left()}
					<MetalButton variant="iron" size="sm" onclick={() => void goto(resolve('/'))}>
						← Home
					</MetalButton>
				{/snippet}

				{#snippet center()}
					<FreelandsCrest size="md" showWordmark={false} />
					<div class="flex flex-col items-center sm:items-start">
						<span
							class="fl-gold-text font-display text-base font-bold tracking-[0.14em] uppercase sm:text-lg"
						>
							Character Selection
						</span>
						<div class="mt-0.5">
							<ServerStatusBadge
								status={serverStatus}
								loading={statusLoading}
								compact
								onRefresh={() => void refreshServerStatus()}
							/>
						</div>
					</div>
				{/snippet}

				{#snippet right()}
					<span class="fl-iron rounded-sm px-3 py-1.5 text-xs font-medium text-[#ecd091]">
						{authSession.session?.username}
					</span>
					<MetalButton
						variant="crimson"
						size="sm"
						disabled={loggingOut}
						onclick={() => void handleLogout()}
					>
						{loggingOut ? 'Logging out...' : 'Logout'}
					</MetalButton>
				{/snippet}
			</TopBeamBar>

			<!-- 3-Column Frontier Lobby Layout -->
			<main
				class="relative z-10 mx-auto grid w-full max-w-7xl flex-1 grid-cols-1 items-center gap-6 px-4 py-6 sm:px-6 lg:grid-cols-[340px_1fr_340px] lg:py-8"
			>
				<div class="order-2 lg:order-1">
					<CharacterSlotsPanel
						{characters}
						loading={charactersLoading}
						error={charactersError}
						selectedId={selectedCharacterId}
						{deletingId}
						onCreate={() => void goto(resolve('/lobby/create'))}
						onSelect={(id) => (selectedCharacterId = id)}
						onDelete={(id) => void handleDeleteCharacter(id)}
						onRetry={() => {
							const token = authSession.session?.token;
							if (token) void loadCharacters(token);
						}}
					/>
				</div>

				<!-- Center live 3D campfire turntable -->
				<div
					class="order-1 flex flex-col items-center justify-end gap-4 py-4 lg:order-2 lg:min-h-[480px]"
				>
					{#if selectedCharacter}
						<CharacterPreview3D
							appearance={selectedCharacter.appearance}
							apiBaseUrl={PUBLIC_API_URL}
							class="h-[340px] w-full max-w-[380px] sm:h-[390px]"
						/>
					{/if}

					<div
						class="fl-wood relative rounded-sm border-2 border-[#a87e3b] px-8 py-3 text-center shadow-[0_14px_34px_rgba(0,0,0,0.92)]"
					>
						<p class="fl-gold-text font-display text-xl font-bold tracking-[0.12em] uppercase">
							{selectedCharacter ? selectedCharacter.name : authSession.session.username}
						</p>
						<p class="mt-0.5 text-[11px] font-medium tracking-wider text-[#cbb894] uppercase">
							{selectedCharacter
								? summarizeAppearance(selectedCharacter.appearance, appearanceCatalog)
								: 'Select or Forge a Character'}
						</p>
					</div>

					<MetalButton
						variant="brass"
						size="lg"
						disabled={!selectedCharacter}
						onclick={() => void enterWorld()}
						class="shadow-[0_12px_34px_rgba(0,0,0,0.92)]"
					>
						Enter the Frontier →
					</MetalButton>
				</div>

				<div class="order-3">
					<CharacterSummaryPanel
						username={authSession.session.username}
						{selectedCharacter}
						{serverStatus}
					/>
				</div>
			</main>

			<footer
				class="fl-rivet-rail relative z-10 border-x-0 border-b-0 px-4 py-2 text-center text-[11px] text-[#c7b9a1]"
			>
				Freelands · Open-Source Web MMORPG ·
				<a
					href="https://github.com/LCmaster/freelands"
					target="_blank"
					rel="noreferrer"
					class="text-[#ecd091] hover:underline"
				>
					github.com/LCmaster/freelands
				</a>
			</footer>
		</div>
	{/if}
</ProtectedRouteGuard>
