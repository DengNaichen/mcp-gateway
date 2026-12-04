<script lang="ts">
	import './layout.css';
	import { onMount } from 'svelte';
	import favicon from '#lib/assets/favicon.svg';
	import { i18n, initLang, messages } from '#lib/i18n.svelte.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	const t = $derived(messages[i18n.lang]);

	onMount(() => {
		initLang();
	});
</script>

<svelte:head>
	<title>{t.meta.title}</title>
	<meta name="description" content={t.meta.description} />
	<link rel="icon" href={favicon} />
</svelte:head>

{@render children()}
