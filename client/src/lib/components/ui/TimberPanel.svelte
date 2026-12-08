<script lang="ts">
	import type { Snippet } from 'svelte';
	import PlaqueHeader from './PlaqueHeader.svelte';

	interface Props {
		title?: string;
		class?: string;
		children: Snippet;
	}

	let { title, class: className = '', children }: Props = $props();
</script>

<div class={`fl-wood fl-frame-iron-brass relative rounded-[2px] ${className}`}>
	{#if title}
		<div class="relative z-20 -mt-6 mb-1 flex justify-center px-3">
			<PlaqueHeader {title} size="sm" />
		</div>
	{/if}

	<div class="relative z-10">
		{@render children()}
	</div>
</div>
