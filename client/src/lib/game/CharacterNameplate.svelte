<script lang="ts">
	import { HTML } from '@threlte/extras';
	import type { HealthSnapshot } from './types';

	interface Props {
		name?: string;
		health?: HealthSnapshot;
		isLocalPlayer: boolean;
		positionY?: number;
	}

	let { name, health, isLocalPlayer, positionY = 2.9 }: Props = $props();

	let isDead = $derived(Boolean(health && health.current <= 0));

	let healthPercent = $derived(
		health && health.maximum > 0
			? Math.max(0, Math.min(100, (health.current / health.maximum) * 100))
			: 0
	);

	let barColorClass = $derived(
		healthPercent > 50 ? 'bg-emerald-500' : healthPercent > 25 ? 'bg-amber-500' : 'bg-red-600'
	);
</script>

<HTML position={[0, positionY, 0]} center pointerEvents="none">
	<div class="flex flex-col items-center gap-1 select-none" class:opacity-75={isDead}>
		{#if name}
			<div
				class="text-[12px] leading-tight font-semibold tracking-wide whitespace-nowrap [text-shadow:-1px_-1px_0_rgba(0,0,0,0.9),1px_-1px_0_rgba(0,0,0,0.9),-1px_1px_0_rgba(0,0,0,0.9),1px_1px_0_rgba(0,0,0,0.9),0_0_4px_rgba(0,0,0,0.8)]"
				class:text-[#f4d793]={isLocalPlayer && !isDead}
				class:text-[#ece4d3]={!isLocalPlayer && !isDead}
				class:text-[#a8a29e]={isDead}
			>
				{name}
			</div>
		{/if}

		{#if health}
			<div
				class="relative h-3 w-24 overflow-hidden rounded-xs border bg-[#141210]/90 shadow-md {isDead
					? 'border-red-900/80'
					: 'border-[#565b64]'}"
			>
				<div
					class="h-full transition-[width] duration-150 ease-out {barColorClass}"
					style:width="{healthPercent}%"
				></div>
				<span
					class="absolute inset-0 flex items-center justify-center text-[9px] leading-none font-bold drop-shadow-[0_1px_1px_rgba(0,0,0,0.95)]"
					class:text-white={!isDead}
					class:text-red-300={isDead}
				>
					{isDead ? `Dead · 0/${health.maximum}` : `${health.current}/${health.maximum}`}
				</span>
			</div>
		{/if}
	</div>
</HTML>
