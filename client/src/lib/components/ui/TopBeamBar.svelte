<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		class?: string;
		left?: Snippet;
		center?: Snippet;
		right?: Snippet;
	}

	let { class: className = '', left, center, right }: Props = $props();
</script>

<header class={`fl-wood relative z-20 shadow-[0_8px_24px_rgba(0,0,0,0.88)] ${className}`}>
	<!-- Top riveted iron trim rail -->
	<div aria-hidden="true" class="fl-rivet-rail pointer-events-none h-[9px] w-full"></div>

	<div
		class="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-2 sm:px-6"
	>
		<div class="flex items-center gap-3">
			{#if left}
				{@render left()}
			{/if}
		</div>

		{#if center}
			<div class="flex items-center justify-center gap-3">
				{@render center()}
			</div>
		{/if}

		<div class="flex items-center gap-2.5">
			{#if right}
				{@render right()}
			{/if}
		</div>
	</div>

	<!-- Bottom riveted iron trim rail -->
	<div aria-hidden="true" class="fl-rivet-rail pointer-events-none h-[9px] w-full"></div>
</header>
