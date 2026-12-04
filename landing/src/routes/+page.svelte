<script lang="ts">
	import { onMount, tick } from 'svelte';
	import gsap from 'gsap';
	import { ScrollTrigger } from 'gsap/ScrollTrigger';
	import Lenis from 'lenis';
	import ClientIcon from '#lib/ClientIcon.svelte';
	import ServiceIcon from '#lib/ServiceIcon.svelte';
	import {
		services,
		wallClients,
		allClients,
		tasks,
		repos,
		INSTALL,
		REPO_URL,
		RELEASE_URL
	} from '#lib/catalog.ts';

	const NAV = 56;
	// Scroll progress of the pinned stage past which the topology switches into live routing.
	const ROUTE_AT = 0.73;

	let task = $state(0);
	let repo = $state(0);
	let routed = $state(false);
	let animated = $state(false);
	let toast = $state('');

	let stage: HTMLElement;
	let wall: HTMLElement;
	let hero: HTMLElement;
	let topoEl: HTMLElement;
	let act1: HTMLElement;
	let act2: HTMLElement;

	let topoSvgSize = $state({ w: 1, h: 1 });
	let leftPaths = $state<string[]>([]);
	let rightPaths = $state<string[]>([]);
	let routeInPath = $state('');
	let routeOutPaths = $state<string[]>([]);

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

	const serviceBrief: Record<string, string> = {
		github: 'PR · Issue · 工作流',
		linear: '需求 · 迭代 · 项目',
		notion: '文档 · 知识库',
		supabase: 'SQL · 日志 · 分支',
		vercel: '部署 · 构建日志',
		playwright: '页面 · 截图 · 调试'
	};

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

	// Act 2 reuses the same central Gateway hub while left collapses to the active
	// prompt card and right swaps to the three routed tools.
	async function route(switchTask = false) {
		await tick();
		computeTopologyGeometry();
		await tick();
		const promptCard = topoEl.querySelector<HTMLElement>('.topo-prompt-card');
		const toolRows = topoEl.querySelectorAll<HTMLElement>('.topo-tool');
		const lineIn = topoEl.querySelector<SVGPathElement>('.topo-route-in');
		const linesOut = topoEl.querySelectorAll<SVGPathElement>('.topo-route-out');
		const routeGroup = topoEl.querySelector<SVGGElement>('.topo-lines-act2');

		gsap.killTweensOf([promptCard, toolRows, lineIn, linesOut, routeGroup, act2]);
		gsap.set(routeGroup, { autoAlpha: 1 });
		if (!switchTask) {
			gsap.fromTo(
				promptCard,
				{ autoAlpha: 0, x: -12 },
				{ autoAlpha: 1, x: 0, duration: 0.36, ease: 'power3.out' }
			);
			gsap.fromTo(
				lineIn,
				{ autoAlpha: 0 },
				{ autoAlpha: 1, duration: 0.28, delay: 0.08, ease: 'power2.out' }
			);
		} else {
			gsap.set([promptCard, lineIn], { autoAlpha: 1, x: 0 });
		}
		gsap.fromTo(
			linesOut,
			{ autoAlpha: 0 },
			{ autoAlpha: 1, duration: 0.3, stagger: 0.04, delay: 0.08, ease: 'power2.out' }
		);
		gsap.fromTo(
			toolRows,
			{ autoAlpha: 0, x: 14 },
			{ autoAlpha: 1, x: 0, duration: 0.4, stagger: 0.055, delay: 0.06, ease: 'power3.out' }
		);
		if (!switchTask) {
			gsap.to(act2, { autoAlpha: 1, y: 0, duration: 0.42, delay: 0.1, ease: 'power2.out' });
		}
	}

	function unroute() {
		const promptCard = topoEl.querySelector<HTMLElement>('.topo-prompt-card');
		const toolRows = topoEl.querySelectorAll<HTMLElement>('.topo-tool');
		const routeGroup = topoEl.querySelector<SVGGElement>('.topo-lines-act2');
		gsap.killTweensOf([promptCard, toolRows, routeGroup, act2]);
		gsap.to([promptCard, toolRows, routeGroup], { autoAlpha: 0, duration: 0.18 });
		gsap.to(act2, { autoAlpha: 0, y: 16, duration: 0.18 });
	}

	function pickTask(i: number) {
		if (i === task) return;
		task = i;
		if (animated && routed) route(true);
	}

	function computeTopologyGeometry() {
		if (!topoEl) return;
		const inner = topoEl.querySelector<HTMLElement>('.topo-inner');
		const hub = topoEl.querySelector<HTMLElement>('.topo-hub');
		if (!inner || !hub) return;

		const ir = inner.getBoundingClientRect();
		const hr = hub.getBoundingClientRect();
		const cy = hr.top - ir.top + hr.height / 2;
		const hubLeft = hr.left - ir.left;
		const hubRight = hr.right - ir.left;

		topoSvgSize = { w: Math.max(1, Math.round(ir.width)), h: Math.max(1, Math.round(ir.height)) };

		const clientCards = [...inner.querySelectorAll<HTMLElement>('.topo-client-card')];
		const svcs = [...inner.querySelectorAll<HTMLElement>('.topo-service')];

		const lPaths: string[] = [];
		const prevCardX = clientCards.map((el) => gsap.getProperty(el, 'x'));
		const prevCardY = clientCards.map((el) => gsap.getProperty(el, 'y'));
		gsap.set(clientCards, { x: 0, y: 0 });
		clientCards.forEach((el) => {
			const r = el.getBoundingClientRect();
			const x = r.right - ir.left;
			const y = r.top - ir.top + r.height / 2;
			const dx = Math.max(18, (hubLeft - x) * 0.55);
			lPaths.push(`M ${x} ${y} C ${x + dx} ${y}, ${hubLeft - dx} ${cy}, ${hubLeft} ${cy}`);
		});
		clientCards.forEach((el, i) => gsap.set(el, { x: prevCardX[i], y: prevCardY[i] }));

		const rPaths: string[] = [];
		const prevSvcX = svcs.map((el) => gsap.getProperty(el, 'x'));
		const prevSvcY = svcs.map((el) => gsap.getProperty(el, 'y'));
		gsap.set(svcs, { x: 0, y: 0 });
		svcs.forEach((el) => {
			const r = el.getBoundingClientRect();
			const x = r.left - ir.left;
			const y = r.top - ir.top + r.height / 2;
			const dx = Math.max(18, (x - hubRight) * 0.55);
			rPaths.push(`M ${hubRight} ${cy} C ${hubRight + dx} ${cy}, ${x - dx} ${y}, ${x} ${y}`);
		});
		svcs.forEach((el, i) => gsap.set(el, { x: prevSvcX[i], y: prevSvcY[i] }));

		// Act 2 route lines: prompt card -> hub -> three picked tools.
		const promptCard = inner.querySelector<HTMLElement>('.topo-prompt-card');
		let rIn = '';
		if (promptCard) {
			const prevPx = gsap.getProperty(promptCard, 'x');
			gsap.set(promptCard, { x: 0 });
			const pr = promptCard.getBoundingClientRect();
			const px = pr.right - ir.left;
			const py = pr.top - ir.top + pr.height / 2;
			rIn = `M ${px} ${py} L ${hubLeft} ${cy}`;
			gsap.set(promptCard, { x: prevPx });
		}

		const toolEls = [...inner.querySelectorAll<HTMLElement>('.topo-tool')];
		const rOut: string[] = [];
		const prevToolX = toolEls.map((el) => gsap.getProperty(el, 'x'));
		gsap.set(toolEls, { x: 0 });
		toolEls.forEach((el) => {
			const r = el.getBoundingClientRect();
			const x = r.left - ir.left;
			const y = r.top - ir.top + r.height / 2;
			const dx = Math.max(18, (x - hubRight) * 0.55);
			rOut.push(`M ${hubRight} ${cy} C ${hubRight + dx} ${cy}, ${x - dx} ${y}, ${x} ${y}`);
		});
		toolEls.forEach((el, i) => gsap.set(el, { x: prevToolX[i] }));

		leftPaths = lPaths;
		rightPaths = rPaths;
		routeInPath = rIn;
		routeOutPaths = rOut;
	}

	onMount(() => {
		gsap.registerPlugin(ScrollTrigger);
		const mm = gsap.matchMedia();

		mm.add('(prefers-reduced-motion: reduce)', () => {
			tick().then(computeTopologyGeometry);
			const onResize = () => computeTopologyGeometry();
			window.addEventListener('resize', onResize);
			return () => window.removeEventListener('resize', onResize);
		});

		mm.add('(prefers-reduced-motion: no-preference)', () => {
			const lenis = new Lenis({ anchors: true });
			lenis.on('scroll', ScrollTrigger.update);
			const raf = (t: number) => lenis.raf(t * 1000);
			gsap.ticker.add(raf);
			gsap.ticker.lagSmoothing(0);

			animated = true;
			const bands = [...stage.querySelectorAll<HTMLElement>('.band')];
			const labels = bands.map((b) => b.querySelector<HTMLElement>('.label')!);
			const flow0 = bands[0].querySelector<HTMLElement>('.flow')!;
			let bandH = 0;
			let clipH = 0;
			let openH = 0;
			let clientFromX: number[] = [];
			let clientFromY: number[] = [];
			let serviceFromX: number[] = [];
			let serviceFromY: number[] = [];

			// Bands are crops of the list so no row is sliced through; topology lines
			// are measured from the actual client slot, hub, and service DOM anchors.
			const measure = () => {
				if (!stage) return;
				const h = stage.clientHeight - NAV;
				const frac = parseFloat(getComputedStyle(stage).getPropertyValue('--frac')) || 1;
				bandH = (h * frac) / 4;
				const first = flow0.firstElementChild!.getBoundingClientRect();
				const last = flow0.lastElementChild!.getBoundingClientRect();
				const nominal = parseFloat(getComputedStyle(flow0).lineHeight);
				const lines = Math.round((last.top - first.top) / nominal) + 1;
				const lineH = lines > 1 ? (last.top - first.top) / (lines - 1) : nominal;
				const top = first.top - bands[0].getBoundingClientRect().top;
				const rows = (n: number) => top + (n - 1) * lineH + first.height + 2;
				const fit = (px: number) =>
					Math.max(1, Math.min(lines, Math.floor((px - top - first.height - 2) / lineH) + 1));
				clipH = rows(fit(bandH));
				openH = Math.max(260, Math.round(h * 0.48));
				stage.style.setProperty('--clip-h', `${clipH}px`);
				stage.style.setProperty('--open-h', `${openH}px`);

				// Measure natural initial positions so both left client cards and right service
				// rows fly from the scattered hero wall into their exact (0, 0) CSS slots.
				const cardEls = [...topoEl.querySelectorAll<HTMLElement>('.topo-client-card')];
				const prevCardX = cardEls.map((el) => gsap.getProperty(el, 'x'));
				const prevCardY = cardEls.map((el) => gsap.getProperty(el, 'y'));
				gsap.set(cardEls, { x: 0, y: 0 });
				const slots = [...topoEl.querySelectorAll<HTMLElement>('.topo-slot-label')];
				clientFromX = cardEls.map((_, i) => {
					const a = labels[i].getBoundingClientRect();
					const b = slots[i].getBoundingClientRect();
					return a.left - b.left;
				});
				clientFromY = cardEls.map((_, i) => {
					const a = labels[i].getBoundingClientRect();
					const b = slots[i].getBoundingClientRect();
					return a.top + a.height / 2 - (b.top + b.height / 2);
				});
				cardEls.forEach((el, i) => gsap.set(el, { x: prevCardX[i], y: prevCardY[i] }));

				const svcEls = [...topoEl.querySelectorAll<HTMLElement>('.topo-service')];
				const prevSvcX = svcEls.map((el) => gsap.getProperty(el, 'x'));
				const prevSvcY = svcEls.map((el) => gsap.getProperty(el, 'y'));
				gsap.set(svcEls, { x: 0, y: 0 });
				const stageRect = stage.getBoundingClientRect();
				serviceFromX = [];
				serviceFromY = [];
				svcEls.forEach((el, idx) => {
					const target = el.getBoundingClientRect();
					const id = services[idx].id;
					// Prefer a visible service heading in the tool wall (spread across bands)
					// so each service flies out from the scattered wall into its right-column slot.
					const candidates = [...wall.querySelectorAll<HTMLElement>(`b[data-svc="${id}"]`)];
					const pick =
						candidates.find((c, ci) => {
							const r = c.getBoundingClientRect();
							const bandRect = bands[ci]?.getBoundingClientRect();
							return (
								bandRect &&
								r.top >= bandRect.top &&
								r.bottom <= bandRect.bottom &&
								r.left > stageRect.left + stageRect.width * 0.25
							);
						}) ?? candidates[idx % candidates.length];
					if (pick) {
						const pr = pick.getBoundingClientRect();
						const clampY = Math.min(
							stageRect.bottom - 48,
							Math.max(stageRect.top + NAV + 24, pr.top)
						);
						const clampX = Math.min(
							target.left - 36,
							Math.max(stageRect.left + stageRect.width * 0.3, pr.left)
						);
						serviceFromX.push(clampX - target.left);
						serviceFromY.push(clampY - target.top);
					} else {
						serviceFromX.push(-120);
						serviceFromY.push((idx - 2.5) * 32);
					}
				});
				svcEls.forEach((el, i) => gsap.set(el, { x: prevSvcX[i], y: prevSvcY[i] }));

				computeTopologyGeometry();
			};

			let alive = true;
			let tl: gsap.core.Timeline;
			// Wait a frame so the stage has its pinned layout, measure geometry, then wait
			// another tick so Svelte renders the SVG paths before GSAP binds them.
			tick()
				.then(() => {
					if (!alive || !stage) return;
					measure();
					return tick();
				})
				.then(() => {
					if (!alive || !stage) return;
					const pathsIn = topoEl.querySelectorAll<SVGPathElement>('.topo-path-in');
					const pathsOut = topoEl.querySelectorAll<SVGPathElement>('.topo-path-out');
					const linesAct1 = topoEl.querySelector<SVGGElement>('.topo-lines-act1')!;
					const linesAct2 = topoEl.querySelector<SVGGElement>('.topo-lines-act2')!;
					const clientCards = [...topoEl.querySelectorAll<HTMLElement>('.topo-client-card')];
					const leftCol = topoEl.querySelector<HTMLElement>('.topo-left')!;
					const rightCol = topoEl.querySelector<HTMLElement>('.topo-right')!;
					const promptCard = topoEl.querySelector<HTMLElement>('.topo-prompt-card')!;
					const toolRows = topoEl.querySelectorAll<HTMLElement>('.topo-tool');
					const hub = topoEl.querySelector<HTMLElement>('.topo-hub')!;
					const serviceNodes = [...topoEl.querySelectorAll<HTMLElement>('.topo-service')];
					const serviceExtras = topoEl.querySelectorAll<HTMLElement>(
						'.topo-ring, .topo-service-brief'
					);

					gsap.set([pathsIn, pathsOut], { strokeDasharray: 1, strokeDashoffset: 1 });
					clientCards.forEach((el, i) => {
						gsap.set(el, {
							autoAlpha: 0,
							x: clientFromX[i],
							y: clientFromY[i],
							borderColor: 'transparent',
							backgroundColor: 'transparent'
						});
					});
					gsap.set(hub, { autoAlpha: 0, scale: 0.92 });
					gsap.set([promptCard, toolRows, linesAct2], { autoAlpha: 0 });
					gsap.set(serviceExtras, { autoAlpha: 0 });
					serviceNodes.forEach((el, i) => {
						gsap.set(el, {
							autoAlpha: 0,
							x: serviceFromX[i],
							y: serviceFromY[i],
							borderColor: 'transparent',
							backgroundColor: 'transparent'
						});
					});
					gsap.set(topoEl, { autoAlpha: 1 });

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

					// 0.00–0.12: Hero leaves upward.
					tl.to(hero, { autoAlpha: 0, y: -48, duration: 0.12, ease: 'power2.in' }, 0);

					// 0.04–0.22: Repeated tool walls drain away; bands become transparent.
					tl.to(
						stage.querySelectorAll('.band .flow'),
						{ autoAlpha: 0, x: -16, duration: 0.14, stagger: 0.015, ease: 'power1.in' },
						0.04
					);
					tl.fromTo(
						bands,
						{ '--veil': 1 },
						{ '--veil': 0, duration: 0.12, immediateRender: false },
						0.06
					);

					// 0.08–0.32: Both client cards and service rows fly from the hero wall into
					// their exact CSS (0, 0) slots so they can never drift out of alignment.
					tl.to(labels, { autoAlpha: 0, duration: 0.03 }, 0.07);
					clientCards.forEach((card, i) => {
						const at = 0.08 + i * 0.018;
						tl.fromTo(
							card,
							{ autoAlpha: 0, x: () => clientFromX[i], y: () => clientFromY[i] },
							{ autoAlpha: 1, x: 0, y: 0, duration: 0.24, ease: 'power2.inOut' },
							at
						);
					});
					serviceNodes.forEach((node, i) => {
						const at = 0.09 + i * 0.014;
						tl.fromTo(
							node,
							{ autoAlpha: 0, x: () => serviceFromX[i], y: () => serviceFromY[i] },
							{ autoAlpha: 1, x: 0, y: 0, duration: 0.24, ease: 'power2.inOut' },
							at
						);
					});

					// 0.26–0.44: Pill frames settle around both columns + curves draw through Gateway.
					tl.to(
						clientCards,
						{
							borderColor: '#e2e8f0',
							backgroundColor: '#ffffff',
							duration: 0.08,
							stagger: 0.012,
							ease: 'power2.out'
						},
						0.28
					);
					tl.to(
						serviceNodes,
						{
							borderColor: '#e2e8f0',
							backgroundColor: '#ffffff',
							duration: 0.08,
							stagger: 0.01,
							ease: 'power2.out'
						},
						0.32
					);
					tl.to(
						serviceExtras,
						{ autoAlpha: 1, duration: 0.08, stagger: 0.008, ease: 'power2.out' },
						0.34
					);
					tl.to(
						pathsIn,
						{ strokeDashoffset: 0, duration: 0.14, stagger: 0.012, ease: 'power2.out' },
						0.28
					);
					tl.to(hub, { autoAlpha: 1, scale: 1, duration: 0.1, ease: 'power3.out' }, 0.33);
					tl.to(
						pathsOut,
						{ strokeDashoffset: 0, duration: 0.12, stagger: 0.01, ease: 'power2.out' },
						0.37
					);

					// 0.44–0.52: Act 1 copy arrives as the topology settles, then holds still.
					tl.fromTo(
						act1,
						{ autoAlpha: 0, y: 28 },
						{ autoAlpha: 1, y: 0, duration: 0.09, ease: 'power2.out' },
						0.45
					);

					// 0.66–0.73: Act 1 sides and lines fade out while the central Gateway hub stays anchored.
					tl.to(act1, { autoAlpha: 0, y: -24, duration: 0.06, ease: 'power1.in' }, 0.66);
					tl.to(
						[leftCol, rightCol, linesAct1],
						{ autoAlpha: 0, duration: 0.06, ease: 'power1.in' },
						0.66
					);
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
						<span class="label"><ClientIcon name={client} />{client}</span>
					</div>
					<p class="flow">
						{#each services as s (s.id)}<b data-svc={s.id}>{s.name}</b>{' '}{#each s.tools as t (t)}<span
									data-tool="{s.id}.{t}">{t}</span
								>{' '}{/each}{/each}
					</p>
				</div>
			{/each}
		</div>

		<div class="hero" bind:this={hero}>
			<h1>一个本地入口，<br />管好所有 MCP。</h1>
			<div class="cta">
				<button class="btn btn-primary" onclick={copyInstall}>复制安装命令</button>
				<a class="link" href={RELEASE_URL}>在 GitHub 下载 →</a>
			</div>
		</div>

		<div
			class="topology"
			class:is-routed={routed}
			bind:this={topoEl}
			aria-label="所有客户端通过 MCP Gateway 连接上游服务并按需路由工具"
		>
			<div class="topo-inner">
				<svg
					class="topo-svg"
					viewBox="0 0 {topoSvgSize.w} {topoSvgSize.h}"
					width={topoSvgSize.w}
					height={topoSvgSize.h}
					fill="none"
					aria-hidden="true"
				>
					<defs>
						<linearGradient id="topo-in" x1="0%" y1="0%" x2="100%" y2="0%">
							<stop offset="0%" stop-color="#d4dce8" />
							<stop offset="100%" stop-color="#635bff" stop-opacity="0.65" />
						</linearGradient>
						<linearGradient id="topo-out" x1="0%" y1="0%" x2="100%" y2="0%">
							<stop offset="0%" stop-color="#635bff" stop-opacity="0.65" />
							<stop offset="100%" stop-color="#d4dce8" />
						</linearGradient>
					</defs>
					<g class="topo-lines-act1">
						{#each leftPaths as d, i (i)}
							<path class="topo-path topo-path-in" {d} stroke="url(#topo-in)" pathLength="1" />
						{/each}
						{#each rightPaths as d, i (i)}
							<path class="topo-path topo-path-out" {d} stroke="url(#topo-out)" pathLength="1" />
						{/each}
					</g>
					<g class="topo-lines-act2">
						{#if routeInPath}
							<path class="topo-path topo-route-in" d={routeInPath} />
						{/if}
						{#each routeOutPaths as d, i (i)}
							{@const p = picks[i]}
							{@const blocked = p ? !allowed.includes(p.service) : false}
							<path class="topo-path topo-route-out" class:is-blocked={blocked} {d} />
						{/each}
					</g>
				</svg>

				<div class="topo-left-wrap">
					<div class="topo-col topo-left">
						{#each wallClients as client (client)}
							<div class="topo-client-card">
								<span class="topo-slot-label"><ClientIcon name={client} />{client}</span>
							</div>
						{/each}
					</div>

					<div class="topo-prompt-card">
						<div class="topo-prompt-head">
							<ClientIcon name="Claude Code" />
							<span>Claude Code</span>
						</div>
						<p class="topo-prompt-say">“{tasks[task].say}”</p>
						<span class="topo-prompt-repo">{repos[repo].path}</span>
					</div>
				</div>

				<div class="topo-hub">
					<div class="topo-hub-mark">
						<svg viewBox="0 0 180 180" width="34" height="34" fill="none" aria-hidden="true">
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
					</div>
					<span class="topo-hub-name">MCP Gateway</span>
					<span class="topo-hub-pill" class:is-active={routed}>
						{#if !routed}
							本地入口
						{:else if blockedN}
							按仓库放行
						{:else}
							按需路由
						{/if}
					</span>
				</div>

				<div class="topo-right-wrap">
					<div class="topo-col topo-right">
						{#each services as s (s.id)}
							<div class="topo-service">
								<span class="topo-service-main">
									<i class="topo-ring"></i>
									<ServiceIcon id={s.id} />
									<b>{s.name}</b>
								</span>
								<span class="topo-service-brief">{serviceBrief[s.id]}</span>
							</div>
						{/each}
					</div>

					<div class="topo-col topo-tools">
						{#each picks as p (task + p.tool)}
							{@const blocked = !allowed.includes(p.service)}
							<div class="topo-tool" class:blocked>
								<span class="topo-tool-main">
									<i class="topo-tool-dot"></i>
									<ServiceIcon id={p.service} />
									<code class="topo-tool-name">{p.tool}</code>
								</span>
								<span class="topo-tool-side">
									<span class="topo-tool-does">{p.does}</span>
									{#if blocked}
										<span class="tag tag-blocked">这个仓库没授权</span>
									{:else if p.asks}
										<span class="tag tag-asks">执行前先问你</span>
									{/if}
								</span>
							</div>
						{/each}
					</div>
				</div>
			</div>
		</div>

		<div class="lower">
			<div class="act act1" bind:this={act1}>
				<div>
					<p class="tally">各配各的 <span>→</span> 共用一份</p>
					<h2>配一次，<br />所有客户端共用。</h2>
				</div>
				<p class="lede">
					GitHub、Linear、Supabase……每个服务只在 MCP Gateway 里连一次。Claude
					Code、Cursor、Codex、OpenCode 连的是同一个入口，再装一个新客户端，也不用从头配。
				</p>
			</div>
		</div>

		<div class="lower lower-2">
			<div class="act act2" bind:this={act2}>
				<div>
					<p class="tally">
						全量清单 <span>→</span> 按需取用{blockedN ? ' · 按仓库放行' : ''}
					</p>
					<h2>用到哪个，<br />才取哪个。</h2>
				</div>
				<div class="try">
					<p class="lede">
						Agent 不再把整份工具说明全背在身上。它说出要做的事，MCP Gateway
						只把对得上的交给它，对话留给代码。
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
	.cta {
		margin-top: 28px;
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 22px;
		font-size: 14px;
	}

	.lower {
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

	.tag {
		padding: 3px 8px;
		border-radius: 6px;
		font-size: 11.5px;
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

	/* ---------- topology (Act 1 & Act 2 shared stage) ---------- */
	.topology {
		padding: 36px var(--gutter);
	}
	.topo-inner {
		position: relative;
		max-width: 1060px;
		height: 100%;
		min-height: 280px;
		margin: 0 auto;
		display: grid;
		grid-template-columns: 196px 168px minmax(0, 1fr);
		column-gap: clamp(40px, 5.5vw, 76px);
		align-items: center;
	}
	.topo-svg {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		pointer-events: none;
		overflow: visible;
	}
	.topo-path {
		stroke-width: 1.5;
		stroke-linecap: round;
		transition:
			stroke 220ms ease,
			stroke-opacity 220ms ease;
	}
	.topo-route-in {
		stroke: #635bff;
		stroke-opacity: 0.65;
		stroke-dasharray: 4 4;
	}
	.topo-route-out {
		stroke: #635bff;
		stroke-opacity: 0.72;
	}
	.topo-route-out.is-blocked {
		stroke: #cbd5e1;
		stroke-opacity: 0.9;
		stroke-dasharray: 4 4;
	}
	.topo-left-wrap,
	.topo-right-wrap {
		position: relative;
		z-index: 1;
		display: grid;
		align-items: center;
	}
	.topo-left-wrap > *,
	.topo-right-wrap > * {
		grid-area: 1 / 1;
	}
	.topo-col {
		position: relative;
		z-index: 1;
		display: flex;
		flex-direction: column;
	}
	.topo-left {
		gap: 10px;
	}
	.topo-right {
		gap: 8px;
	}
	.topo-tools {
		gap: 12px;
	}
	.topo-client-card {
		height: 42px;
		padding: 0 14px;
		border-radius: 10px;
		border: 1px solid var(--color-line);
		background: #fff;
		display: flex;
		align-items: center;
	}
	.topo-slot-label {
		display: inline-flex;
		align-items: center;
		gap: 7px;
		font-size: 13px;
		font-weight: 600;
		color: var(--color-ink);
		white-space: nowrap;
	}
	.topo-prompt-card {
		padding: 16px;
		border-radius: 14px;
		border: 1px solid var(--color-line);
		background: #fff;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.topo-prompt-head {
		display: inline-flex;
		align-items: center;
		gap: 7px;
		font-size: 12.5px;
		font-weight: 600;
		color: var(--color-ink);
	}
	.topo-prompt-say {
		margin: 0;
		font-size: 13.5px;
		font-weight: 600;
		line-height: 1.45;
		color: var(--color-ink);
	}
	.topo-prompt-repo {
		font-family: var(--font-mono);
		font-size: 11.5px;
		color: var(--color-body);
	}
	.topo-hub {
		position: relative;
		z-index: 2;
		padding: 20px 16px 18px;
		border-radius: 16px;
		border: 1.5px solid var(--color-ink);
		background: #fff;
		display: flex;
		flex-direction: column;
		align-items: center;
		text-align: center;
		gap: 6px;
	}
	.topo-hub-mark {
		display: grid;
		place-items: center;
		color: var(--color-ink);
		margin-bottom: 2px;
	}
	.topo-hub-name {
		font-size: 14px;
		font-weight: 600;
		letter-spacing: -0.01em;
		color: var(--color-ink);
		white-space: nowrap;
	}
	.topo-hub-pill {
		margin-top: 4px;
		padding: 3px 10px;
		border-radius: 999px;
		background: var(--color-ink);
		color: #fff;
		font-size: 11px;
		font-weight: 500;
		line-height: 1.4;
		transition: background-color 220ms ease;
	}
	.topo-hub-pill.is-active {
		background: var(--color-accent);
	}
	.topo-service {
		height: 38px;
		padding: 0 16px;
		border-radius: 10px;
		border: 1px solid var(--color-line);
		background: #fff;
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 14px;
		white-space: nowrap;
	}
	.topo-service-main {
		display: inline-flex;
		align-items: center;
		gap: 9px;
	}
	.topo-service-main b {
		font-size: 13.5px;
		font-weight: 600;
		color: var(--color-ink);
	}
	.topo-ring {
		width: 7px;
		height: 7px;
		border-radius: 999px;
		border: 1.5px solid #9aa7b8;
		flex: none;
	}
	.topo-service-brief {
		font-size: 12.5px;
		color: var(--color-body);
	}
	.topo-tool {
		min-height: 48px;
		padding: 8px 16px;
		border-radius: 12px;
		border: 1.5px solid var(--color-ink);
		background: #fff;
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		transition:
			border-color 220ms ease,
			background-color 220ms ease,
			opacity 220ms ease;
	}
	.topo-tool.blocked {
		border: 1px dashed #cbd5e1;
		background: #f8fafc;
	}
	.topo-tool-main {
		display: inline-flex;
		align-items: center;
		gap: 9px;
		min-width: 0;
	}
	.topo-tool-dot {
		width: 8px;
		height: 8px;
		border-radius: 999px;
		background: var(--color-ink);
		box-shadow: 0 0 0 3px rgb(10 37 64 / 0.12);
		flex: none;
		transition:
			background-color 220ms ease,
			box-shadow 220ms ease;
	}
	.topo-tool.blocked .topo-tool-dot {
		background: transparent;
		border: 1.5px solid #94a3b8;
		box-shadow: none;
	}
	.topo-tool-name {
		font-family: var(--font-mono);
		font-size: 13.5px;
		font-weight: 600;
		color: var(--color-ink);
		letter-spacing: -0.01em;
		transition: color 220ms ease;
	}
	.topo-tool.blocked .topo-tool-name {
		color: #5c6b7f;
		text-decoration: line-through;
		text-decoration-thickness: 1.5px;
	}
	.topo-tool-side {
		display: inline-flex;
		align-items: center;
		gap: 8px;
		flex: none;
	}
	.topo-tool-does {
		font-size: 12.5px;
		color: var(--color-body);
		white-space: nowrap;
	}
	.topo-tool.blocked .topo-tool-does {
		display: none;
	}
	.stage:not(.is-animated) .topo-prompt-card,
	.stage:not(.is-animated) .topo-tools,
	.stage:not(.is-animated) .topo-lines-act2 {
		display: none;
	}

	/* Pinned, scroll-driven layout. Without it the blocks above simply stack. */
	.is-animated {
		height: 100svh;
		overflow: hidden;
	}
	.is-animated .wall {
		position: absolute;
		inset: 0;
		z-index: 2;
		pointer-events: none;
	}
	.is-animated .hero {
		z-index: 4;
	}
	.is-animated .topology {
		position: absolute;
		left: 0;
		right: 0;
		top: var(--nav);
		height: var(--open-h);
		padding: 20px var(--gutter) 12px;
		z-index: 1;
		visibility: hidden;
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
		.topo-service-brief,
		.topo-hub-pill {
			display: none;
		}
		.topo-inner {
			grid-template-columns: 118px 84px minmax(0, 1fr);
			column-gap: 14px;
		}
		.topology.is-routed .topo-inner {
			grid-template-columns: 1fr;
			align-content: center;
			gap: 10px;
		}
		.topology.is-routed .topo-svg,
		.topology.is-routed .topo-hub,
		.topology.is-routed .topo-left,
		.topology.is-routed .topo-right {
			display: none;
		}
		.topo-prompt-card {
			padding: 12px 14px;
			gap: 4px;
		}
		.topo-tools {
			gap: 8px;
		}
		.topo-tool {
			min-height: 40px;
			padding: 6px 12px;
			border-radius: 10px;
		}
		.topo-tool-name {
			font-size: 12px;
		}
		.topo-tool-does {
			display: none;
		}
		.topo-hub {
			padding: 12px 6px;
			border-radius: 12px;
		}
		.topo-hub-mark svg {
			width: 26px;
			height: 26px;
		}
		.topo-hub-name {
			font-size: 11px;
		}
		.topo-client-card {
			height: 34px;
			padding: 0 9px;
			border-radius: 8px;
		}
		.topo-service {
			height: 32px;
			padding: 0 9px;
			border-radius: 8px;
		}
		.label,
		.topo-slot-label,
		.topo-service-main b {
			font-size: 11.5px;
		}
		.topo-left {
			gap: 8px;
		}
		.topo-right {
			gap: 6px;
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
		.cta {
			margin-top: 20px;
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
