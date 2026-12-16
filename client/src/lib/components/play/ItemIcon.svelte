<script lang="ts">
	import type { ItemSummarySnapshot } from '#lib/protocol/index.ts';

	interface Props {
		item?: Pick<ItemSummarySnapshot, 'definition_id' | 'category' | 'slot' | 'type'>;
		emptySlot?: string;
		class?: string;
	}

	let { item, emptySlot, class: className = 'h-10 w-10' }: Props = $props();

	let kind = $derived.by(() => {
		if (!item) return emptySlot ? `empty:${emptySlot}` : 'empty:default';
		const id = item.definition_id;
		if (
			id === '/weapons/rusty_dagger' ||
			id === '/weapons/worn_shortsword' ||
			id === '/weapons/woodcutters_axe' ||
			id === '/armor/leather_cap' ||
			id === '/armor/padded_tunic' ||
			id === '/armor/boiled_leather_jerkin' ||
			id === '/materials/rat_tail' ||
			id === '/materials/rabbit_pelt' ||
			id === '/materials/wolf_pelt' ||
			id === '/currency/gold_coin' ||
			id === '/consumables/hearty_bread' ||
			id === '/consumables/minor_healing_potion' ||
			id === '/consumables/travelers_tonic'
		) {
			return id;
		}
		if (item.type === 'currency' || item.category === 'currency') return 'fallback:currency';
		if (item.type === 'consumable' || item.category === 'consumables') return 'fallback:consumable';
		if (item.category === 'weapons' || item.slot === 'main_hand') return 'fallback:weapon';
		if (item.slot === 'head') return 'fallback:head';
		if (item.category === 'armor' || item.slot === 'body') return 'fallback:armor';
		if (item.type === 'material' || item.category === 'materials') return 'fallback:material';
		return 'fallback:satchel';
	});
</script>

<svg
	viewBox="0 0 64 64"
	fill="none"
	aria-hidden="true"
	class={`shrink-0 drop-shadow-[0_3px_4px_rgba(0,0,0,0.85)] ${className}`}
>
	{#if kind === '/weapons/rusty_dagger'}
		<!-- Angled rusty dagger -->
		<path d="M49 11 L26 36 L22 32 L42 13 Z" fill="#9ea6b0" stroke="#181512" stroke-width="2" />
		<path d="M49 11 L28 33 L26 31 L44 13 Z" fill="#ced5de" opacity="0.7" />
		<path
			d="M36 22 L40 19 M31 28 L34 26"
			stroke="#784226"
			stroke-width="2"
			stroke-linecap="round"
		/>
		<path
			d="M19 30 L32 43 L29 46 L16 33 Z"
			fill="#8e6b36"
			stroke="#181512"
			stroke-width="2"
			stroke-linejoin="round"
		/>
		<path d="M13 48 L22 38 L25 41 L16 51 Z" fill="#6b4426" stroke="#181512" stroke-width="2" />
		<circle cx="13" cy="51" r="3.5" fill="#b7883f" stroke="#181512" stroke-width="2" />
	{:else if kind === '/weapons/worn_shortsword' || kind === 'fallback:weapon'}
		<!-- Balanced steel shortsword -->
		<path d="M52 10 L26 38 L22 34 L45 11 Z" fill="#adb6c2" stroke="#141619" stroke-width="2" />
		<path d="M52 10 L25 36 L23.5 34.5 L47 11.5 Z" fill="#e2e8f0" opacity="0.75" />
		<line x1="25" y1="35" x2="46" y2="14" stroke="#5b636e" stroke-width="1.3" />
		<path
			d="M18 30 C23 36, 28 41, 34 46 L31 49 C25 44, 20 39, 15 33 Z"
			fill="#9aa2ad"
			stroke="#141619"
			stroke-width="2"
		/>
		<path d="M13 48 L23 38 L26 41 L16 51 Z" fill="#4f3320" stroke="#141619" stroke-width="2" />
		<circle cx="13" cy="51" r="3.8" fill="#8b949e" stroke="#141619" stroke-width="2" />
	{:else if kind === '/weapons/woodcutters_axe'}
		<!-- Heavy bearded woodcutter axe -->
		<path
			d="M15 53 C21 43, 30 33, 44 17 L48 20 C35 35, 25 46, 19 56 Z"
			fill="#7c522e"
			stroke="#17120d"
			stroke-width="2"
		/>
		<path
			d="M36 14 C46 13, 52 21, 52 33 C45 35, 38 32, 34 26 L38 20 Z"
			fill="#88929c"
			stroke="#141619"
			stroke-width="2"
			stroke-linejoin="round"
		/>
		<path
			d="M47 16 C51 21, 52 27, 51 33"
			stroke="#dce3ec"
			stroke-width="2.2"
			stroke-linecap="round"
		/>
		<rect
			x="34"
			y="18"
			width="7"
			height="6"
			rx="1"
			transform="rotate(-42 37 21)"
			fill="#5b626c"
			stroke="#141619"
			stroke-width="1.6"
		/>
	{:else if kind === '/armor/leather_cap' || kind === 'fallback:head'}
		<!-- Stitched hide leather cap -->
		<path
			d="M14 38 C14 20, 22 13, 32 13 C42 13, 50 20, 50 38 L46 47 L40 43 L40 36 L24 36 L24 43 L18 47 Z"
			fill="#794d2b"
			stroke="#18110b"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
		<path
			d="M18 35 C22 20, 28 16, 32 15 C36 16, 42 20, 46 35"
			stroke="#a67247"
			stroke-width="1.5"
		/>
		<path
			d="M32 13 L32 35 M20 35 L44 35"
			stroke="#472b16"
			stroke-width="1.5"
			stroke-dasharray="2.5 2.5"
		/>
		<path
			d="M16 37 C23 33, 41 33, 48 37"
			stroke="#533219"
			stroke-width="3"
			stroke-linecap="round"
		/>
	{:else if kind === '/armor/padded_tunic' || kind === 'fallback:armor'}
		<!-- Quilted linen gambeson tunic -->
		<path
			d="M21 13 L26 16 L38 16 L43 13 L53 22 L47 31 L43 27 L43 52 L21 52 L21 27 L17 31 L11 22 Z"
			fill="#9a8360"
			stroke="#1b150e"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
		<path
			d="M26 16 L32 23 L38 16"
			fill="#63482e"
			stroke="#1b150e"
			stroke-width="1.8"
			stroke-linejoin="round"
		/>
		<path
			d="M24 27 L40 39 M24 36 L40 48 M40 27 L24 39 M40 36 L24 48"
			stroke="#6d583c"
			stroke-width="1.2"
		/>
		<rect x="21" y="38" width="22" height="4" fill="#593a21" stroke="#1b150e" stroke-width="1.5" />
		<rect x="30" y="37.5" width="4" height="5" fill="#c59746" stroke="#1b150e" stroke-width="1.2" />
	{:else if kind === '/armor/boiled_leather_jerkin'}
		<!-- Hardened leather cuirass jerkin -->
		<path
			d="M20 13 L26 18 L38 18 L44 13 L48 21 L44 30 L44 52 L20 52 L20 30 L16 21 Z"
			fill="#693e20"
			stroke="#170f09"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
		<path d="M32 18 L32 52" stroke="#391f0e" stroke-width="2" />
		<path d="M23 23 L41 23 M22 33 L42 33 M22 43 L42 43" stroke="#8a5630" stroke-width="1.4" />
		<circle cx="29" cy="27" r="1.6" fill="#d3a34e" />
		<circle cx="29" cy="37" r="1.6" fill="#d3a34e" />
		<circle cx="29" cy="47" r="1.6" fill="#d3a34e" />
		<rect x="20" y="36" width="24" height="4" fill="#442511" stroke="#170f09" stroke-width="1.4" />
		<rect
			x="29.5"
			y="35.5"
			width="5"
			height="5"
			fill="#cfa04d"
			stroke="#170f09"
			stroke-width="1.2"
		/>
	{:else if kind === '/materials/rat_tail'}
		<!-- Coiled rat tail -->
		<path
			d="M17 45 C12 36, 17 22, 30 19 C43 16, 48 25, 42 33 C36 40, 26 37, 29 29 C31 24, 37 26, 37 31 C37 38, 46 44, 51 47"
			stroke="#18120e"
			stroke-width="6.5"
			stroke-linecap="round"
		/>
		<path
			d="M17 45 C12 36, 17 22, 30 19 C43 16, 48 25, 42 33 C36 40, 26 37, 29 29 C31 24, 37 26, 37 31 C37 38, 46 44, 51 47"
			stroke="#a17b72"
			stroke-width="3.6"
			stroke-linecap="round"
		/>
		<path
			d="M19 41 L21 39 M21 29 L24 31 M34 19 L34 22 M43 27 L40 28"
			stroke="#6d4c45"
			stroke-width="1.2"
		/>
	{:else if kind === '/materials/rabbit_pelt' || kind === 'fallback:material'}
		<!-- Stretched rabbit pelt -->
		<path
			d="M23 14 C27 12, 37 12, 41 14 L48 22 C44 27, 45 36, 49 44 L41 51 C36 47, 28 47, 23 51 L15 44 C19 36, 20 27, 16 22 Z"
			fill="#c8b391"
			stroke="#1a140e"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
		<path
			d="M26 21 C30 19, 34 19, 38 21 L40 41 C35 39, 29 39, 24 41 Z"
			fill="#e0cfb2"
			opacity="0.7"
		/>
		<circle cx="32" cy="18" r="2.2" fill="#8b7355" />
	{:else if kind === '/materials/wolf_pelt'}
		<!-- Thick grey-brown wolf pelt -->
		<path
			d="M21 12 L27 17 L32 13 L37 17 L43 12 L50 23 L45 31 L50 45 L41 52 L32 47 L23 52 L14 45 L19 31 L14 23 Z"
			fill="#6d6963"
			stroke="#161514"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
		<path d="M26 22 L32 19 L38 22 L39 42 L32 44 L25 42 Z" fill="#8f877d" opacity="0.65" />
		<path d="M32 19 L32 44 M25 28 L39 28" stroke="#45413d" stroke-width="1.4" />
	{:else if kind === '/currency/gold_coin' || kind === 'fallback:currency'}
		<!-- Stacked gold coins -->
		<circle cx="24" cy="38" r="11" fill="#b48024" stroke="#1b1306" stroke-width="2" />
		<circle cx="24" cy="38" r="7.5" fill="#d9a63c" />
		<circle cx="39" cy="36" r="11" fill="#c9932b" stroke="#1b1306" stroke-width="2" />
		<circle cx="39" cy="36" r="7.5" fill="#f0c45c" />
		<circle cx="31" cy="24" r="11.5" fill="#e5b343" stroke="#1b1306" stroke-width="2" />
		<circle cx="31" cy="24" r="8" fill="#f8d87a" />
		<path d="M31 18 L33 24 L31 30 L29 24 Z" fill="#b87e1b" />
	{:else if kind === '/consumables/hearty_bread'}
		<!-- Crusty scored bread loaf -->
		<path
			d="M12 37 C12 24, 21 17, 32 17 C43 17, 52 24, 52 37 C52 44, 45 48, 32 48 C19 48, 12 44, 12 37 Z"
			fill="#b8742b"
			stroke="#1c1106"
			stroke-width="2.2"
		/>
		<path
			d="M15 35 C16 25, 23 20, 32 20 C41 20, 48 25, 49 35 C42 39, 22 39, 15 35 Z"
			fill="#d99a49"
		/>
		<path
			d="M23 24 L27 31 M32 22 L35 30 M40 24 L42 31"
			stroke="#f3cf8a"
			stroke-width="2.2"
			stroke-linecap="round"
		/>
	{:else if kind === '/consumables/minor_healing_potion' || kind === 'fallback:consumable'}
		<!-- Ruby healing potion vial -->
		<rect
			x="27"
			y="10"
			width="10"
			height="6"
			rx="1.5"
			fill="#8b5d34"
			stroke="#17110b"
			stroke-width="2"
		/>
		<path
			d="M25 16 L39 16 L36 22 L46 31 C49 34, 49 44, 44 49 C39 53, 25 53, 20 49 C15 44, 15 34, 18 31 L28 22 Z"
			fill="#536878"
			fill-opacity="0.35"
			stroke="#15191f"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
		<path
			d="M19 35 C25 33, 39 33, 45 35 C47 39, 46 45, 42 48 C37 51, 27 51, 22 48 C18 45, 17 39, 19 35 Z"
			fill="#b8242e"
		/>
		<path
			d="M22 37 C27 35, 34 35, 38 37"
			stroke="#f27d7d"
			stroke-width="2"
			stroke-linecap="round"
		/>
		<path
			d="M23 29 L20 33"
			stroke="#dce7f2"
			stroke-width="2"
			stroke-linecap="round"
			opacity="0.8"
		/>
	{:else if kind === '/consumables/travelers_tonic'}
		<!-- Amber-emerald stamina tonic flask -->
		<rect
			x="27"
			y="10"
			width="10"
			height="6"
			rx="1.5"
			fill="#8b5d34"
			stroke="#17110b"
			stroke-width="2"
		/>
		<path
			d="M26 16 L38 16 L36 23 L45 29 L45 48 C45 51, 41 53, 32 53 C23 53, 19 51, 19 48 L19 29 L28 23 Z"
			fill="#536878"
			fill-opacity="0.35"
			stroke="#15191f"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
		<path d="M21 34 L43 34 L43 47 C43 49, 39 51, 32 51 C25 51, 21 49, 21 47 Z" fill="#469648" />
		<path d="M21 34 C26 32, 38 32, 43 34" stroke="#a6e27c" stroke-width="2" />
		<path d="M27 20 L37 20 M26 23 L38 23" stroke="#a37a47" stroke-width="1.8" />
	{:else if kind === 'empty:head'}
		<!-- Faint helm silhouette -->
		<path
			d="M20 38 C20 22, 25 16, 32 16 C39 16, 44 22, 44 38 L42 46 L36 42 L36 35 L28 35 L28 42 L22 46 Z"
			fill="#3c2f23"
			opacity="0.55"
		/>
	{:else if kind === 'empty:main_hand'}
		<!-- Faint sword silhouette -->
		<path d="M46 16 L27 36 L24 33 L42 15 Z" fill="#3c2f23" opacity="0.55" />
		<path d="M20 31 L31 42 L28 44 L17 33 Z" fill="#3c2f23" opacity="0.55" />
		<path d="M16 45 L24 37 L26 39 L18 47 Z" fill="#3c2f23" opacity="0.55" />
	{:else if kind === 'empty:body'}
		<!-- Faint chest armor silhouette -->
		<path
			d="M22 17 L27 21 L37 21 L42 17 L48 25 L43 30 L41 27 L41 47 L23 47 L23 27 L21 30 L16 25 Z"
			fill="#3c2f23"
			opacity="0.55"
		/>
	{:else if kind === 'empty:off_hand'}
		<!-- Faint shield silhouette -->
		<path
			d="M20 18 L32 14 L44 18 L43 34 C42 42, 37 48, 32 51 C27 48, 22 42, 21 34 Z"
			fill="#3c2f23"
			opacity="0.55"
		/>
		<path
			d="M23 21 L32 18 L41 21 L40 34 C39 40, 36 45, 32 47 C28 45, 25 40, 24 34 Z"
			stroke="#524030"
			stroke-width="1.5"
			opacity="0.6"
		/>
	{:else if kind === 'empty:feet'}
		<!-- Faint boots silhouette -->
		<path d="M18 20 L28 20 L28 41 L32 43 L32 47 L18 47 Z" fill="#3c2f23" opacity="0.55" />
		<path d="M35 20 L45 20 L45 41 L49 43 L49 47 L35 47 Z" fill="#3c2f23" opacity="0.55" />
	{:else}
		<!-- Generic satchel fallback -->
		<rect
			x="16"
			y="22"
			width="32"
			height="28"
			rx="4"
			fill="#6f4a2a"
			stroke="#18110b"
			stroke-width="2"
		/>
		<path d="M16 28 L48 28 L45 36 L19 36 Z" fill="#895e37" stroke="#18110b" stroke-width="1.8" />
		<rect
			x="29"
			y="32"
			width="6"
			height="6"
			rx="1"
			fill="#d3a34e"
			stroke="#18110b"
			stroke-width="1.3"
		/>
	{/if}
</svg>
