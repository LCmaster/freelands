<script lang="ts">
	import LeatherWell from '#lib/components/ui/LeatherWell.svelte';
	import ParchmentNote from '#lib/components/ui/ParchmentNote.svelte';
	import TimberPanel from '#lib/components/ui/TimberPanel.svelte';
	import type { ServerStatus } from '#lib/net/server-status.ts';

	interface Props {
		username: string;
		serverStatus: ServerStatus | null;
	}

	let { username, serverStatus }: Props = $props();
</script>

<TimberPanel title="Character Summary" class="p-4 pt-6 sm:p-5 sm:pt-7">
	<p
		class="text-center font-display text-[11px] font-semibold tracking-[0.14em] text-[#d6be92] uppercase"
	>
		Session &amp; Realm Readiness
	</p>

	<LeatherWell class="mt-3 space-y-3.5 p-3.5">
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
			<div class="flex items-center justify-between border-b border-[#403022] pb-1.5">
				<span class="text-[#a5967d]">Protocol</span>
				<span class="font-mono text-[11px] text-[#cfc4ae]">
					{serverStatus?.online ? `v${serverStatus.protocolVersion}` : '—'}
				</span>
			</div>
			<div class="flex items-center justify-between">
				<span class="text-[#a5967d]">World Socket</span>
				<span class="text-[11px] text-[#cfc4ae]">Connects on Enter</span>
			</div>
		</div>

		<ParchmentNote title="Attributes &amp; 300-Cap Skills">
			<p>
				Persistent characters, static starting attributes (<strong>Vigor</strong>,
				<strong>Might</strong>, <strong>Quickness</strong>, <strong>Acuity</strong>,
				<strong>Resolve</strong>), and skill progression under the
				<strong>300.0 Global Skill Cap</strong> will appear here in the next milestone.
			</p>
		</ParchmentNote>
	</LeatherWell>
</TimberPanel>
