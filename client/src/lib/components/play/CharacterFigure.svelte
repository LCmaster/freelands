<script lang="ts">
	import type { ItemSummarySnapshot } from '#lib/protocol/index.ts';

	interface Props {
		equipment: Record<string, ItemSummarySnapshot>;
		class?: string;
	}

	let { equipment, class: className = 'h-48 w-28' }: Props = $props();

	let headId = $derived(equipment.head?.definition_id ?? '');
	let bodyId = $derived(equipment.body?.definition_id ?? '');
	let mainHandId = $derived(equipment.main_hand?.definition_id ?? '');
</script>

<svg viewBox="0 0 120 210" fill="none" aria-hidden="true" class={className}>
	<!-- Ground shadow -->
	<ellipse cx="60" cy="196" rx="34" ry="7" fill="#090705" opacity="0.72" />

	<!-- Travel cloak behind shoulders -->
	<path d="M36 52 L84 52 L88 128 L32 128 Z" fill="#2b241d" stroke="#120d09" stroke-width="2" />

	<!-- Legs / trousers -->
	<path d="M46 122 L57 122 L55 168 L45 168 Z" fill="#463d34" stroke="#120d09" stroke-width="2" />
	<path d="M63 122 L74 122 L75 168 L65 168 Z" fill="#463d34" stroke="#120d09" stroke-width="2" />

	<!-- Boots -->
	<path
		d="M44 162 L56 162 L55 190 L40 190 C40 185, 43 183, 44 180 Z"
		fill="#533722"
		stroke="#120d09"
		stroke-width="2"
		stroke-linejoin="round"
	/>
	<path
		d="M64 162 L76 162 L76 180 C77 183, 80 185, 80 190 L65 190 Z"
		fill="#533722"
		stroke="#120d09"
		stroke-width="2"
		stroke-linejoin="round"
	/>

	<!-- Torso / armor -->
	{#if bodyId === '/armor/boiled_leather_jerkin'}
		<path
			d="M36 54 L84 54 L80 124 L40 124 Z"
			fill="#6d4122"
			stroke="#120d09"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
		<path d="M60 56 L60 124" stroke="#3c210e" stroke-width="2" />
		<path d="M44 68 L76 68 M43 84 L77 84" stroke="#8d5832" stroke-width="1.4" />
	{:else if bodyId === '/armor/padded_tunic'}
		<path
			d="M36 54 L84 54 L80 124 L40 124 Z"
			fill="#947c59"
			stroke="#120d09"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
		<path
			d="M44 64 L76 86 M44 82 L76 104 M76 64 L44 86 M76 82 L44 104"
			stroke="#6a5438"
			stroke-width="1.3"
		/>
	{:else}
		<path
			d="M37 54 L83 54 L79 124 L41 124 Z"
			fill="#5e5244"
			stroke="#120d09"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
	{/if}

	<!-- Belt & brass buckle -->
	<rect x="40" y="108" width="40" height="8" fill="#3a2415" stroke="#120d09" stroke-width="1.8" />
	<rect
		x="56"
		y="107"
		width="8"
		height="10"
		rx="1"
		fill="#c99944"
		stroke="#120d09"
		stroke-width="1.4"
	/>

	<!-- Arms & bracers -->
	<path
		d="M37 56 L26 84 L29 116 L37 116 L37 88 L42 74 Z"
		fill={bodyId ? '#76583e' : '#584c40'}
		stroke="#120d09"
		stroke-width="2"
		stroke-linejoin="round"
	/>
	<path
		d="M83 56 L94 84 L91 116 L83 116 L83 88 L78 74 Z"
		fill={bodyId ? '#76583e' : '#584c40'}
		stroke="#120d09"
		stroke-width="2"
		stroke-linejoin="round"
	/>
	<rect
		x="27"
		y="96"
		width="10"
		height="16"
		rx="2"
		fill="#4f331f"
		stroke="#120d09"
		stroke-width="1.6"
	/>
	<rect
		x="83"
		y="96"
		width="10"
		height="16"
		rx="2"
		fill="#4f331f"
		stroke="#120d09"
		stroke-width="1.6"
	/>
	<circle cx="32" cy="119" r="5" fill="#bfa184" stroke="#120d09" stroke-width="1.6" />
	<circle cx="88" cy="119" r="5" fill="#bfa184" stroke="#120d09" stroke-width="1.6" />

	<!-- Equipped main-hand weapon accent -->
	{#if mainHandId === '/weapons/woodcutters_axe'}
		<line
			x1="29"
			y1="106"
			x2="18"
			y2="152"
			stroke="#6f4826"
			stroke-width="4"
			stroke-linecap="round"
		/>
		<path
			d="M12 138 C17 136, 22 140, 22 148 L15 148 Z"
			fill="#9aa4b0"
			stroke="#120d09"
			stroke-width="1.6"
		/>
	{:else if mainHandId}
		<path
			d="M28 119 L14 152 L17 154 L31 121 Z"
			fill="#aeb7c4"
			stroke="#120d09"
			stroke-width="1.6"
		/>
		<line
			x1="24"
			y1="115"
			x2="34"
			y2="122"
			stroke="#b98a3f"
			stroke-width="3"
			stroke-linecap="round"
		/>
	{/if}

	<!-- Neck & Head -->
	<rect x="55" y="43" width="10" height="12" fill="#b49476" stroke="#120d09" stroke-width="1.6" />
	<circle cx="60" cy="30" r="14" fill="#c9a788" stroke="#120d09" stroke-width="2" />
	<!-- Hair / beard -->
	<path d="M48 34 C50 42, 70 42, 72 34 C70 39, 50 39, 48 34 Z" fill="#46301f" />
	<circle cx="55" cy="29" r="1.4" fill="#1e150e" />
	<circle cx="65" cy="29" r="1.4" fill="#1e150e" />

	{#if headId}
		<!-- Equipped leather cap -->
		<path
			d="M45 27 C45 14, 75 14, 75 27 L73 35 L70 32 L70 25 L50 25 L50 32 L47 35 Z"
			fill="#7b4e2b"
			stroke="#120d09"
			stroke-width="2"
			stroke-linejoin="round"
		/>
		<path d="M48 25 L72 25" stroke="#472b16" stroke-width="2" />
	{:else}
		<path
			d="M46 27 C46 16, 74 16, 74 27 C69 21, 51 21, 46 27 Z"
			fill="#4e3422"
			stroke="#120d09"
			stroke-width="1.8"
		/>
	{/if}
</svg>
