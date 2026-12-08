<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { authSession } from '#lib/auth/session.svelte.ts';
	import FreelandsCrest from '#lib/components/ui/FreelandsCrest.svelte';
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import OrnamentDivider from '#lib/components/ui/OrnamentDivider.svelte';
	import TopBeamBar from '#lib/components/ui/TopBeamBar.svelte';

	const playDestination = $derived(
		authSession.isAuthenticated ? resolve('/lobby') : resolve('/login')
	);

	const attributes = [
		{ name: 'Vigor', focus: 'Maximum HP, wound tolerance, stamina pool & recovery' },
		{ name: 'Might', focus: 'Melee damage, heavy bow draw, stagger & posture resistance' },
		{ name: 'Quickness', focus: 'Attack, draw, and cast tempo, plus disengagement speed' },
		{ name: 'Acuity', focus: 'Critical precision, weak-point hits, perception, Arcana & Alchemy' },
		{ name: 'Resolve', focus: 'Focus/Mana capacity & recovery, mental & status resistance' }
	];
</script>

<svelte:head>
	<title>Freelands · Authentic Classless Web MMORPG</title>
</svelte:head>

<div class="fl-stone min-h-screen text-[#ece4d3]">
	<TopBeamBar>
		{#snippet left()}
			<a href={resolve('/')} class="transition hover:brightness-110">
				<FreelandsCrest size="sm" subtitle="Open-Source Web MMORPG" />
			</a>
		{/snippet}

		{#snippet center()}
			<nav
				aria-label="Primary navigation"
				class="hidden items-center gap-6 text-xs font-semibold tracking-[0.14em] uppercase md:flex"
			>
				<a href={playDestination} class="text-[#ecd091] transition hover:text-white">Play</a>
				<a href="#about" class="text-[#d3c5aa] transition hover:text-[#ecd091]">About</a>
				<a href="#skills" class="text-[#d3c5aa] transition hover:text-[#ecd091]">
					Skills &amp; System
				</a>
				<a href="#development" class="text-[#d3c5aa] transition hover:text-[#ecd091]">
					Development
				</a>
				<a
					href="https://github.com/LCmaster/freelands"
					target="_blank"
					rel="noreferrer"
					class="text-[#d3c5aa] transition hover:text-[#ecd091]"
				>
					GitHub
				</a>
			</nav>
		{/snippet}

		{#snippet right()}
			{#if authSession.isAuthenticated && authSession.session}
				<span class="fl-iron hidden rounded-sm px-2.5 py-1 text-xs text-[#ecd091] sm:inline-block">
					{authSession.session.username}
				</span>
			{/if}
			<a
				href="https://github.com/LCmaster/freelands"
				target="_blank"
				rel="noreferrer"
				class="fl-btn fl-btn-iron hidden items-center text-[11px] font-semibold uppercase sm:inline-flex"
			>
				GitHub Repo
			</a>
			<MetalButton variant="brass" size="sm" onclick={() => void goto(playDestination)}>
				{authSession.isAuthenticated ? 'Enter Lobby' : 'Play Now'}
			</MetalButton>
		{/snippet}
	</TopBeamBar>

	<!-- Centered frontier frame bordered by ashlar stone on wide displays -->
	<main class="mx-auto max-w-6xl border-x border-[#494e56] shadow-[0_0_70px_rgba(0,0,0,0.95)]">
		<!-- Hero banner framed by heavy vertical oak timber beams -->
		<section aria-label="Freelands frontier introduction" class="relative flex overflow-hidden">
			<!-- Left vertical timber beam -->
			<div
				aria-hidden="true"
				class="fl-wood hidden w-5 shrink-0 border-r border-[#4f545e] shadow-[inset_-2px_0_6px_rgba(0,0,0,0.8)] sm:block"
			></div>

			<div class="relative flex-1 overflow-hidden">
				<div
					aria-hidden="true"
					class="absolute inset-0 bg-cover bg-center bg-no-repeat"
					style="background-image: url('/ui/bg-hero-frontier.jpg');"
				></div>
				<div
					aria-hidden="true"
					class="absolute inset-0 bg-[linear-gradient(180deg,rgba(8,10,13,0.48)_0%,rgba(10,12,16,0.22)_46%,rgba(8,6,4,0.72)_100%)]"
				></div>

				<div class="relative z-10 mx-auto max-w-3xl px-6 py-16 text-center sm:py-24">
					<h1
						class="fl-gold-text font-display text-5xl font-bold tracking-[0.14em] uppercase sm:text-6xl"
					>
						FREELANDS
					</h1>

					<p
						class="mx-auto mt-4 max-w-xl text-sm leading-relaxed text-[#f2ead8] drop-shadow-[0_2px_4px_rgba(0,0,0,0.95)] sm:text-base"
					>
						A living, persistent frontier shaped entirely by the players who brave it. No rigid
						classes. No scripted railroading. Train through use and forge your own path directly in
						your browser.
					</p>

					<div class="mt-8 flex flex-wrap items-center justify-center gap-4">
						<MetalButton variant="brass" size="lg" onclick={() => void goto(playDestination)}>
							{authSession.isAuthenticated
								? 'Enter the Frontier (Go to Lobby) →'
								: 'Enter the Frontier (Play in Browser) →'}
						</MetalButton>
						<a
							href="https://github.com/LCmaster/freelands"
							target="_blank"
							rel="noreferrer"
							class="fl-btn fl-btn-iron inline-flex items-center px-6 py-2.5 text-sm font-semibold uppercase"
						>
							View on GitHub
						</a>
					</div>

					<p class="mt-5 text-xs tracking-wide text-[#e0d4bc] drop-shadow">
						3D Isometric Web Client · Authoritative Go Simulation Server · Open-Source
					</p>
				</div>
			</div>

			<!-- Right vertical timber beam -->
			<div
				aria-hidden="true"
				class="fl-wood hidden w-5 shrink-0 border-l border-[#4f545e] shadow-[inset_2px_0_6px_rgba(0,0,0,0.8)] sm:block"
			></div>
		</section>

		<!-- Riveted iron 4-badge strip -->
		<div class="fl-rivet-rail h-[9px] w-full"></div>
		<div class="fl-iron border-x-0 border-t-0 px-4 py-3">
			<div class="grid grid-cols-2 gap-4 lg:grid-cols-3">
				{#each ['Player-Shaped World', 'Skill-By-Doing Growth', '100% Open Source'] as badge (badge)}
					<div
						class="fl-leather flex items-center justify-center rounded-sm border border-[#614830] px-3 py-2 text-center"
					>
						<span
							class="fl-gold-text font-display text-[11px] font-bold tracking-[0.1em] uppercase"
						>
							{badge}
						</span>
					</div>
				{/each}
			</div>
		</div>

		<!-- Pillars of the Frontier with sculpted transparent relief icons -->
		<section id="about" class="fl-wood border-b border-[#494e56] px-6 py-12 sm:px-10">
			<OrnamentDivider label="The Pillars of the Frontier" />

			<div class="mt-8 grid gap-5 md:grid-cols-3">
				<LeatherWell class="p-5 text-center">
					<img
						src="/ui/icon-pillar-freedom.png"
						alt=""
						aria-hidden="true"
						class="mx-auto mb-3 h-20 w-20 object-contain drop-shadow-[0_6px_12px_rgba(0,0,0,0.9)]"
					/>
					<h3 class="fl-gold-text font-display text-base font-bold tracking-[0.1em] uppercase">
						Classless Freedom
					</h3>
					<p class="mt-2.5 text-xs leading-relaxed text-[#cfc3ad] sm:text-sm">
						No permanent classes or locked templates. Improve skills actively through use under a
						shared <strong>300.0 Global Skill Cap</strong>, toggling each skill
						<strong>UP</strong>, <strong>LOCK</strong>, or <strong>DOWN</strong> anytime.
					</p>
				</LeatherWell>

				<LeatherWell class="p-5 text-center">
					<img
						src="/ui/icon-pillar-frontier.png"
						alt=""
						aria-hidden="true"
						class="mx-auto mb-3 h-20 w-20 object-contain drop-shadow-[0_6px_12px_rgba(0,0,0,0.9)]"
					/>
					<h3 class="fl-gold-text font-display text-base font-bold tracking-[0.1em] uppercase">
						A Living Frontier
					</h3>
					<p class="mt-2.5 text-xs leading-relaxed text-[#cfc3ad] sm:text-sm">
						Frontier settlements, watchtowers, wilderness camps, and player trade routes intertwine
						in an authoritative real-time simulation driven by player presence and risk.
					</p>
				</LeatherWell>

				<LeatherWell class="p-5 text-center">
					<img
						src="/ui/icon-pillar-open.png"
						alt=""
						aria-hidden="true"
						class="mx-auto mb-3 h-20 w-20 object-contain drop-shadow-[0_6px_12px_rgba(0,0,0,0.9)]"
					/>
					<h3 class="fl-gold-text font-display text-base font-bold tracking-[0.1em] uppercase">
						Built in the Open
					</h3>
					<p class="mt-2.5 text-xs leading-relaxed text-[#cfc3ad] sm:text-sm">
						Written openly with a Go 20 Hz ECS server and SvelteKit + Three.js 3D web client.
						Inspect the architecture, play immediately in your browser, or contribute.
					</p>
				</LeatherWell>
			</div>
		</section>

		<!-- Attributes & Skill Progression overview -->
		<section id="skills" class="fl-wood border-b border-[#494e56] px-6 py-12 sm:px-10">
			<OrnamentDivider label="Attributes & Skill Cap System" />

			<p class="mx-auto mt-4 max-w-2xl text-center text-sm text-[#cfc3ad]">
				Characters begin with five static innate attributes (base 10, +25 allocated at creation)
				that interact with equipment and learned proficiency across all skills.
			</p>

			<div class="mt-7 grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
				{#each attributes as attr (attr.name)}
					<LeatherWell class="p-4">
						<h3 class="fl-gold-text font-display text-sm font-bold tracking-wider uppercase">
							{attr.name}
						</h3>
						<p class="mt-1.5 text-xs leading-relaxed text-[#c6baa5]">{attr.focus}</p>
					</LeatherWell>
				{/each}
			</div>
		</section>

		<!-- Development & Open Source Footer -->
		<footer id="development" class="fl-iron border-x-0 border-b-0 px-6 py-6 text-xs text-[#b5aa95]">
			<div class="flex flex-wrap items-center justify-between gap-4">
				<div>
					<p class="fl-gold-text font-display font-semibold tracking-wider uppercase">
						Freelands · Early Active Development
					</p>
					<p class="mt-1">
						Accounts, persistent sessions, and 3D stage movement &amp; interactions are live;
						Character Creation and Skill Simulation are next.
					</p>
				</div>

				<div class="flex items-center gap-3">
					<a
						href="https://github.com/LCmaster/freelands"
						target="_blank"
						rel="noreferrer"
						class="text-[#d9b263] transition hover:text-[#f5dca2] hover:underline"
					>
						github.com/LCmaster/freelands
					</a>
					<MetalButton variant="brass" size="sm" onclick={() => void goto(playDestination)}>
						{authSession.isAuthenticated ? 'Enter Lobby' : 'Sign In'}
					</MetalButton>
				</div>
			</div>
		</footer>
	</main>
</div>
