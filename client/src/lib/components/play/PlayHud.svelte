<script lang="ts">
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import { GRAPHICS_PRESETS, type GraphicsQuality } from '#lib/game/graphics-settings.ts';

	export type PlayConnectionStatus =
		'connecting' | 'loading_stage' | 'in_stage' | 'disconnected' | 'error';

	interface Props {
		status: PlayConnectionStatus;
		stageName: string;
		tick: number;
		entityCount: number;
		username: string;
		loggingOut: boolean;
		inventoryCount?: number;
		inventoryOpen?: boolean;
		onToggleInventory?: () => void;
		knowledgeOpen?: boolean;
		onToggleKnowledge?: () => void;
		questCount?: number;
		questLogOpen?: boolean;
		onToggleQuestLog?: () => void;
		graphicsQuality?: GraphicsQuality;
		onCycleQuality?: () => void;
		perfOpen?: boolean;
		onTogglePerf?: () => void;
		onReturnToLobby: () => void;
		onLogout: () => void;
	}

	let {
		status,
		stageName,
		tick,
		entityCount,
		username,
		loggingOut,
		inventoryCount = 0,
		inventoryOpen = false,
		onToggleInventory,
		knowledgeOpen = false,
		onToggleKnowledge,
		questCount = 0,
		questLogOpen = false,
		onToggleQuestLog,
		graphicsQuality = 'medium',
		onCycleQuality,
		perfOpen = false,
		onTogglePerf,
		onReturnToLobby,
		onLogout
	}: Props = $props();
</script>

<div class="pointer-events-none fixed top-3 left-3 z-20 flex flex-wrap items-center gap-2">
	<div
		class="fl-wood pointer-events-auto flex flex-wrap items-center gap-3 rounded-sm border border-[#565b64] px-3.5 py-2 text-xs text-[#ece4d3] shadow-[0_8px_24px_rgba(0,0,0,0.85)]"
	>
		<div class="flex items-center gap-2">
			<span
				class="h-2 w-2 rounded-full"
				class:bg-emerald-400={status === 'in_stage'}
				class:bg-amber-400={status === 'connecting' || status === 'loading_stage'}
				class:bg-red-400={status === 'disconnected' || status === 'error'}
			></span>
			<span class="font-display font-semibold tracking-wider text-[#ecd091] uppercase">
				{status.replace('_', ' ')}
			</span>
		</div>

		<span class="text-[#b8aa90]">| {username}</span>

		{#if stageName}
			<span class="text-[#d6cbb6]">
				· {stageName} · tick {tick} · {entityCount} entities
			</span>
		{/if}

		<div class="flex items-center gap-2">
			{#if onToggleInventory}
				<MetalButton
					variant={inventoryOpen ? 'brass' : 'iron'}
					size="sm"
					disabled={loggingOut}
					onclick={onToggleInventory}
				>
					{inventoryCount > 0 ? `Inventory (${inventoryCount})` : 'Inventory'}
				</MetalButton>
			{/if}
			{#if onToggleKnowledge}
				<MetalButton
					variant={knowledgeOpen ? 'brass' : 'iron'}
					size="sm"
					disabled={loggingOut}
					title="Open Knowledge Atlas (K)"
					onclick={onToggleKnowledge}
				>
					Knowledge
				</MetalButton>
			{/if}
			{#if onToggleQuestLog}
				<MetalButton
					variant={questLogOpen ? 'brass' : 'iron'}
					size="sm"
					disabled={loggingOut}
					title="Open Quest Log (J)"
					onclick={onToggleQuestLog}
				>
					{questCount > 0 ? `Quests (${questCount})` : 'Quests'}
				</MetalButton>
			{/if}
			{#if onCycleQuality}
				<MetalButton
					variant="iron"
					size="sm"
					disabled={loggingOut}
					title="Cycle graphics quality (Low / Medium / High)"
					onclick={onCycleQuality}
				>
					{GRAPHICS_PRESETS[graphicsQuality].label}
				</MetalButton>
			{/if}
			{#if onTogglePerf}
				<MetalButton
					variant={perfOpen ? 'brass' : 'iron'}
					size="sm"
					disabled={loggingOut}
					title="Toggle performance stats (F3)"
					onclick={onTogglePerf}
				>
					Stats
				</MetalButton>
			{/if}
			<MetalButton variant="iron" size="sm" disabled={loggingOut} onclick={onReturnToLobby}>
				Lobby
			</MetalButton>
			<MetalButton variant="crimson" size="sm" disabled={loggingOut} onclick={onLogout}>
				{loggingOut ? 'Leaving...' : 'Logout'}
			</MetalButton>
		</div>
	</div>
</div>
