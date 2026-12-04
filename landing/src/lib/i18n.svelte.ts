export type Lang = 'en' | 'zh-CN';

const STORAGE_KEY = 'mgw-landing-lang';

function normalizeLang(raw: string | null | undefined): Lang | null {
	if (!raw) return null;
	const s = raw.trim().toLowerCase().replaceAll('_', '-');
	if (s === 'zh' || s === 'zh-cn' || s.startsWith('zh-hans')) return 'zh-CN';
	if (s === 'en' || s.startsWith('en-')) return 'en';
	return null;
}

class I18nState {
	lang = $state<Lang>('en');
}

export const i18n = new I18nState();

export function initLang(): Lang {
	if (typeof window === 'undefined') return i18n.lang;
	const params = new URLSearchParams(window.location.search);
	const fromQuery = normalizeLang(params.get('lang'));
	const fromStorage = normalizeLang(window.localStorage.getItem(STORAGE_KEY));
	const resolved = fromQuery ?? fromStorage ?? 'en';
	i18n.lang = resolved;
	document.documentElement.lang = resolved;
	return resolved;
}

export function setLang(next: Lang): void {
	i18n.lang = next;
	if (typeof window !== 'undefined') {
		try {
			window.localStorage.setItem(STORAGE_KEY, next);
		} catch {
			// Ignore storage quota / privacy mode errors.
		}
		document.documentElement.lang = next;
	}
}

export const messages = {
	en: {
		meta: {
			title: 'MCP Gateway · Configure once, load tools on demand',
			description:
				'A local MCP gateway on your machine. Configure services once for Claude Code, Cursor, and Codex; agents fetch only the tools they need instead of carrying every schema.'
		},
		nav: {
			install: 'Install',
			langAria: 'Switch language'
		},
		hero: {
			h1Line1: 'One local entry,',
			h1Line2: 'every MCP under control.',
			copyInstall: 'Copy install command',
			downloadGithub: 'Download on GitHub →'
		},
		topology: {
			ariaLabel: 'All clients connect to upstream services through MCP Gateway with on-demand tool routing',
			hubLocalEntry: 'Local entry',
			hubApproved: 'Approved',
			hubDenied: 'Blocked',
			hubLiveTrace: 'Live trace',
			hubRepoScoped: 'Repo-scoped',
			hubOnDemand: 'On-demand',
			tagBlocked: 'Blocked for this repo',
			tagAsks: 'Asks before running'
		},
		serviceBrief: {
			github: 'PRs · Issues · Workflows',
			linear: 'Issues · Cycles · Projects',
			notion: 'Docs · Knowledge Base',
			supabase: 'SQL · Logs · Branches',
			vercel: 'Deployments · Build Logs',
			playwright: 'Pages · Screenshots · Debug'
		} as Record<string, string>,
		act1: {
			tallyLeft: 'Per-client configs',
			tallyRight: 'One shared gateway',
			h2Line1: 'Configure once,',
			h2Line2: 'shared by every client.',
			lede: 'GitHub, Linear, Supabase… connect each service once in MCP Gateway. Claude Code, Cursor, Codex, and OpenCode share the same endpoint—add a new client without reconfiguring anything.'
		},
		act2: {
			tallyLeft: 'Full tool dump',
			tallyRight: 'On-demand routing',
			tallyScopedSuffix: ' · Repo-scoped',
			h2Line1: 'Load only',
			h2Line2: 'what you need.',
			lede: 'Agents no longer carry every tool schema in context. They describe the task, and MCP Gateway hands over only the matching tools—leaving context for code.',
			switchTask: 'Try another task',
			switchRepo: 'Switch repo'
		},
		act3: {
			tallyLeft: 'Call tracing',
			tallyRight: 'Audit trail',
			h2Line1: 'Every call,',
			h2Line2: 'fully visible.',
			allow: 'Allow',
			deny: 'Deny',
			resetTitle: 'Click to reset state',
			approvedPrefix: 'Allowed',
			deniedLabel: 'Denied · Reset',
			discoverArgs: 'intent: "Merge this PR"',
			discoverStatus: '3 matched',
			mergeStatus: 'Awaiting approval'
		},
		install: {
			osAriaLabel: 'Select operating system',
			copyAriaLabel: 'Copy install command',
			copyBtn: 'Copy',
			downloadGithub: 'Download on GitHub →'
		},
		toast: {
			copied: 'Copied install command—paste in your terminal to run',
			copyFailed: 'Copy failed—please select the command manually'
		}
	},
	'zh-CN': {
		meta: {
			title: 'MCP Gateway · 服务只配一次，Agent 用到哪个才取哪个',
			description:
				'跑在你电脑上的 MCP 网关。服务只配一次，Claude Code、Cursor、Codex 共用；Agent 不必背着全部工具说明，用到哪个才取哪个。'
		},
		nav: {
			install: '安装',
			langAria: '切换语言'
		},
		hero: {
			h1Line1: '一个本地入口，',
			h1Line2: '管好所有 MCP。',
			copyInstall: '复制安装命令',
			downloadGithub: '在 GitHub 下载 →'
		},
		topology: {
			ariaLabel: '所有客户端通过 MCP Gateway 连接上游服务并按需路由工具',
			hubLocalEntry: '本地入口',
			hubApproved: '已放行',
			hubDenied: '已拦截',
			hubLiveTrace: '实时追踪',
			hubRepoScoped: '按仓库放行',
			hubOnDemand: '按需路由',
			tagBlocked: '这个仓库没授权',
			tagAsks: '执行前先问你'
		},
		serviceBrief: {
			github: 'PR · Issue · 工作流',
			linear: '需求 · 迭代 · 项目',
			notion: '文档 · 知识库',
			supabase: 'SQL · 日志 · 分支',
			vercel: '部署 · 构建日志',
			playwright: '页面 · 截图 · 调试'
		} as Record<string, string>,
		act1: {
			tallyLeft: '各配各的',
			tallyRight: '共用一份',
			h2Line1: '配一次，',
			h2Line2: '所有客户端共用。',
			lede: 'GitHub、Linear、Supabase……每个服务只在 MCP Gateway 里连一次。Claude Code、Cursor、Codex、OpenCode 连的是同一个入口，再装一个新客户端，也不用从头配。'
		},
		act2: {
			tallyLeft: '全量清单',
			tallyRight: '按需取用',
			tallyScopedSuffix: ' · 按仓库放行',
			h2Line1: '用到哪个，',
			h2Line2: '才取哪个。',
			lede: 'Agent 不再把整份工具说明全背在身上。它说出要做的事，MCP Gateway 只把对得上的交给它，对话留给代码。',
			switchTask: '换一件事',
			switchRepo: '换个仓库'
		},
		act3: {
			tallyLeft: '调用追踪',
			tallyRight: '审计留痕',
			h2Line1: '每次调用，',
			h2Line2: '都看得清。',
			allow: '允许',
			deny: '拒绝',
			resetTitle: '点击重置状态',
			approvedPrefix: '已放行',
			deniedLabel: '已拒绝 · 重置',
			discoverArgs: 'intent: "把这个 PR 合了"',
			discoverStatus: '命中 3 个',
			mergeStatus: '等待审批'
		},
		install: {
			osAriaLabel: '选择操作系统',
			copyAriaLabel: '复制安装命令',
			copyBtn: '复制',
			downloadGithub: '在 GitHub 下载 →'
		},
		toast: {
			copied: '已复制安装命令，粘贴到终端运行',
			copyFailed: '复制失败，请手动选中命令'
		}
	}
} as const;
