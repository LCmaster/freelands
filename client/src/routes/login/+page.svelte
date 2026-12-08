<script lang="ts">
	import { onMount } from 'svelte';
	import { PUBLIC_API_URL } from '$app/env/public';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import type { AuthNotice } from '#lib/auth/session-controller.ts';
	import { authSession } from '#lib/auth/session.svelte.ts';
	import { validateLoginInput } from '#lib/auth/validation.ts';
	import AuthShell from '#lib/components/auth/AuthShell.svelte';
	import PasswordInput from '#lib/components/auth/PasswordInput.svelte';
	import ServerStatusBadge from '#lib/components/lobby/ServerStatusBadge.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import OrnamentDivider from '#lib/components/ui/OrnamentDivider.svelte';
	import { fetchServerStatus, type ServerStatus } from '#lib/net/server-status.ts';

	let username = $state('');
	let password = $state('');
	let rememberMe = $state(true);
	let submitting = $state(false);
	let formError = $state('');
	let usernameError = $state<string | undefined>(undefined);
	let passwordError = $state<string | undefined>(undefined);
	let banner = $state<AuthNotice | null>(null);
	let serverStatus = $state<ServerStatus | null>(null);
	let statusLoading = $state(true);

	onMount(() => {
		const notice = authSession.consumeNotice();
		if (notice) {
			banner = notice;
			if (notice.prefillUsername && !username) {
				username = notice.prefillUsername;
			}
		}
		void refreshServerStatus();
	});

	async function refreshServerStatus() {
		statusLoading = true;
		serverStatus = await fetchServerStatus(PUBLIC_API_URL);
		statusLoading = false;
	}

	$effect(() => {
		if (authSession.isAuthenticated) {
			void goto(resolve('/lobby'), { replaceState: true });
		}
	});

	async function handleSubmit(event: SubmitEvent) {
		event.preventDefault();
		if (submitting) return;

		formError = '';
		const check = validateLoginInput(username, password);
		usernameError = check.username;
		passwordError = check.password;
		if (!check.valid) return;

		submitting = true;
		try {
			await authSession.login(username, password, rememberMe);
			await goto(resolve('/lobby'), { replaceState: true });
		} catch (err) {
			formError = err instanceof Error ? err.message : 'Unable to sign in.';
		} finally {
			submitting = false;
		}
	}
</script>

<svelte:head>
	<title>Sign In · Freelands</title>
</svelte:head>

<AuthShell plaque="Secure Login">
	{#if banner}
		<div
			role="status"
			class="mb-4 rounded-sm border px-3.5 py-2.5 text-xs sm:text-sm"
			class:border-emerald-500={banner.tone === 'success'}
			class:bg-emerald-950={banner.tone === 'success'}
			class:text-emerald-200={banner.tone === 'success'}
			class:border-amber-500={banner.tone !== 'success'}
			class:bg-amber-950={banner.tone !== 'success'}
			class:text-amber-200={banner.tone !== 'success'}
		>
			{banner.message}
		</div>
	{/if}

	{#if formError}
		<div
			role="alert"
			class="mb-4 rounded-sm border border-red-500/50 bg-red-950/75 px-3.5 py-2.5 text-xs text-red-200 sm:text-sm"
		>
			{formError}
		</div>
	{/if}

	<form onsubmit={handleSubmit} class="space-y-4">
		<div>
			<label
				for="login-username"
				class="block font-display text-xs font-semibold tracking-[0.08em] text-[#d6be92] uppercase"
			>
				Username
			</label>
			<div class="relative mt-1.5">
				<svg
					viewBox="0 0 20 20"
					fill="currentColor"
					aria-hidden="true"
					class="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#b88b42]"
				>
					<path
						d="M10 8a3 3 0 1 0 0-6 3 3 0 0 0 0 6ZM3.465 14.493a1.23 1.23 0 0 0 .41 1.412A9.957 9.957 0 0 0 10 18c2.31 0 4.438-.784 6.131-2.1.43-.333.604-.903.408-1.41a7.002 7.002 0 0 0-13.074.003Z"
					/>
				</svg>
				<input
					id="login-username"
					type="text"
					bind:value={username}
					autocomplete="username"
					disabled={submitting}
					placeholder="Enter username..."
					aria-invalid={usernameError ? 'true' : undefined}
					aria-describedby={usernameError ? 'login-username-error' : undefined}
					class="fl-input block w-full rounded-sm py-2.5 pr-3.5 pl-9 text-sm disabled:opacity-50"
					class:border-red-500={Boolean(usernameError)}
				/>
			</div>
			{#if usernameError}
				<p id="login-username-error" class="mt-1.5 text-xs text-red-400">{usernameError}</p>
			{/if}
		</div>

		<PasswordInput
			id="login-password"
			label="Password"
			bind:value={password}
			autocomplete="current-password"
			disabled={submitting}
			error={passwordError}
		/>

		<div class="flex flex-wrap items-center justify-between gap-2 pt-0.5 text-xs">
			<label class="inline-flex cursor-pointer items-center gap-2 text-[#c9bca4] select-none">
				<input
					type="checkbox"
					bind:checked={rememberMe}
					disabled={submitting}
					class="rounded-sm border-[#564836] bg-[#14171b] text-[#b88435] focus:ring-[#c89b4b]"
				/>
				<span>Remember Me</span>
			</label>

			<ServerStatusBadge
				status={serverStatus}
				loading={statusLoading}
				compact
				onRefresh={() => void refreshServerStatus()}
			/>
		</div>

		<MetalButton variant="brass" size="md" type="submit" fullWidth disabled={submitting}>
			{submitting ? 'Entering the Frontier...' : 'Enter the Frontier →'}
		</MetalButton>
	</form>

	<div class="mt-5">
		<OrnamentDivider label="Or" as="h3" />
	</div>

	<p class="mt-4 text-center text-xs text-[#b5a78f] sm:text-sm">
		New to Freelands?
		<a
			href={resolve('/register')}
			class="font-semibold text-[#e6c477] underline-offset-4 transition hover:text-white hover:underline"
		>
			Create an Account
		</a>
	</p>
</AuthShell>
