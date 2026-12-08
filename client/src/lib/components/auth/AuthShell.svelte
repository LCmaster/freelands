<script lang="ts">
	import type { Snippet } from 'svelte';
	import { resolve } from '$app/paths';
	import FreelandsCrest from '#lib/components/ui/FreelandsCrest.svelte';
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import PlaqueHeader from '#lib/components/ui/PlaqueHeader.svelte';
	import TimberPanel from '#lib/components/ui/TimberPanel.svelte';

	interface Props {
		plaque: string;
		children: Snippet;
	}

	let { plaque, children }: Props = $props();
</script>

<div
	class="relative flex min-h-screen flex-col items-center justify-center overflow-hidden bg-[#0e1013] px-4 py-12"
>
	<!-- Dusk frontier palisade gate backdrop — preserve warm lantern glow -->
	<div
		aria-hidden="true"
		class="pointer-events-none absolute inset-0 bg-cover bg-center bg-no-repeat"
		style="background-image: url('/ui/bg-gate.jpg');"
	></div>
	<div
		aria-hidden="true"
		class="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_at_center,_rgba(8,9,12,0.18)_0%,_rgba(6,8,10,0.58)_100%)]"
	></div>

	<div class="relative z-10 w-full max-w-[440px] pt-8">
		<TimberPanel class="px-4 pt-12 pb-4 sm:px-6">
			<!-- Overlapping sculpted compass & anvil crest -->
			<div class="absolute -top-14 right-0 left-0 z-30 flex justify-center">
				<a
					href={resolve('/')}
					aria-label="Return to Freelands home"
					class="rounded-full transition hover:brightness-110"
				>
					<FreelandsCrest size="xl" showWordmark={false} />
				</a>
			</div>

			<div class="text-center">
				<span
					class="fl-gold-text block font-display text-3xl font-bold tracking-[0.14em] uppercase"
				>
					FREELANDS
				</span>
			</div>

			<div class="relative mt-6">
				<div class="relative z-20 -mb-3.5 flex justify-center">
					<PlaqueHeader title={plaque} size="sm" variant="leather" />
				</div>
				<LeatherWell class="px-4 pt-7 pb-5 sm:px-5">
					{@render children()}
				</LeatherWell>
			</div>

			<div
				class="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-[#4b3826]/70 pt-3 text-[11px] text-[#9b8d75]"
			>
				<span>Open-Source Web MMORPG</span>
				<a
					href="https://github.com/LCmaster/freelands"
					target="_blank"
					rel="noreferrer"
					class="text-[#d4ab62] transition hover:text-[#f2d694] hover:underline"
				>
					github.com/LCmaster/freelands
				</a>
			</div>
		</TimberPanel>
	</div>
</div>
