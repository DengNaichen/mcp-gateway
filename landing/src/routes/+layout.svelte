<script lang="ts">
	import './layout.css';
	import favicon from '#lib/assets/favicon.svg';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
</script>

<svelte:head>
	<title>MCP Gateway · 服务只配一次，Agent 用到哪个才取哪个</title>
	<meta
		name="description"
		content="跑在你电脑上的 MCP 网关。服务只配一次，Claude Code、Cursor、Codex 共用；Agent 不必背着全部工具说明，用到哪个才取哪个。"
	/>
	<link rel="icon" href={favicon} />
</svelte:head>

{@render children()}
