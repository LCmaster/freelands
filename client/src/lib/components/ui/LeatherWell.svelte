<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		class?: string;
		children: Snippet;
	}

	let { class: className = '', children }: Props = $props();
</script>

<div class={`fl-leather relative rounded-sm border border-[#4c3422] p-4 ${className}`}>
	<!-- Tight repeating saddle-stitch seam border -->
	<svg
		aria-hidden="true"
		class="pointer-events-none absolute inset-[5px] h-[calc(100%-10px)] w-[calc(100%-10px)]"
	>
		<rect
			x="0.5"
			y="0.5"
			width="calc(100% - 1px)"
			height="calc(100% - 1px)"
			rx="2"
			fill="none"
			stroke="#8f6a43"
			stroke-opacity="0.55"
			stroke-width="1"
			stroke-dasharray="4 3"
		/>
	</svg>

	<!-- Four corner brass tack pins -->
	{#each ['top-2 left-2', 'top-2 right-2', 'bottom-2 left-2', 'bottom-2 right-2'] as pos (pos)}
		<span
			aria-hidden="true"
			class={`pointer-events-none absolute h-1.5 w-1.5 rounded-full border border-[#140b04] bg-[#b68841] shadow-[0_1px_1px_rgba(255,228,170,0.35)] ${pos}`}
		></span>
	{/each}

	<div class="relative z-10">
		{@render children()}
	</div>
</div>
