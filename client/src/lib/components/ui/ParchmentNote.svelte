<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		title?: string;
		class?: string;
		children: Snippet;
	}

	let { title, class: className = '', children }: Props = $props();
</script>

<div class={`fl-parchment relative rounded-sm px-4 py-3 text-xs leading-relaxed ${className}`}>
	{#if title}
		<p class="mb-1 font-display text-[11px] font-bold tracking-[0.08em] text-[#331f0c] uppercase">
			{title}
		</p>
	{/if}
	<div class="text-[#322110]">
		{@render children()}
	</div>
</div>
