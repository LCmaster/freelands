<script lang="ts">
	import type { DisciplineSigil, NodeDiscoveryState } from '#lib/knowledge/types.ts';

	interface Props {
		sigil?: DisciplineSigil;
		stateBadge?: NodeDiscoveryState;
		class?: string;
	}

	let { sigil, stateBadge, class: className = 'h-4 w-4' }: Props = $props();
</script>

<svg
	viewBox="0 0 24 24"
	fill="none"
	stroke="currentColor"
	stroke-width="1.8"
	stroke-linecap="round"
	stroke-linejoin="round"
	aria-hidden="true"
	class={className}
>
	{#if stateBadge === 'locked'}
		<rect x="6" y="11" width="12" height="9" rx="1.5" />
		<path d="M8.5 11V8a3.5 3.5 0 0 1 7 0v3" />
		<circle cx="12" cy="15.5" r="1" fill="currentColor" stroke="none" />
	{:else if stateBadge === 'available'}
		<path d="M12 3l2.2 5.4L19.5 12l-5.3 3.6L12 21l-2.2-5.4L4.5 12l5.3-3.6L12 3z" />
		<circle cx="12" cy="12" r="1.4" fill="currentColor" stroke="none" />
	{:else if stateBadge === 'discovered'}
		<circle cx="12" cy="12" r="8.5" />
		<path d="M8.2 12.3l2.6 2.7 5.1-5.6" />
	{:else if stateBadge === 'pending'}
		<circle cx="12" cy="12" r="8.5" stroke-dasharray="3 2.5" />
		<path d="M12 8v4M12 15.5h.01" />
	{:else if sigil === 'blade'}
		<path d="M19 4l-9.5 9.5" />
		<path d="M19 4l-3.5 1-8 8 2.5 2.5 8-8 1-3.5z" />
		<path d="M7.5 12.5l4 4" />
		<path d="M5 19l3.5-3.5" />
	{:else if sigil === 'unarmed'}
		<path d="M7 13V8.5a1.5 1.5 0 0 1 3 0V11" />
		<path d="M10 11V7.5a1.5 1.5 0 0 1 3 0V11" />
		<path d="M13 11V8.5a1.5 1.5 0 0 1 3 0V12" />
		<path d="M16 12v-.5a1.5 1.5 0 0 1 3 0V15a5 5 0 0 1-5 5h-2.5A4.5 4.5 0 0 1 7 15.5V13z" />
	{:else if sigil === 'axe'}
		<path d="M5 19L16 8" />
		<path d="M13 4.5c3.5.3 5.5 2.3 5.8 5.8l-3.5 2-4.3-4.3 2-3.5z" />
	{:else if sigil === 'stealth'}
		<path d="M15.5 4.5A7.5 7.5 0 1 0 19.5 15a6.2 6.2 0 0 1-4-10.5z" />
		<path d="M8 14l4.5-4.5" />
	{:else if sigil === 'bow'}
		<path d="M6 19C4.5 12 8.5 5 17 4" />
		<path d="M6 19L17 4" />
		<path d="M8 10l9 9" />
		<path d="M17 15v4h-4" />
	{:else if sigil === 'leaf'}
		<path d="M5 19c1.5-8 6.5-13.5 14-14-1 7.5-6 12.5-14 14z" />
		<path d="M5 19l9.5-9.5" />
	{:else if sigil === 'anvil'}
		<path d="M4 10h11l4-2.5V11l-3.5 1.5V15h-7v-2.5L4 10z" />
		<path d="M6.5 15L5 19h14l-1.5-4" />
	{:else if sigil === 'rune'}
		<polygon points="12,3 19,12 12,21 5,12" />
		<circle cx="12" cy="12" r="2.2" />
		<path d="M12 6v3.8M12 14.2V18" />
	{:else if sigil === 'restoration'}
		<circle cx="12" cy="12" r="8.5" />
		<path d="M12 7.5v9M7.5 12h9" />
	{/if}
</svg>
