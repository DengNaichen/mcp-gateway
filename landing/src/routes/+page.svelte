<script lang="ts">
	import { onMount, tick } from 'svelte';
	import gsap from 'gsap';
	import { ScrollTrigger } from 'gsap/ScrollTrigger';
	import Lenis from 'lenis';
	import {
		services,
		totalTools,
		wallClients,
		allClients,
		tasks,
		repos,
		serviceName,
		INSTALL,
		REPO_URL,
		RELEASE_URL
	} from '#lib/catalog.ts';

	const NAV = 56;
	const LABEL_H = 36;
	// Scroll progress of the pinned stage past which the list is routed down to three.
	const ROUTE_AT = 0.76;

	let task = $state(0);
	let repo = $state(0);
	let routed = $state(false);
	let animated = $state(false);
	let toast = $state('');

	let stage: HTMLElement;
	let wall: HTMLElement;
	let hero: HTMLElement;
	let rowsEl: HTMLElement;
	let act1: HTMLElement;
	let act2: HTMLElement;

	const picks = $derived(tasks[task].picks);
	const allowed = $derived(repos[repo].services);
	const blockedN = $derived(picks.filter((p) => !allowed.includes(p.service)).length);

	const specs = [
		['运行在哪', '网关就跑在你的电脑上。macOS 有桌面应用，Linux 用终端界面。'],
		['接哪些客户端', `${allClients.join('、')}，在应用里点一下就连上。`],
		['收哪些服务', '现成的 MCP 服务、普通的 HTTP 接口、命令行工具，都进同一份清单。'],
		['按仓库区分', '每个代码仓库可以有自己的一套可用服务。Agent 走进哪个仓库，就只看得见那一套。'],
		['先问再做', '合并、删除、改线上配置这类操作，会停下来等你点头。']
	];

	let toastTimer: ReturnType<typeof setTimeout>;
	async function copyInstall() {
		try {
			await navigator.clipboard.writeText(INSTALL);
			toast = '已复制安装命令，粘贴到终端运行';
		} catch {
			toast = '复制失败，请手动选中命令';
		}
		clearTimeout(toastTimer);
		toastTimer = setTimeout(() => (toast = ''), 2600);
	}

	const band0Words = () => stage.querySelectorAll<HTMLElement>('.band:first-child .flow > *');
	const band0Count = () => stage.querySelector<HTMLElement>('.band:first-child .count');

	// The three picked names leave their place in the list and grow into the rows
	// while everything else in the list drains away.
	async function route(replay = false) {
		await tick();
		const words = band0Words();
		const names = rowsEl.querySelectorAll<HTMLElement>('.name');
		const rest = rowsEl.querySelectorAll<HTMLElement>('.said, .meta, .tag');
		gsap.killTweensOf([words, names, rest, rowsEl, act2]);
		gsap.set(rowsEl, { autoAlpha: 1 });
		gsap.set(names, { clearProps: 'transform' });
		if (replay) gsap.set(words, { opacity: 0.45 });
		names.forEach((el, i) => {
			const src = stage.querySelector(`.band:first-child [data-tool="${el.dataset.src}"]`);
			if (!src) return;
			const a = src.getBoundingClientRect();
			const b = el.getBoundingClientRect();
			gsap.fromTo(
				el,
				{ x: a.left - b.left, y: a.top - b.top, scale: a.width / b.width, opacity: 1 },
				{ x: 0, y: 0, scale: 1, duration: 0.8, ease: 'expo.out', delay: i * 0.06 }
			);
		});
		gsap.to(words, {
			opacity: 0,
			duration: 0.28,
			ease: 'power1.in',
			stagger: { amount: 0.22, from: 'random' }
		});
		gsap.fromTo(
			rest,
			{ opacity: 0, y: 8 },
			{ opacity: 1, y: 0, duration: 0.4, delay: 0.4, stagger: 0.04, ease: 'power2.out' }
		);
		gsap.to(act2, { autoAlpha: 1, y: 0, duration: 0.5, delay: 0.25, ease: 'power2.out' });
		gsap.to(band0Count(), { autoAlpha: 0, duration: 0.2 });
	}

	function unroute() {
		const words = band0Words();
		gsap.killTweensOf([words, rowsEl, act2]);
		gsap.to(rowsEl, { autoAlpha: 0, duration: 0.18 });
		gsap.to(act2, { autoAlpha: 0, y: 16, duration: 0.18 });
		gsap.to(words, { opacity: 1, duration: 0.3 });
		gsap.to(band0Count(), { autoAlpha: 1, duration: 0.2 });
	}

	function pickTask(i: number) {
		if (i === task) return;
		task = i;
		if (animated && routed) route(true);
	}

	onMount(() => {
		gsap.registerPlugin(ScrollTrigger);
		const mm = gsap.matchMedia();

		mm.add('(prefers-reduced-motion: no-preference)', () => {
			const lenis = new Lenis({ anchors: true });
			lenis.on('scroll', ScrollTrigger.update);
			const raf = (t: number) => lenis.raf(t * 1000);
			gsap.ticker.add(raf);
			gsap.ticker.lagSmoothing(0);

			animated = true;
			const bands = [...stage.querySelectorAll<HTMLElement>('.band')];
			const flow0 = bands[0].querySelector<HTMLElement>('.flow')!;
			let bandH = 0;
			let clipH = 0;
			let openH = 0;
			let labelX: number[] = [];

			// Bands are crops of the list. Both the crop and the opened list end on a
			// whole line, so no row is ever sliced through.
			const measure = () => {
				if (!stage) return;
				const h = stage.clientHeight - NAV;
				const frac = parseFloat(getComputedStyle(stage).getPropertyValue('--frac')) || 1;
				bandH = (h * frac) / 4;
				// Measure the real line pitch: mixed fonts make it differ from the CSS line-height.
				const first = flow0.firstElementChild!.getBoundingClientRect();
				const last = flow0.lastElementChild!.getBoundingClientRect();
				const nominal = parseFloat(getComputedStyle(flow0).lineHeight);
				const lines = Math.round((last.top - first.top) / nominal) + 1;
				const lineH = lines > 1 ? (last.top - first.top) / (lines - 1) : nominal;
				// Height that shows exactly n lines: down to the bottom of the nth row of glyphs.
				const top = first.top - bands[0].getBoundingClientRect().top;
				const rows = (n: number) => top + (n - 1) * lineH + first.height + 2;
				const fit = (px: number) =>
					Math.max(1, Math.min(lines, Math.floor((px - top - first.height - 2) / lineH) + 1));
				clipH = rows(fit(bandH));
				openH = Math.max(clipH, rows(fit(h * 0.46)));
				stage.style.setProperty('--clip-h', `${clipH}px`);
				stage.style.setProperty('--open-h', `${openH}px`);
				let x = 0;
				labelX = bands.map((b) => {
					const at = x;
					x += b.querySelector<HTMLElement>('.label')!.offsetWidth + 18;
					return at;
				});
			};

			let alive = true;
			let tl: gsap.core.Timeline;
			// Wait a frame so the stage has its pinned layout before measuring.
			tick().then(() => {
				if (!alive || !stage) return;
				measure();
				tl = gsap.timeline({
					defaults: { ease: 'none' },
					scrollTrigger: {
						trigger: stage,
						start: 'top top',
						end: '+=260%',
						pin: true,
						scrub: 0.4,
						invalidateOnRefresh: true,
						onRefreshInit: measure,
						onUpdate: (self) => {
							const next = self.progress > ROUTE_AT;
							if (next === routed) return;
							routed = next;
							if (next) route();
							else unroute();
						}
					}
				});

				tl.to(hero, { autoAlpha: 0, y: -56, duration: 0.1 }, 0);
				bands.slice(1).forEach((band, k) => {
					const i = k + 1;
					const at = 0.06 + k * 0.03;
					tl.to(band, { y: () => -i * bandH, duration: 0.3, ease: 'power2.inOut' }, at);
					tl.to(
						band.querySelector('.label'),
						{ x: () => labelX[i], duration: 0.3, ease: 'power2.inOut' },
						at
					);
					tl.to(band.querySelectorAll('.flow, .count'), { autoAlpha: 0, duration: 0.08 }, at + 0.24);
					tl.fromTo(
						band,
						{ '--veil': 1 },
						{ '--veil': 0, duration: 0.08, immediateRender: false },
						at + 0.24
					);
				});
				tl.fromTo(
					bands[0],
					{ clipPath: () => `inset(0px 0px ${openH - clipH}px 0px)` },
					{ clipPath: 'inset(0px 0px 0px 0px)', duration: 0.1, immediateRender: false },
					0.44
				);
				tl.fromTo(act1, { autoAlpha: 0, y: 36 }, { autoAlpha: 1, y: 0, duration: 0.1 }, 0.44);
				tl.to(act1, { autoAlpha: 0, y: -28, duration: 0.07 }, 0.68);
				tl.set({}, {}, 1);

				gsap.from(wall, { opacity: 0, duration: 0.9, ease: 'power1.out' });
				gsap.from(hero.children, {
					opacity: 0,
					y: 22,
					duration: 0.7,
					stagger: 0.07,
					delay: 0.15,
					ease: 'power3.out'
				});

				// Spec rows: the rule draws first, the text follows along the reading direction.
				gsap.utils.toArray<HTMLElement>('.spec-row').forEach((row) => {
					const t = gsap.timeline({
						scrollTrigger: { trigger: row, start: 'top 86%', once: true }
					});
					t.from(row.querySelector('.rule'), { scaleX: 0, duration: 0.7, ease: 'power3.out' });
					t.from(
						row.querySelectorAll('dt, dd'),
						{ opacity: 0, y: 14, duration: 0.5, stagger: 0.06, ease: 'power2.out' },
						0.12
					);
				});
				gsap.from('.reveal', {
					opacity: 0,
					y: 20,
					duration: 0.6,
					ease: 'power2.out',
					scrollTrigger: { trigger: '.specs', start: 'top 80%', once: true }
				});
				gsap.from('.install > *', {
					yPercent: 40,
					opacity: 0,
					duration: 0.7,
					stagger: 0.08,
					ease: 'power3.out',
					scrollTrigger: { trigger: '.install', start: 'top 60%', once: true }
				});
			});

			// The list reflows when the mono font arrives, which changes its line count.
			let flowH = flow0.scrollHeight;
			const ro = new ResizeObserver(() => {
				if (!alive || flow0.scrollHeight === flowH) return;
				flowH = flow0.scrollHeight;
				ScrollTrigger.refresh();
			});
			ro.observe(flow0);

			return () => {
				alive = false;
				ro.disconnect();
				gsap.ticker.remove(raf);
				lenis.destroy();
				animated = false;
			};
		});

		return () => mm.revert();
	});
</script>

<header class="nav">
	<a class="brand" href="/" aria-label="MCP Gateway">
		<svg viewBox="0 0 180 180" width="22" height="22" fill="none" aria-hidden="true">
			<rect width="180" height="180" rx="40" fill="currentColor" />
			<g stroke="#fff" stroke-width="11" stroke-linecap="round">
				<path
					d="M23.6 85.25 86.2 22.65c8.64-8.64 22.66-8.64 31.3 0 8.64 8.64 8.64 22.66 0 31.3L70.23 101.23"
				/>
				<path
					d="M70.88 100.58 117.5 53.95c8.65-8.64 22.66-8.64 31.3 0l.33.33c8.64 8.64 8.64 22.66 0 31.3L92.51 142.2a7.38 7.38 0 0 0 0 10.43l11.63 11.63"
				/>
				<path
					d="M101.85 38.3 55.55 84.6c-8.64 8.64-8.64 22.66 0 31.3 8.65 8.65 22.66 8.65 31.3 0l46.3-46.3"
				/>
			</g>
		</svg>
		MCP Gateway
	</a>
	<nav>
		<a class="nav-link" href={REPO_URL}>GitHub</a>
		<a class="btn btn-primary nav-install" href="#install">安装</a>
	</nav>
</header>

<main>
	<section class="stage" class:is-animated={animated} bind:this={stage}>
		<div class="wall" bind:this={wall}>
			{#each wallClients as client, i (client)}
				<div class="band" style="--i:{i}" aria-hidden={i > 0}>
					<div class="band-head">
						<span class="label"><i></i>{client}</span>
						<span class="count">{totalTools} 个工具</span>
					</div>
					<p class="flow">
						{#each services as s (s.id)}<b>{s.name}</b>{' '}{#each s.tools as t (t)}<span
									data-tool="{s.id}.{t}">{t}</span
								>{' '}{/each}{/each}
					</p>
				</div>
			{/each}
		</div>

		<div class="hero" bind:this={hero}>
			<h1>同一份工具清单，<br />每个 Agent 都背了一遍。</h1>
			<p>
				{services.length} 个服务、{totalTools} 个工具，四个客户端各配一次，加起来就是 {totalTools *
					wallClients.length} 个。MCP Gateway 在你的电脑上把它们收成一个入口：服务只配一次，Agent
				用到哪个才取哪个。
			</p>
			<div class="cta">
				<button class="btn btn-primary" onclick={copyInstall}>复制安装命令</button>
				<a class="link" href={RELEASE_URL}>在 GitHub 下载 →</a>
			</div>
			<span class="hint">往下滚，看这面墙收起来</span>
		</div>

		<div class="lower">
			<div class="act act1" bind:this={act1}>
				<div>
					<p class="tally">
						{totalTools * wallClients.length} 个 <span>→</span>
						{totalTools} 个
					</p>
					<h2>配一次，<br />四个客户端共用。</h2>
				</div>
				<p class="lede">
					GitHub、Linear、Supabase……每个服务只在 MCP Gateway 里连一次。Claude
					Code、Cursor、Codex、OpenCode 连的是同一个入口，再装一个新客户端，也不用从头配。
				</p>
			</div>
		</div>

		<div class="rows" bind:this={rowsEl}>
			<p class="said">
				<span>你对 Agent 说</span>“{tasks[task].say}”
				<em
					>{blockedN
						? `取到 3 个，其中 ${blockedN} 个在这个仓库没授权`
						: `${totalTools} 个里，只取这 3 个`}</em
				>
			</p>
			<ol>
				{#each picks as p (task + p.tool)}
					{@const blocked = !allowed.includes(p.service)}
					<li class:blocked>
						<span class="name" data-src="{p.service}.{p.tool}">{p.tool}</span>
						<span class="meta">{serviceName(p.service)} · {p.does}</span>
						{#if blocked}
							<span class="tag tag-blocked">这个仓库没授权</span>
						{:else if p.asks}
							<span class="tag tag-asks">执行前先问你</span>
						{/if}
					</li>
				{/each}
			</ol>
		</div>

		<div class="lower lower-2">
			<div class="act act2" bind:this={act2}>
				<div>
					<p class="tally">
						{totalTools} 个 <span>→</span> 3 个{blockedN ? `，这个仓库放行 ${3 - blockedN} 个` : ''}
					</p>
					<h2>用到哪个，<br />才取哪个。</h2>
				</div>
				<div class="try">
					<p class="lede">
						Agent 不再把 {totalTools} 个工具的说明全背在身上。它说出要做的事，MCP Gateway
						只把对得上的几个交给它，对话留给代码。
					</p>
					<div class="control">
						<span class="control-label">换一件事</span>
						<div class="chips">
							{#each tasks as t, i (t.say)}
								<button class="chip" aria-pressed={task === i} onclick={() => pickTask(i)}
									>{t.say}</button
								>
							{/each}
						</div>
					</div>
					<div class="control">
						<span class="control-label">换个仓库</span>
						<div class="seg" style="--at:{repo}">
							{#each repos as r, i (r.id)}
								<button aria-pressed={repo === i} onclick={() => (repo = i)}>{r.path}</button>
							{/each}
						</div>
					</div>
				</div>
			</div>
		</div>
	</section>

	<section class="specs">
		<h2 class="reveal">一个入口，<br />跑在你自己的电脑上。</h2>
		<dl>
			{#each specs as [k, v] (k)}
				<div class="spec-row">
					<i class="rule"></i>
					<dt>{k}</dt>
					<dd>{v}</dd>
				</div>
			{/each}
		</dl>
	</section>

	<section class="install" id="install">
		<p class="install-label">剩下的只有这一行</p>
		<button class="command" onclick={copyInstall} aria-label="复制安装命令">
			<code
				>{#each INSTALL.split('/') as part, i (i)}{i ? '/' : ''}<wbr />{part}{/each}</code
			>
			<span class="copy">复制</span>
		</button>
		<p class="install-note">
			macOS 与 Linux 通用，重复运行就是升级。<a class="link" href={RELEASE_URL}>在 GitHub 下载</a>
		</p>
	</section>
</main>


<div class="toast" class:show={toast} role="status" aria-live="polite">{toast}</div>

<style>
	/* ---------- nav ---------- */
	.nav {
		position: fixed;
		inset: 0 0 auto 0;
		z-index: 20;
		height: var(--nav);
		padding: 0 var(--gutter);
		display: flex;
		align-items: center;
		justify-content: space-between;
		background: #fff;
	}
	.brand {
		display: inline-flex;
		align-items: center;
		gap: 9px;
		font-weight: 600;
		font-size: 15px;
		color: var(--color-ink);
		letter-spacing: -0.01em;
	}
	.nav nav {
		display: flex;
		align-items: center;
		gap: 20px;
	}
	.nav-link {
		font-size: 14px;
		font-weight: 500;
		color: var(--color-body);
	}
	.nav-link:hover {
		color: var(--color-accent);
	}
	.nav-install {
		height: 32px;
		padding: 0 14px;
	}

	/* ---------- stage ---------- */
	.stage {
		position: relative;
		/* Share of the stage the wall takes: all of it on desktop, the top part on phones. */
		--frac: 1;
		--band-h: calc((100svh - var(--nav)) * var(--frac) / 4);
		--clip-h: var(--band-h);
		--open-h: var(--band-h);
		--label-h: 36px;
	}
	.wall {
		position: relative;
		height: 100svh;
		overflow: hidden;
	}
	.band {
		position: absolute;
		left: 0;
		right: 0;
		top: calc(var(--nav) + var(--band-h) * var(--i));
		height: var(--clip-h);
		padding: 0 var(--gutter);
		overflow: hidden;
		/* Opaque, so a copy sliding up covers the one beneath it instead of smearing over it. */
		background: rgb(255 255 255 / var(--veil, 1));
	}
	.band:first-child {
		height: var(--open-h);
		clip-path: inset(0 0 calc(var(--open-h) - var(--clip-h)) 0);
	}
	.band-head {
		height: var(--label-h);
		display: flex;
		align-items: center;
		justify-content: space-between;
	}
	.label {
		display: inline-flex;
		align-items: center;
		gap: 7px;
		font-size: 13px;
		font-weight: 600;
		color: var(--color-ink);
		white-space: nowrap;
	}
	.label i {
		width: 7px;
		height: 7px;
		border-radius: 2px;
		background: var(--color-accent);
	}
	.count {
		font-size: 13px;
		color: var(--color-muted);
		font-variant-numeric: tabular-nums;
	}
	.flow {
		margin: 0;
		font-family: var(--font-mono);
		font-size: clamp(11px, 0.84vw, 13.5px);
		line-height: 1.62;
		color: var(--color-muted);
		word-spacing: 0.35em;
	}
	.flow b {
		font-family: var(--font-sans);
		font-weight: 600;
		color: var(--color-ink);
	}

	.hero {
		position: absolute;
		left: 50%;
		top: calc(var(--nav) + (100svh - var(--nav)) / 2);
		translate: -50% -50%;
		width: min(1280px, 100%);
		padding: clamp(64px, 11vh, 130px) clamp(24px, 12vw, 220px);
		text-align: center;
		background: radial-gradient(
			closest-side,
			#fff 0%,
			#fff 70%,
			rgb(255 255 255 / 0.9) 84%,
			rgb(255 255 255 / 0) 100%
		);
	}
	.hero h1 {
		margin: 0;
		font-size: clamp(32px, 4.7vw, 68px);
		font-weight: 600;
		line-height: 1.14;
		letter-spacing: -0.025em;
		color: var(--color-ink);
	}
	.hero p {
		margin: 22px auto 0;
		max-width: 34em;
		font-size: clamp(15px, 1.2vw, 17.5px);
		line-height: 1.75;
		color: var(--color-body);
	}
	.cta {
		margin-top: 28px;
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 22px;
		font-size: 14px;
	}
	.hint {
		display: block;
		margin-top: 30px;
		font-size: 13px;
		color: var(--color-muted);
	}

	.lower,
	.rows {
		padding: 40px var(--gutter);
	}
	.act {
		display: grid;
		grid-template-columns: minmax(0, 7fr) minmax(0, 5fr);
		gap: clamp(24px, 5vw, 88px);
		align-items: end;
	}
	.act h2,
	.specs h2 {
		margin: 0;
		font-size: clamp(30px, 4.4vw, 64px);
		font-weight: 600;
		line-height: 1.14;
		letter-spacing: -0.025em;
		color: var(--color-ink);
	}
	.tally {
		margin: 0 0 16px;
		font-family: var(--font-mono);
		font-size: 14px;
		color: var(--color-accent);
		font-variant-numeric: tabular-nums;
	}
	.tally span {
		color: var(--color-muted);
		margin: 0 0.3em;
	}
	.lede {
		margin: 0;
		font-size: clamp(15px, 1.2vw, 17.5px);
		line-height: 1.75;
		color: var(--color-body);
		max-width: 30em;
	}

	/* The three tools the agent actually gets. */
	.said {
		margin: 0 0 clamp(8px, 1.6vh, 18px);
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 4px 10px;
		font-size: 15px;
		font-weight: 600;
		color: var(--color-ink);
	}
	.said span,
	.said em {
		font-style: normal;
		font-weight: 400;
		font-size: 13px;
		color: var(--color-muted);
	}
	.said em {
		margin-left: auto;
		font-variant-numeric: tabular-nums;
	}
	.rows ol {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.rows li {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 2px 20px;
		padding: clamp(3px, 0.7vh, 8px) 0;
	}
	.name {
		display: inline-block;
		transform-origin: left top;
		font-family: var(--font-mono);
		font-weight: 500;
		font-size: clamp(19px, 2.9vw, 42px);
		line-height: 1.3;
		letter-spacing: -0.02em;
		color: var(--color-ink);
		transition: color 240ms ease;
	}
	.meta {
		font-size: 15px;
		color: var(--color-muted);
	}
	.tag {
		padding: 3px 9px;
		border-radius: 6px;
		font-size: 12.5px;
		font-weight: 600;
		white-space: nowrap;
	}
	.tag-asks {
		background: var(--color-warning-bg);
		color: var(--color-warning-ink);
	}
	.tag-blocked {
		background: var(--color-subtle);
		color: #586780;
	}
	.blocked .name {
		color: #8795a8;
		text-decoration: line-through;
		text-decoration-thickness: 2px;
	}

	.try {
		display: grid;
		gap: 16px;
	}
	.control {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 8px 14px;
	}
	.control-label {
		flex: none;
		width: 4.6em;
		font-size: 13px;
		color: var(--color-muted);
	}
	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
	}
	.chip {
		height: 34px;
		padding: 0 12px;
		border-radius: 6px;
		border: 1px solid var(--color-line);
		background: #fff;
		font-size: 13.5px;
		font-weight: 500;
		color: var(--color-body);
		cursor: pointer;
		box-shadow: var(--shadow-control);
		transition:
			background-color 160ms ease,
			border-color 160ms ease,
			color 160ms ease,
			scale 160ms cubic-bezier(0.3, 1.6, 0.5, 1);
	}
	.chip:hover {
		border-color: var(--color-accent-border);
	}
	.chip:active {
		scale: 0.97;
		transition-duration: 80ms;
	}
	.chip[aria-pressed='true'] {
		background: var(--color-accent-soft);
		border-color: var(--color-accent-border);
		color: var(--color-accent-hover);
		box-shadow: none;
	}
	.seg {
		position: relative;
		display: grid;
		grid-template-columns: 1fr 1fr;
		padding: 3px;
		border-radius: 8px;
		background: var(--color-subtle);
	}
	.seg::before {
		content: '';
		position: absolute;
		top: 3px;
		bottom: 3px;
		left: 3px;
		width: calc(50% - 3px);
		border-radius: 6px;
		background: #fff;
		box-shadow: var(--shadow-control);
		translate: calc(100% * var(--at)) 0;
		transition: translate 280ms cubic-bezier(0.3, 1.25, 0.5, 1);
	}
	.seg button {
		position: relative;
		height: 30px;
		padding: 0 14px;
		font-family: var(--font-mono);
		font-size: 12.5px;
		color: #586780;
		cursor: pointer;
		transition: color 160ms ease;
	}
	.seg button[aria-pressed='true'] {
		color: var(--color-ink);
	}

	/* Pinned, scroll-driven layout. Without it the blocks above simply stack. */
	.is-animated {
		height: 100svh;
		overflow: hidden;
	}
	.is-animated .wall {
		position: absolute;
		inset: 0;
	}
	.is-animated .lower {
		position: absolute;
		left: 0;
		right: 0;
		top: calc(var(--nav) + var(--open-h));
		bottom: 0;
		display: grid;
		align-content: start;
		padding-block: clamp(28px, 7vh, 80px) 0;
	}
	.is-animated .act {
		visibility: hidden;
	}
	.is-animated .rows {
		position: absolute;
		left: 0;
		right: 0;
		top: calc(var(--nav) + var(--label-h));
		height: calc(var(--open-h) - var(--label-h));
		padding-block: 0;
		display: flex;
		flex-direction: column;
		justify-content: center;
		visibility: hidden;
	}
	.stage:not(.is-animated) .hint {
		display: none;
	}

	/* ---------- specs ---------- */
	.specs {
		padding: clamp(96px, 16vh, 180px) var(--gutter) clamp(72px, 12vh, 140px);
		display: grid;
		grid-template-columns: minmax(0, 7fr) minmax(0, 5fr);
		gap: clamp(24px, 5vw, 88px);
		align-items: start;
	}
	.specs h2 {
		font-size: clamp(28px, 3.4vw, 48px);
	}
	.specs dl {
		margin: 0;
	}
	.spec-row {
		position: relative;
		display: grid;
		gap: 4px;
		padding: 20px 0;
	}
	.rule {
		position: absolute;
		inset: 0 0 auto 0;
		height: 1px;
		background: var(--color-line);
		transform-origin: left;
	}
	.spec-row dt {
		font-size: 15px;
		font-weight: 600;
		color: var(--color-ink);
	}
	.spec-row dd {
		margin: 0;
		font-size: 16px;
		line-height: 1.75;
		color: var(--color-body);
		text-wrap: pretty;
	}

	/* ---------- install ---------- */
	.install {
		min-height: 100svh;
		padding: 0 var(--gutter);
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		text-align: center;
	}
	.install-label {
		margin: 0 0 22px;
		font-size: 15px;
		color: var(--color-muted);
	}
	.command {
		display: inline-flex;
		align-items: center;
		gap: 18px;
		max-width: 100%;
		padding: 16px 16px 16px 22px;
		border-radius: 8px;
		border: 1px solid var(--color-line);
		background: #fff;
		box-shadow: var(--shadow-floating);
		text-align: left;
		cursor: pointer;
		transition:
			border-color 160ms ease,
			scale 160ms cubic-bezier(0.3, 1.6, 0.5, 1);
	}
	.command:hover {
		border-color: var(--color-accent-border);
	}
	.command:active {
		scale: 0.985;
		transition-duration: 80ms;
	}
	.command code {
		font-family: var(--font-mono);
		font-size: clamp(13px, 1.4vw, 22px);
		line-height: 1.6;
		color: var(--color-ink);
	}
	.copy {
		flex: none;
		height: 32px;
		padding: 0 12px;
		display: inline-flex;
		align-items: center;
		border-radius: 6px;
		background: var(--color-accent);
		color: #fff;
		font-size: 13px;
		font-weight: 600;
	}
	.install-note {
		margin: 22px 0 0;
		font-size: 14px;
		color: var(--color-muted);
	}


	.toast {
		position: fixed;
		left: 50%;
		bottom: 28px;
		z-index: 30;
		translate: -50% 12px;
		padding: 10px 16px;
		border-radius: 8px;
		background: var(--color-ink);
		color: #e6edf5;
		font-size: 14px;
		white-space: nowrap;
		opacity: 0;
		pointer-events: none;
		transition:
			opacity 180ms ease,
			translate 240ms cubic-bezier(0.3, 1.3, 0.5, 1);
	}
	.toast.show {
		opacity: 1;
		translate: -50% 0;
	}

	@media (max-width: 760px) {
		.count,
		.said em {
			display: none;
		}
		.act {
			grid-template-columns: 1fr;
			gap: 16px;
			align-items: start;
		}
		.cta {
			flex-direction: column;
			gap: 14px;
		}
		.stage {
			--frac: 0.46;
		}
		/* On phones the four copies stack on top and the pitch sits below them. */
		.hero {
			left: 0;
			top: calc(var(--nav) + (100svh - var(--nav)) * var(--frac));
			bottom: 0;
			translate: none;
			width: 100%;
			padding: 0 20px;
			display: flex;
			flex-direction: column;
			justify-content: center;
			background: #fff;
		}
		.hero p {
			margin-top: 14px;
		}
		.cta {
			margin-top: 20px;
		}
		.hint {
			margin-top: 18px;
		}
		.name {
			flex-basis: 100%;
		}
		.hero h1 {
			font-size: 29px;
		}
		.specs {
			grid-template-columns: 1fr;
		}
		.command {
			flex-direction: column;
			align-items: stretch;
		}
		.copy {
			justify-content: center;
			height: 40px;
		}
		.install-note .link {
			display: block;
			margin-top: 6px;
		}
		.act2 .lede {
			display: none;
		}
		.control-label {
			width: 100%;
		}
		.seg button {
			height: 38px;
		}
		.chip {
			height: 40px;
		}
	}
</style>
