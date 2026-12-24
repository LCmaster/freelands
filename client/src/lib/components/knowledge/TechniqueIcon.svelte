<script lang="ts">
	interface Props {
		techniqueId?: string;
		lifecycle?: string;
		effectKind?: string;
		class?: string;
	}

	let { techniqueId, lifecycle, effectKind, class: className = 'h-10 w-10' }: Props = $props();

	let kind = $derived.by(() => {
		if (
			techniqueId === '/blades/quick_slash' ||
			techniqueId === '/blades/edge_alignment' ||
			techniqueId === '/heavy_arms/overhead_smash' ||
			techniqueId === '/unarmed/palm_strike' ||
			techniqueId === '/unarmed/steadfast_breath' ||
			techniqueId === '/restoration/mend'
		) {
			return techniqueId;
		}
		if (effectKind === 'self_heal') return 'fallback:heal';
		if (lifecycle === 'passive') return 'fallback:passive';
		if (lifecycle === 'sustained') return 'fallback:sustained';
		return 'fallback:strike';
	});
</script>

<svg
	viewBox="0 0 64 64"
	fill="none"
	aria-hidden="true"
	class={`shrink-0 drop-shadow-[0_3px_4px_rgba(0,0,0,0.85)] ${className}`}
>
	{#if kind === '/blades/quick_slash'}
		<!-- Curved luminous gold-and-ivory slash trail -->
		<path
			d="M11 43 C19 16, 40 9, 55 15 C42 15, 25 24, 18 46 Z"
			fill="#d9a13b"
			stroke="#16120e"
			stroke-width="2"
			stroke-linejoin="round"
		/>
		<path d="M14 40 C22 19, 39 13, 52 16 C40 18, 26 26, 20 42 Z" fill="#fae4a8" opacity="0.92" />
		<!-- Swift speed streaks -->
		<path
			d="M13 24 L25 18 M10 32 L20 27"
			stroke="#f6cd72"
			stroke-width="2.2"
			stroke-linecap="round"
			opacity="0.8"
		/>
		<!-- Angled steel blade slicing across -->
		<path
			d="M52 24 L25 46 L21 42 L44 21 Z"
			fill="#b8c2ce"
			stroke="#16120e"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
		<path d="M52 24 L26 44 L24 42 L47 22 Z" fill="#eef2f7" opacity="0.85" />
		<!-- Brass crossguard & grip -->
		<path
			d="M17 39 L29 51 L26 54 L14 42 Z"
			fill="#c4943e"
			stroke="#16120e"
			stroke-width="2"
			stroke-linejoin="round"
		/>
		<path d="M11 52 L19 44 L22 47 L14 55 Z" fill="#5e3a20" stroke="#16120e" stroke-width="2" />
		<circle cx="11" cy="54" r="3.4" fill="#d9aa52" stroke="#16120e" stroke-width="2" />
	{:else if kind === '/blades/edge_alignment'}
		<!-- Symmetrical brass alignment sightlines & tick marks -->
		<circle
			cx="32"
			cy="30"
			r="20"
			stroke="#b88d3a"
			stroke-width="1.6"
			stroke-dasharray="4 3"
			opacity="0.85"
		/>
		<path
			d="M9 30 H19 M45 30 H55 M14 21 L20 24 M50 21 L44 24 M14 39 L20 36 M50 39 L44 36"
			stroke="#d9ad54"
			stroke-width="2"
			stroke-linecap="round"
		/>
		<!-- Upright honed blade -->
		<path
			d="M32 6 L40 20 L38 44 H26 L24 20 Z"
			fill="#9aa4b0"
			stroke="#16120e"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
		<!-- Gleaming bevel split down the center -->
		<path d="M32 7 L39 20 L37 43 H32 Z" fill="#dde5ee" />
		<line x1="32" y1="8" x2="32" y2="43" stroke="#ffffff" stroke-width="1.6" />
		<!-- Brass crossguard & hilt -->
		<path
			d="M19 44 H45 L43 49 H21 Z"
			fill="#c99b44"
			stroke="#16120e"
			stroke-width="2"
			stroke-linejoin="round"
		/>
		<rect
			x="29"
			y="49"
			width="6"
			height="8"
			rx="1"
			fill="#5e3a20"
			stroke="#16120e"
			stroke-width="2"
		/>
		<circle cx="32" cy="58" r="3" fill="#d9aa52" stroke="#16120e" stroke-width="1.8" />
		<!-- 4-point honing star glint on edge -->
		<path
			d="M32 15 L34.2 22.8 L42 25 L34.2 27.2 L32 35 L29.8 27.2 L22 25 L29.8 22.8 Z"
			fill="#fff3c4"
			stroke="#8c621c"
			stroke-width="1.1"
			stroke-linejoin="round"
		/>
	{:else if kind === '/heavy_arms/overhead_smash'}
		<!-- Cracked stone/iron impact ground -->
		<path
			d="M10 51 L22 46 L32 49 L42 46 L54 51 L48 56 H16 Z"
			fill="#4b4744"
			stroke="#16120e"
			stroke-width="2"
			stroke-linejoin="round"
		/>
		<path
			d="M24 49 L18 55 M32 49 L31 56 M40 49 L46 55"
			stroke="#1c1816"
			stroke-width="2"
			stroke-linecap="round"
		/>
		<!-- Fiery amber-orange shatter burst -->
		<path
			d="M32 48 L15 39 L24 38 L19 29 L29 36 L35 28 L37 37 L48 34 L41 42 L51 45 Z"
			fill="#e07a22"
			stroke="#16120e"
			stroke-width="1.6"
			stroke-linejoin="round"
		/>
		<path d="M32 47 L21 40 L29 41 L32 34 L36 41 L45 41 Z" fill="#fde08d" />
		<!-- Sparks -->
		<circle cx="16" cy="30" r="2" fill="#f7c85c" />
		<circle cx="48" cy="27" r="2.2" fill="#f59e0b" />
		<circle cx="45" cy="19" r="1.6" fill="#fde68a" />
		<!-- Heavy bearded war-axe smashing downward -->
		<path
			d="M14 14 L18 10 L40 34 L36 38 Z"
			fill="#7c522e"
			stroke="#16120e"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
		<path
			d="M30 20 C39 14, 51 17, 54 27 C49 36, 40 42, 30 43 L28 33 Z"
			fill="#7f8994"
			stroke="#16120e"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
		<path
			d="M49 21 C53 26, 51 34, 41 40"
			stroke="#e2e8f0"
			stroke-width="2.4"
			stroke-linecap="round"
		/>
		<rect
			x="28"
			y="26"
			width="8"
			height="7"
			rx="1.2"
			transform="rotate(47 32 29.5)"
			fill="#4e555e"
			stroke="#16120e"
			stroke-width="1.8"
		/>
	{:else if kind === '/unarmed/palm_strike'}
		<!-- Bold concentric golden-amber kinetic shockwave arcs -->
		<path
			d="M41 12 C52 21, 52 43, 41 52"
			stroke="#f5c04e"
			stroke-width="4"
			stroke-linecap="round"
		/>
		<path
			d="M41 12 C52 21, 52 43, 41 52"
			stroke="#fff0be"
			stroke-width="1.6"
			stroke-linecap="round"
		/>
		<path
			d="M49 17 C57 25, 57 39, 49 47"
			stroke="#d97706"
			stroke-width="3.2"
			stroke-linecap="round"
		/>
		<path
			d="M35 20 C42 26, 42 38, 35 44"
			stroke="#fde68a"
			stroke-width="2.5"
			stroke-linecap="round"
		/>
		<!-- Motion speed lines -->
		<path
			d="M8 24 H18 M6 32 H15 M9 40 H19"
			stroke="#e09f42"
			stroke-width="2.2"
			stroke-linecap="round"
			opacity="0.8"
		/>
		<!-- Open martial palm striking forward -->
		<path
			d="M15 26 C15 23, 19 22, 22 24 L27 21 C29 18, 34 19, 34 22 L38 22 C41 22, 42 26, 39 28 L41 31 C43 34, 41 37, 38 37 L36 42 C34 45, 29 46, 24 44 L17 44 C14 44, 13 40, 14 35 Z"
			fill="#d9a06c"
			stroke="#16120e"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
		<!-- Cloth wrist wrap -->
		<rect
			x="11"
			y="25"
			width="7"
			height="19"
			rx="2"
			fill="#9a3c32"
			stroke="#16120e"
			stroke-width="2"
		/>
		<line x1="11" y1="31" x2="18" y2="31" stroke="#c86b5e" stroke-width="1.5" />
		<line x1="11" y1="38" x2="18" y2="38" stroke="#6b231d" stroke-width="1.5" />
		<!-- Palm crease & glow highlight -->
		<path
			d="M27 28 C31 30, 32 35, 28 38"
			stroke="#996136"
			stroke-width="1.8"
			stroke-linecap="round"
		/>
		<circle cx="38" cy="31" r="2.2" fill="#fff5cc" opacity="0.85" />
	{:else if kind === '/unarmed/steadfast_breath'}
		<!-- Outer swirling wind / breath spirals -->
		<path
			d="M12 31 C11 17, 23 9, 37 11 C46 13, 52 20, 49 27 C47 32, 40 31, 41 25"
			stroke="#5ec78a"
			stroke-width="3.6"
			stroke-linecap="round"
		/>
		<path
			d="M12 31 C11 17, 23 9, 37 11 C46 13, 52 20, 49 27"
			stroke="#c6f5d5"
			stroke-width="1.4"
			stroke-linecap="round"
		/>
		<path
			d="M52 33 C53 47, 41 55, 27 53 C18 51, 12 44, 15 37 C17 32, 24 33, 23 39"
			stroke="#48a875"
			stroke-width="3.6"
			stroke-linecap="round"
		/>
		<path
			d="M52 33 C53 47, 41 55, 27 53 C18 51, 12 44, 15 37"
			stroke="#a8ebc2"
			stroke-width="1.4"
			stroke-linecap="round"
		/>
		<!-- Subtle indigo focus ring & motes -->
		<circle
			cx="32"
			cy="32"
			r="14"
			stroke="#818cf8"
			stroke-width="1.8"
			stroke-dasharray="5 4"
			opacity="0.9"
		/>
		<circle cx="19" cy="18" r="2.2" fill="#a5b4fc" stroke="#16120e" stroke-width="1.2" />
		<circle cx="45" cy="46" r="2.2" fill="#a5b4fc" stroke="#16120e" stroke-width="1.2" />
		<circle cx="48" cy="18" r="1.6" fill="#c7d2fe" />
		<circle cx="16" cy="46" r="1.6" fill="#c7d2fe" />
		<!-- Serene emerald-gold vitality core -->
		<circle cx="32" cy="32" r="9.5" fill="#2d7a53" stroke="#16120e" stroke-width="2" />
		<circle cx="32" cy="32" r="6" fill="#f3d27a" />
		<circle cx="30" cy="30" r="2.2" fill="#fff7d6" />
	{:else if kind === '/restoration/mend'}
		<!-- Curving golden-emerald cradling arcs knitting upward -->
		<path
			d="M17 51 C10 40, 12 24, 24 14 C19 25, 19 38, 26 48 Z"
			fill="#4ca86e"
			stroke="#16120e"
			stroke-width="2"
			stroke-linejoin="round"
		/>
		<path
			d="M47 51 C54 40, 52 24, 40 14 C45 25, 45 38, 38 48 Z"
			fill="#4ca86e"
			stroke="#16120e"
			stroke-width="2"
			stroke-linejoin="round"
		/>
		<path
			d="M20 47 C16 38, 17 28, 22 20 M44 47 C48 38, 47 28, 42 20"
			stroke="#b8f0c8"
			stroke-width="1.5"
			stroke-linecap="round"
		/>
		<!-- Soft golden restorative halo -->
		<circle cx="32" cy="30" r="12" fill="#e8be5a" opacity="0.28" />
		<!-- Warm golden sunburst star -->
		<path
			d="M32 9 L36.2 24.8 L52 29 L36.2 33.2 L32 49 L27.8 33.2 L12 29 L27.8 24.8 Z"
			fill="#f2c85b"
			stroke="#16120e"
			stroke-width="2"
			stroke-linejoin="round"
		/>
		<path
			d="M32 16 L34.6 26.4 L45 29 L34.6 31.6 L32 42 L29.4 31.6 L19 29 L29.4 26.4 Z"
			fill="#fff3c4"
		/>
		<!-- Rising sparkles -->
		<circle cx="32" cy="54" r="2.2" fill="#a7f3d0" stroke="#16120e" stroke-width="1.2" />
		<circle cx="24" cy="12" r="1.7" fill="#fde68a" />
		<circle cx="40" cy="12" r="1.7" fill="#fde68a" />
	{:else if kind === 'fallback:heal'}
		<!-- Restorative star fallback -->
		<circle cx="32" cy="32" r="16" fill="#2e6f49" stroke="#16120e" stroke-width="2.2" />
		<path
			d="M32 14 L36.2 27.8 L50 32 L36.2 36.2 L32 50 L27.8 36.2 L14 32 L27.8 27.8 Z"
			fill="#f2c85b"
			stroke="#16120e"
			stroke-width="2"
			stroke-linejoin="round"
		/>
	{:else if kind === 'fallback:passive'}
		<!-- Engraved brass diamond/chevron fallback -->
		<path
			d="M32 10 L52 32 L32 54 L12 32 Z"
			fill="#6b5129"
			stroke="#16120e"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
		<path
			d="M32 18 L44 32 L32 46 L20 32 Z"
			fill="#d9ad54"
			stroke="#16120e"
			stroke-width="1.6"
			stroke-linejoin="round"
		/>
		<path d="M26 33 L32 27 L38 33" stroke="#fff3c4" stroke-width="2.4" stroke-linecap="round" />
	{:else if kind === 'fallback:sustained'}
		<!-- Twin orbiting aura rings fallback -->
		<ellipse
			cx="32"
			cy="32"
			rx="21"
			ry="10"
			transform="rotate(-35 32 32)"
			stroke="#5ec78a"
			stroke-width="3.2"
		/>
		<ellipse
			cx="32"
			cy="32"
			rx="21"
			ry="10"
			transform="rotate(35 32 32)"
			stroke="#d9ad54"
			stroke-width="3.2"
		/>
		<circle cx="32" cy="32" r="6" fill="#fde68a" stroke="#16120e" stroke-width="2" />
	{:else}
		<!-- Sweeping steel blade fallback -->
		<path
			d="M12 44 C20 18, 39 11, 53 16 C40 17, 25 25, 19 45 Z"
			fill="#d9a13b"
			stroke="#16120e"
			stroke-width="2"
		/>
		<path d="M51 22 L24 46 L20 42 L44 19 Z" fill="#cbd5e1" stroke="#16120e" stroke-width="2" />
		<path d="M16 39 L27 50 L24 53 L13 42 Z" fill="#c4943e" stroke="#16120e" stroke-width="2" />
	{/if}
</svg>
