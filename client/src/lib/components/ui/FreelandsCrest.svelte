<script lang="ts">
	interface Props {
		size?: 'sm' | 'md' | 'lg' | 'xl';
		showWordmark?: boolean;
		subtitle?: string;
	}

	let { size = 'md', showWordmark = true, subtitle }: Props = $props();

	const iconSize = $derived(
		size === 'sm'
			? 'h-10 w-10'
			: size === 'xl'
				? 'h-20 w-20 sm:h-24 sm:w-24'
				: size === 'lg'
					? 'h-16 w-16'
					: 'h-12 w-12'
	);

	const titleClass = $derived(
		size === 'sm'
			? 'text-lg tracking-[0.12em]'
			: size === 'lg' || size === 'xl'
				? 'text-3xl sm:text-4xl tracking-[0.14em]'
				: 'text-2xl tracking-[0.14em]'
	);
</script>

<div class="inline-flex items-center gap-3 select-none">
	<img
		src="/ui/crest-emblem.png"
		alt=""
		aria-hidden="true"
		class={`${iconSize} shrink-0 object-contain drop-shadow-[0_6px_12px_rgba(0,0,0,0.92)]`}
	/>

	{#if showWordmark}
		<div class="leading-none">
			<span class={`fl-gold-text block font-display font-bold uppercase ${titleClass}`}>
				FREELANDS
			</span>
			{#if subtitle}
				<span
					class="mt-1 block text-[10px] font-semibold tracking-[0.18em] text-[#c7b38f] uppercase"
				>
					{subtitle}
				</span>
			{/if}
		</div>
	{/if}
</div>
