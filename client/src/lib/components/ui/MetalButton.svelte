<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		variant?: 'brass' | 'iron' | 'crimson';
		size?: 'sm' | 'md' | 'lg';
		type?: 'button' | 'submit' | 'reset';
		disabled?: boolean;
		fullWidth?: boolean;
		title?: string;
		class?: string;
		onclick?: (event: MouseEvent) => void;
		children: Snippet;
	}

	let {
		variant = 'brass',
		size = 'md',
		type = 'button',
		disabled = false,
		fullWidth = false,
		title,
		class: className = '',
		onclick,
		children
	}: Props = $props();

	const variantClass = $derived(
		variant === 'iron' ? 'fl-btn-iron' : variant === 'crimson' ? 'fl-btn-crimson' : 'fl-btn-brass'
	);

	const sizeClass = $derived(
		size === 'sm'
			? 'px-3 py-1 text-[11px]'
			: size === 'lg'
				? 'px-7 py-2.5 text-sm sm:text-base'
				: 'px-4 py-1.5 text-xs sm:text-sm'
	);
</script>

<button
	{type}
	{disabled}
	{title}
	{onclick}
	class={`fl-btn relative inline-flex items-center justify-center font-semibold uppercase ${variantClass} ${sizeClass} ${fullWidth ? 'w-full' : ''} ${className}`}
>
	{@render children()}
</button>
