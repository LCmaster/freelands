<script lang="ts">
	import type { PerfStatsSnapshot } from '#lib/game/engine/perf-stats.ts';
	import {
		GRAPHICS_PRESETS,
		GRAPHICS_QUALITY_ORDER,
		type GraphicsQuality
	} from '#lib/game/graphics-settings.ts';

	interface Props {
		open: boolean;
		stats: PerfStatsSnapshot | null;
		quality: GraphicsQuality;
		onSelectQuality: (quality: GraphicsQuality) => void;
		onClose: () => void;
	}

	let { open, stats, quality, onSelectQuality, onClose }: Props = $props();
</script>

{#if open}
	<div
		class="fl-wood pointer-events-auto fixed top-3 right-3 z-20 w-56 rounded-sm border border-[#565b64] p-3 text-[11px] text-[#ece4d3] shadow-[0_8px_24px_rgba(0,0,0,0.85)]"
	>
		<div class="mb-2 flex items-center justify-between border-b border-[#565b64]/60 pb-1.5">
			<span class="font-display font-semibold tracking-wider text-[#ecd091] uppercase">
				Perf · F3
			</span>
			<button
				type="button"
				class="cursor-pointer rounded px-1.5 py-0.5 text-[10px] text-[#b8aa90] hover:bg-white/10 hover:text-white"
				onclick={onClose}
			>
				✕
			</button>
		</div>

		<div class="mb-2.5 grid grid-cols-2 gap-x-2 gap-y-1 font-mono tabular-nums">
			<span class="text-[#b8aa90]">FPS</span>
			<span
				class="text-right font-semibold"
				class:text-emerald-400={(stats?.fps ?? 0) >= 50}
				class:text-amber-400={(stats?.fps ?? 0) >= 30 && (stats?.fps ?? 0) < 50}
				class:text-red-400={stats !== null && stats.fps < 30}
			>
				{stats ? `${stats.fps} (${stats.frameMs.toFixed(1)}ms)` : '—'}
			</span>

			<span class="text-[#b8aa90]">Draw calls</span>
			<span class="text-right">{stats ? stats.drawCalls.toLocaleString() : '—'}</span>

			<span class="text-[#b8aa90]">Triangles</span>
			<span class="text-right">{stats ? stats.triangles.toLocaleString() : '—'}</span>

			<span class="text-[#b8aa90]">Animators</span>
			<span class="text-right">
				{stats ? `${stats.activeAnimators}/${stats.totalCharacters}` : '—'}
			</span>

			<span class="text-[#b8aa90]">Click RTT</span>
			<span class="text-right">
				{stats?.clickToMoveRttMs != null ? `${stats.clickToMoveRttMs}ms` : '—'}
			</span>
		</div>

		<div class="border-t border-[#565b64]/60 pt-2">
			<div class="mb-1.5 text-[10px] tracking-wider text-[#b8aa90] uppercase">Graphics</div>
			<div class="grid grid-cols-3 gap-1">
				{#each GRAPHICS_QUALITY_ORDER as q (q)}
					<button
						type="button"
						class="cursor-pointer rounded-xs border px-1.5 py-1 text-[10px] font-semibold transition-colors {quality ===
						q
							? 'border-[#d4a84f] bg-[#7c5c22] text-[#fff2cc]'
							: 'border-[#565b64] bg-black/30 text-[#d6cbb6]'}"
						onclick={() => onSelectQuality(q)}
					>
						{GRAPHICS_PRESETS[q].label}
					</button>
				{/each}
			</div>
		</div>
	</div>
{/if}
