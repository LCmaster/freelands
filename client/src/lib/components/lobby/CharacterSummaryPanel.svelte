<script lang="ts">
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import ParchmentNote from '#lib/components/ui/ParchmentNote.svelte';
	import TimberPanel from '#lib/components/ui/TimberPanel.svelte';
	import { summarizeAppearance } from '#lib/game/character-appearance.ts';
	import type { Character } from '#lib/net/characters.ts';
	import type { ServerStatus } from '#lib/net/server-status.ts';

	interface Props {
		username: string;
		selectedCharacter?: Character | null;
		serverStatus: ServerStatus | null;
	}

	let { username, selectedCharacter = null, serverStatus }: Props = $props();

	let derivedStats = $derived.by(() => {
		if (!selectedCharacter) return null;
		const a = selectedCharacter.attributes;
		return {
			hp: 100 + 5 * (a.vigor - 10),
			stamina: 100 + 2 * (a.vigor - 10),
			focus: 100 + 4 * (a.resolve - 10)
		};
	});
</script>

<TimberPanel title="Character Summary" class="p-4 pt-6 sm:p-5 sm:pt-7">
	<p
		class="text-center font-display text-[11px] font-semibold tracking-[0.14em] text-[#d6be92] uppercase"
	>
		{selectedCharacter ? selectedCharacter.name : 'Session & Realm Readiness'}
	</p>

	<LeatherWell class="mt-3 space-y-3.5 p-3.5">
		{#if selectedCharacter && derivedStats}
			<div class="space-y-1.5 border-b border-[#403022] pb-2.5 text-xs">
				<div class="flex items-center justify-between">
					<span class="text-[#a5967d]">Appearance</span>
					<span class="font-medium text-[#e6dfd1]">
						{summarizeAppearance(selectedCharacter.appearance)}
					</span>
				</div>
				<div class="grid grid-cols-3 gap-1.5 pt-1 text-center font-mono text-[11px]">
					<div class="rounded-xs border border-[#3e3124] bg-[#14100c]/80 py-1">
						<div class="text-[9px] text-[#9b907d] uppercase">HP</div>
						<div class="font-bold text-emerald-400">{derivedStats.hp}</div>
					</div>
					<div class="rounded-xs border border-[#3e3124] bg-[#14100c]/80 py-1">
						<div class="text-[9px] text-[#9b907d] uppercase">Stamina</div>
						<div class="font-bold text-amber-400">{derivedStats.stamina}</div>
					</div>
					<div class="rounded-xs border border-[#3e3124] bg-[#14100c]/80 py-1">
						<div class="text-[9px] text-[#9b907d] uppercase">Focus</div>
						<div class="font-bold text-sky-400">{derivedStats.focus}</div>
					</div>
				</div>
			</div>

			<div class="grid grid-cols-5 gap-1 border-b border-[#403022] pb-2.5 text-center text-[10px]">
				<div>
					<div class="text-[#9b907d] uppercase">VIG</div>
					<div class="font-mono text-sm font-semibold text-[#f2dba4]">
						{selectedCharacter.attributes.vigor}
					</div>
				</div>
				<div>
					<div class="text-[#9b907d] uppercase">MGT</div>
					<div class="font-mono text-sm font-semibold text-[#f2dba4]">
						{selectedCharacter.attributes.might}
					</div>
				</div>
				<div>
					<div class="text-[#9b907d] uppercase">QCK</div>
					<div class="font-mono text-sm font-semibold text-[#f2dba4]">
						{selectedCharacter.attributes.quickness}
					</div>
				</div>
				<div>
					<div class="text-[#9b907d] uppercase">ACU</div>
					<div class="font-mono text-sm font-semibold text-[#f2dba4]">
						{selectedCharacter.attributes.acuity}
					</div>
				</div>
				<div>
					<div class="text-[#9b907d] uppercase">RES</div>
					<div class="font-mono text-sm font-semibold text-[#f2dba4]">
						{selectedCharacter.attributes.resolve}
					</div>
				</div>
			</div>
		{/if}

		<div class="space-y-2 text-xs">
			<div class="flex items-center justify-between border-b border-[#403022] pb-1.5">
				<span class="text-[#a5967d]">Account</span>
				<span class="font-semibold text-[#ecd091]">{username}</span>
			</div>
			<div class="flex items-center justify-between border-b border-[#403022] pb-1.5">
				<span class="text-[#a5967d]">Realm</span>
				<span class="font-medium text-[#e6dfd1]">
					{serverStatus?.online ? serverStatus.name : 'Unknown'}
				</span>
			</div>
			<div class="flex items-center justify-between border-b border-[#403022] pb-1.5">
				<span class="text-[#a5967d]">Server Version</span>
				<span class="font-mono text-[11px] text-[#cfc4ae]">
					{serverStatus?.online ? `v${serverStatus.version}` : 'Offline'}
				</span>
			</div>
			<div class="flex items-center justify-between">
				<span class="text-[#a5967d]">Protocol</span>
				<span class="font-mono text-[11px] text-[#cfc4ae]">
					{serverStatus?.online ? `v${serverStatus.protocolVersion}` : '—'}
				</span>
			</div>
		</div>

		<ParchmentNote title="300-Cap Skills">
			<p>
				Persistent characters with fixed starting attributes and freeform skill progression under
				the <strong>300.0 Global Skill Cap</strong>.
			</p>
		</ParchmentNote>
	</LeatherWell>
</TimberPanel>
