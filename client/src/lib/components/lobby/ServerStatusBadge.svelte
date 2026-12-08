<script lang="ts">
	import type { ServerStatus } from '#lib/net/server-status.ts';

	interface Props {
		status: ServerStatus | null;
		loading: boolean;
		compact?: boolean;
		onRefresh?: () => void;
	}

	let { status, loading, compact = false, onRefresh }: Props = $props();
</script>

<div
	class={`inline-flex items-center gap-2 rounded-sm border border-[#4c515a] bg-[#14171b]/90 px-2.5 py-1 text-xs shadow-inner ${compact ? '' : 'fl-iron'}`}
>
	{#if loading && !status}
		<span class="h-2 w-2 animate-pulse rounded-full bg-[#d4ab62]"></span>
		<span class="text-[#c5b9a3]">Checking server...</span>
	{:else if status?.online}
		<span class="h-2 w-2 rounded-full bg-emerald-400 shadow-[0_0_8px_rgba(52,211,153,0.85)]"></span>
		<span class="font-medium text-[#e8decb]">{status.name}</span>
		{#if !compact}
			<span class="text-[#9e937f]">v{status.version}</span>
		{:else}
			<span class="text-emerald-400">(Online)</span>
		{/if}
	{:else}
		<span class="h-2 w-2 rounded-full bg-red-400"></span>
		<span class="text-red-300" title={status?.error}>Server Offline</span>
	{/if}

	{#if onRefresh}
		<button
			type="button"
			disabled={loading}
			onclick={onRefresh}
			aria-label="Refresh server status"
			class="rounded-sm border border-[#545a64] bg-[#22262c] px-2 py-0.5 text-[10px] font-medium text-[#d7cab2] transition hover:border-[#c89b4b] hover:text-[#f2d694] disabled:opacity-50"
		>
			{loading ? '...' : 'Refresh'}
		</button>
	{/if}
</div>
