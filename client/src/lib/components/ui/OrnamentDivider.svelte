<script lang="ts">
	interface Props {
		label: string;
		as?: 'h2' | 'h3';
	}

	let { label, as = 'h2' }: Props = $props();
</script>

<div class="flex items-center gap-4">
	<div class="h-px flex-1 bg-gradient-to-r from-transparent via-[#9c783b]/70 to-[#d4ab62]"></div>
	<div class="flex items-center gap-2.5">
		<span aria-hidden="true" class="h-2 w-2 rotate-45 border border-[#ecd091] bg-[#7a5822]"></span>
		<svelte:element
			this={as}
			class="fl-gold-text text-center font-display text-base font-bold tracking-[0.14em] uppercase sm:text-lg"
		>
			{label}
		</svelte:element>
		<span aria-hidden="true" class="h-2 w-2 rotate-45 border border-[#ecd091] bg-[#7a5822]"></span>
	</div>
	<div class="h-px flex-1 bg-gradient-to-l from-transparent via-[#9c783b]/70 to-[#d4ab62]"></div>
</div>
