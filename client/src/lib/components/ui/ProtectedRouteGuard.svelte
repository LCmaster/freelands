<script lang="ts">
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { authSession } from '#lib/auth/session.svelte.ts';
	import LeatherWell from './LeatherWell.svelte';
	import MetalButton from './MetalButton.svelte';
	import TimberPanel from './TimberPanel.svelte';

	interface Props {
		children: Snippet;
	}

	let { children }: Props = $props();

	$effect(() => {
		if (authSession.status === 'unauthenticated') {
			void goto(resolve('/login'), { replaceState: true });
		}
	});

	function handleOfflineSignOut() {
		authSession.invalidateSession(
			'Signed out locally while authentication server was unreachable.'
		);
		void goto(resolve('/login'), { replaceState: true });
	}
</script>

{#if authSession.status === 'initializing'}
	<div class="fl-stone flex min-h-screen items-center justify-center px-4">
		<TimberPanel class="w-full max-w-sm p-6 text-center" title="Verifying Session">
			<div
				aria-hidden="true"
				class="mx-auto mt-3 mb-4 h-8 w-8 animate-spin rounded-full border-2 border-[#d4ab62] border-t-transparent"
			></div>
			<p class="font-display text-base tracking-wide text-[#ecd091]">Restoring your passage...</p>
		</TimberPanel>
	</div>
{:else if authSession.status === 'offline_error'}
	<div class="fl-stone flex min-h-screen items-center justify-center px-4">
		<TimberPanel class="w-full max-w-md p-6" title="Server Unreachable">
			<LeatherWell class="mt-2 text-center">
				<p class="text-sm text-[#e6dfd1]">
					{authSession.offlineError ||
						'Could not verify your saved session because the authentication server is unreachable.'}
				</p>
				<div class="mt-5 flex flex-wrap justify-center gap-3">
					<MetalButton variant="brass" onclick={() => void authSession.retryInit()}>
						Retry Connection
					</MetalButton>
					<MetalButton variant="iron" onclick={handleOfflineSignOut}>Sign Out Locally</MetalButton>
				</div>
			</LeatherWell>
		</TimberPanel>
	</div>
{:else if authSession.isAuthenticated}
	{@render children()}
{/if}
