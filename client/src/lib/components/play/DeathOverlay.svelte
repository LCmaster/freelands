<script lang="ts">
	interface Props {
		visible: boolean;
	}

	let { visible }: Props = $props();
</script>

<div
	aria-hidden={!visible}
	class="fixed inset-0 z-40 flex items-center justify-center bg-black transition-opacity select-none {visible
		? 'pointer-events-auto opacity-100 duration-[3000ms] ease-in'
		: 'pointer-events-none opacity-0 duration-700 ease-out'}"
>
	<p
		class="text-center font-display text-5xl font-bold tracking-[0.18em] text-[#b91c1c] drop-shadow-[0_4px_24px_rgba(185,28,28,0.45)] sm:text-6xl"
	>
		You died
	</p>
</div>
