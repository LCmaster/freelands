<script lang="ts">
	import { HTML } from '@threlte/extras';
	import type { HealthSnapshot, ResourceSnapshot } from './types';

	interface Props {
		name?: string;
		health?: HealthSnapshot;
		stamina?: ResourceSnapshot;
		isLocalPlayer: boolean;
		positionY?: number;
	}

	let { name, health, stamina, isLocalPlayer, positionY = 2.9 }: Props = $props();

	let isDead = $derived(Boolean(health && health.current <= 0));

	let healthPercent = $derived(
		health && health.maximum > 0
			? Math.max(0, Math.min(100, (health.current / health.maximum) * 100))
			: 0
	);

	let staminaPercent = $derived(
		stamina && stamina.maximum > 0
			? Math.max(0, Math.min(100, (stamina.current / stamina.maximum) * 100))
			: 0
	);

	let barColorClass = $derived(
		healthPercent > 50 ? 'bg-emerald-500' : healthPercent > 25 ? 'bg-amber-500' : 'bg-red-600'
	);
</script>

<HTML position={[0, positionY, 0]} center pointerEvents="none">
	<div class="flex flex-col items-center gap-1 select-none" class:opacity-75={isDead}>
		{#if name || isDead}
			<div
				class="inline-flex items-center gap-1 text-[12px] leading-tight font-semibold tracking-wide whitespace-nowrap [text-shadow:-1px_-1px_0_rgba(0,0,0,0.9),1px_-1px_0_rgba(0,0,0,0.9),-1px_1px_0_rgba(0,0,0,0.9),1px_1px_0_rgba(0,0,0,0.9),0_0_4px_rgba(0,0,0,0.8)]"
				class:text-[#f4d793]={isLocalPlayer && !isDead}
				class:text-[#ece4d3]={!isLocalPlayer && !isDead}
				class:text-[#a8a29e]={isDead}
			>
				{#if isDead}
					<svg
						viewBox="0 0 24 24"
						fill="currentColor"
						aria-hidden="true"
						class="h-3.5 w-3.5 shrink-0 drop-shadow-[0_1px_2px_rgba(0,0,0,0.95)]"
					>
						<path
							fill-rule="evenodd"
							d="M12 2C7.58 2 4 5.58 4 10c0 3.2 1.6 5.6 3.5 6.6v2.9c0 1.1.9 2 2 2h.75v-2.3h1.15v2.3h1.2v-2.3h1.15v2.3h.75c1.1 0 2-.9 2-2v-2.9c1.9-1 3.5-3.4 3.5-6.6 0-4.42-3.58-8-8-8ZM8.8 9.3a1.9 1.9 0 1 0 0 3.8 1.9 1.9 0 1 0 0-3.8Zm6.4 0a1.9 1.9 0 1 0 0 3.8 1.9 1.9 0 1 0 0-3.8ZM12 13.4l1.1 2.3h-2.2l1.1-2.3Z"
							clip-rule="evenodd"
						/>
					</svg>
				{/if}
				{#if name}
					<span>{name}</span>
				{/if}
			</div>
		{/if}

		{#if (health || (isLocalPlayer && stamina)) && !isDead}
			<div class="flex flex-col items-center gap-0.5">
				{#if health}
					<div
						class="relative h-3 w-24 overflow-hidden rounded-xs border border-[#565b64] bg-[#141210]/90 shadow-md"
					>
						<div
							class="h-full transition-[width] duration-150 ease-out {barColorClass}"
							style:width="{healthPercent}%"
						></div>
						<span
							class="absolute inset-0 flex items-center justify-center text-[9px] leading-none font-bold text-white drop-shadow-[0_1px_1px_rgba(0,0,0,0.95)]"
						>
							{health.current}/{health.maximum}
						</span>
					</div>
				{/if}

				{#if isLocalPlayer && stamina}
					<div
						class="relative h-2.5 w-24 overflow-hidden rounded-xs border border-[#565b64] bg-[#141210]/90 shadow-md"
					>
						<div
							class="h-full bg-yellow-500 transition-[width] duration-150 ease-out"
							style:width="{staminaPercent}%"
						></div>
						<span
							class="absolute inset-0 flex items-center justify-center text-[8px] leading-none font-bold text-white drop-shadow-[0_1px_1px_rgba(0,0,0,0.95)]"
						>
							{stamina.current}/{stamina.maximum}
						</span>
					</div>
				{/if}
			</div>
		{/if}
	</div>
</HTML>
