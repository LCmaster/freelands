<script lang="ts">
	interface Props {
		visible: boolean;
		message?: string;
		subtitle?: string;
	}

	let { visible, message = 'You died', subtitle = '' }: Props = $props();
</script>

<div
	aria-hidden={!visible}
	class="fixed inset-0 z-40 flex items-center justify-center bg-black transition-opacity select-none {visible
		? 'pointer-events-auto opacity-100 duration-[3000ms] ease-in'
		: 'pointer-events-none opacity-0 duration-700 ease-out'}"
>
	<div class="flex flex-col items-center gap-3 px-4 text-center">
		<p
			class="font-display text-5xl font-bold tracking-[0.18em] text-[#b91c1c] drop-shadow-[0_4px_24px_rgba(185,28,28,0.45)] sm:text-6xl"
		>
			{message}
		</p>
		{#if subtitle}
			<p class="font-display text-lg tracking-[0.14em] text-[#c5b9a3] sm:text-xl">
				{subtitle}
			</p>
		{/if}
	</div>
</div>
