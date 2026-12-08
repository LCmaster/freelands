<script lang="ts">
	interface Props {
		class?: string;
		label?: string;
	}

	let { class: className = '', label = 'Character appearance not yet chosen' }: Props = $props();
</script>

<svg
	role="img"
	aria-label={label}
	viewBox="0 0 200 320"
	class={className}
	xmlns="http://www.w3.org/2000/svg"
>
	<defs>
		<linearGradient id="portrait-body" x1="0" y1="0" x2="0" y2="1">
			<stop offset="0" stop-color="#3a2f22" />
			<stop offset="1" stop-color="#17120d" />
		</linearGradient>
	</defs>
	<!-- Silhouette: head + shoulders/torso + legs -->
	<circle cx="100" cy="62" r="34" fill="url(#portrait-body)" stroke="#9c783b" stroke-width="2" />
	<path
		d="M52 120 Q100 98 148 120 L160 214 L138 218 L134 312 L106 312 L100 232 L94 312 L66 312 L62 218 L40 214 Z"
		fill="url(#portrait-body)"
		stroke="#9c783b"
		stroke-width="2"
		stroke-linejoin="round"
	/>
	<text
		x="100"
		y="190"
		text-anchor="middle"
		font-size="88"
		font-weight="700"
		fill="#ecd091"
		opacity="0.9"
		font-family="serif">?</text
	>
</svg>
