<script lang="ts">
	import type { HTMLInputAttributes } from 'svelte/elements';
	import type { PasswordStrength } from '#lib/auth/validation.ts';

	interface Props {
		id: string;
		label: string;
		value: string;
		placeholder?: string;
		autocomplete?: HTMLInputAttributes['autocomplete'];
		disabled?: boolean;
		error?: string;
		hint?: string;
		strength?: PasswordStrength | null;
	}

	let {
		id,
		label,
		value = $bindable(''),
		placeholder = 'Enter password',
		autocomplete = 'current-password',
		disabled = false,
		error,
		hint,
		strength = null
	}: Props = $props();

	let visible = $state(false);

	const strengthBadgeClass = $derived(
		strength?.level === 'strong'
			? 'border-emerald-500/40 bg-emerald-950/85 text-emerald-300'
			: strength?.level === 'fair'
				? 'border-amber-500/40 bg-amber-950/85 text-amber-300'
				: 'border-red-500/40 bg-red-950/85 text-red-300'
	);
</script>

<div>
	<label
		for={id}
		class="block font-display text-xs font-semibold tracking-[0.08em] text-[#d6be92] uppercase"
	>
		{label}
	</label>
	<div class="relative mt-1.5">
		<!-- Embossed bronze padlock leading icon -->
		<svg
			viewBox="0 0 20 20"
			fill="currentColor"
			aria-hidden="true"
			class="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#b88b42]"
		>
			<path
				fill-rule="evenodd"
				d="M10 1a4.5 4.5 0 0 0-4.5 4.5V9H5a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-6a2 2 0 0 0-2-2h-.5V5.5A4.5 4.5 0 0 0 10 1Zm3 8V5.5a3 3 0 1 0-6 0V9h6Z"
				clip-rule="evenodd"
			/>
		</svg>

		<input
			{id}
			type={visible ? 'text' : 'password'}
			bind:value
			{placeholder}
			{autocomplete}
			{disabled}
			aria-invalid={error ? 'true' : undefined}
			aria-describedby={error ? `${id}-error` : hint ? `${id}-hint` : undefined}
			class="fl-input block w-full rounded-sm py-2.5 pl-9 text-sm disabled:opacity-50"
			class:pr-44={Boolean(strength)}
			class:pr-16={!strength}
			class:border-red-500={Boolean(error)}
		/>

		<div class="absolute inset-y-0 right-0 flex items-center gap-1.5 pr-2">
			{#if strength}
				<span class={`rounded-sm border px-2 py-0.5 text-[10px] font-medium ${strengthBadgeClass}`}>
					{strength.label}
				</span>
			{/if}
			<button
				type="button"
				{disabled}
				onclick={() => (visible = !visible)}
				aria-label={visible ? `Hide ${label}` : `Show ${label}`}
				class="rounded px-1.5 py-1 text-xs font-medium text-[#a89b84] hover:text-[#ebd093] disabled:opacity-50"
			>
				{visible ? 'Hide' : 'Show'}
			</button>
		</div>
	</div>
	{#if error}
		<p id={`${id}-error`} class="mt-1.5 text-xs text-red-400">{error}</p>
	{:else if hint}
		<p id={`${id}-hint`} class="mt-1.5 text-xs text-[#9c8e78]">{hint}</p>
	{/if}
</div>
