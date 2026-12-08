<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { authSession } from '#lib/auth/session.svelte.ts';
	import { evaluatePasswordStrength, validateRegistrationInput } from '#lib/auth/validation.ts';
	import AuthShell from '#lib/components/auth/AuthShell.svelte';
	import PasswordInput from '#lib/components/auth/PasswordInput.svelte';
	import MetalButton from '#lib/components/ui/MetalButton.svelte';
	import OrnamentDivider from '#lib/components/ui/OrnamentDivider.svelte';

	let username = $state('');
	let password = $state('');
	let confirmPassword = $state('');
	let submitting = $state(false);
	let formError = $state('');
	let usernameError = $state<string | undefined>(undefined);
	let passwordError = $state<string | undefined>(undefined);
	let confirmError = $state<string | undefined>(undefined);

	const passwordStrength = $derived(evaluatePasswordStrength(password));

	$effect(() => {
		if (authSession.isAuthenticated) {
			void goto(resolve('/lobby'), { replaceState: true });
		}
	});

	async function handleSubmit(event: SubmitEvent) {
		event.preventDefault();
		if (submitting) return;

		formError = '';
		const check = validateRegistrationInput(username, password, confirmPassword);
		usernameError = check.username;
		passwordError = check.password;
		confirmError = check.confirmPassword;
		if (!check.valid) return;

		submitting = true;
		try {
			await authSession.register(username, password);
			await goto(resolve('/login'), { replaceState: true });
		} catch (err) {
			formError = err instanceof Error ? err.message : 'Unable to register account.';
		} finally {
			submitting = false;
		}
	}
</script>

<svelte:head>
	<title>Create Account · Freelands</title>
</svelte:head>

<AuthShell plaque="Create Frontier Account">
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
				for="register-username"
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
					id="register-username"
					type="text"
					bind:value={username}
					autocomplete="username"
					disabled={submitting}
					placeholder="Choose your account name..."
					aria-invalid={usernameError ? 'true' : undefined}
					aria-describedby={usernameError ? 'register-username-error' : 'register-username-hint'}
					class="fl-input block w-full rounded-sm py-2.5 pr-3.5 pl-9 text-sm disabled:opacity-50"
					class:border-red-500={Boolean(usernameError)}
				/>
			</div>
			{#if usernameError}
				<p id="register-username-error" class="mt-1.5 text-xs text-red-400">
					{usernameError}
				</p>
			{:else}
				<p id="register-username-hint" class="mt-1.5 text-xs text-[#9c8e78]">
					3 to 32 characters (case-insensitively unique).
				</p>
			{/if}
		</div>

		<PasswordInput
			id="register-password"
			label="Password"
			bind:value={password}
			autocomplete="new-password"
			disabled={submitting}
			error={passwordError}
			hint="At least 8 characters (up to 72 UTF-8 bytes)."
			strength={passwordStrength}
		/>

		<PasswordInput
			id="register-confirm-password"
			label="Confirm Password"
			bind:value={confirmPassword}
			placeholder="Re-enter password..."
			autocomplete="new-password"
			disabled={submitting}
			error={confirmError}
		/>

		<MetalButton variant="brass" size="md" type="submit" fullWidth disabled={submitting}>
			{submitting ? 'Forging Account...' : 'Forge Account & Enter →'}
		</MetalButton>
	</form>

	<div class="mt-5">
		<OrnamentDivider label="Or" as="h3" />
	</div>

	<p class="mt-4 text-center text-xs text-[#b5a78f] sm:text-sm">
		Already have an account?
		<a
			href={resolve('/login')}
			class="font-semibold text-[#e6c477] underline-offset-4 transition hover:text-white hover:underline"
		>
			Sign In
		</a>
	</p>
</AuthShell>
