<script lang="ts">
	interface Props {
		title: string;
		as?: 'h1' | 'h2' | 'h3' | 'div';
		size?: 'sm' | 'md';
		variant?: 'iron' | 'leather';
	}

	let { title, as = 'h2', size = 'md', variant = 'iron' }: Props = $props();

	const padClass = $derived(size === 'sm' ? 'px-5 py-1.5 text-xs' : 'px-7 py-2 text-sm');
</script>

<div class="inline-flex items-center justify-center">
	{#if variant === 'leather'}
		<div
			class="fl-leather relative flex items-center rounded-sm border border-[#735133] shadow-[0_6px_14px_rgba(0,0,0,0.85)]"
		>
			<span
				aria-hidden="true"
				class="ml-2.5 h-1.5 w-1.5 rounded-full border border-[#140c05] bg-[#b5873e]"
			></span>
			<svelte:element
				this={as}
				class={`fl-gold-text font-display font-bold tracking-[0.14em] uppercase ${padClass}`}
			>
				{title}
			</svelte:element>
			<span
				aria-hidden="true"
				class="mr-2.5 h-1.5 w-1.5 rounded-full border border-[#140c05] bg-[#b5873e]"
			></span>
		</div>
	{:else}
		<!-- Chamfered octagonal forged-iron plaque matching concept headers -->
		<div
			class="relative inline-flex items-center bg-[#0f1114] p-[2px] drop-shadow-[0_6px_14px_rgba(0,0,0,0.9)]"
			style="clip-path: polygon(12px 0, calc(100% - 12px) 0, 100% 50%, calc(100% - 12px) 100%, 12px 100%, 0 50%);"
		>
			<div
				class="fl-iron relative flex items-center border-none"
				style="clip-path: polygon(11px 0, calc(100% - 11px) 0, 100% 50%, calc(100% - 11px) 100%, 11px 100%, 0 50%);"
			>
				<span
					aria-hidden="true"
					class="ml-3.5 h-1.5 w-1.5 rounded-full border border-[#0d0f12] bg-[#9b8459]"
				></span>
				<svelte:element
					this={as}
					class={`fl-gold-text font-display font-bold tracking-[0.14em] uppercase ${padClass}`}
				>
					{title}
				</svelte:element>
				<span
					aria-hidden="true"
					class="mr-3.5 h-1.5 w-1.5 rounded-full border border-[#0d0f12] bg-[#9b8459]"
				></span>
			</div>
		</div>
	{/if}
</div>
