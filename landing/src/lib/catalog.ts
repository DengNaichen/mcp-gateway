// The tool wall on the landing page is a crop of this list. Names are the
// public tool names of each service's MCP server.

export type Service = { id: string; name: string; tools: string[] };

export const services: Service[] = [
	{
		id: 'github',
		name: 'GitHub',
		tools: [
			'create_issue',
			'get_issue',
			'list_issues',
			'update_issue',
			'add_issue_comment',
			'search_issues',
			'create_pull_request',
			'get_pull_request',
			'list_pull_requests',
			'update_pull_request',
			'merge_pull_request',
			'get_pull_request_diff',
			'get_pull_request_files',
			'get_pull_request_reviews',
			'get_pull_request_status',
			'create_pull_request_review',
			'update_pull_request_branch',
			'create_branch',
			'list_branches',
			'list_commits',
			'get_commit',
			'get_file_contents',
			'create_or_update_file',
			'delete_file',
			'push_files',
			'create_repository',
			'fork_repository',
			'search_repositories',
			'search_code',
			'search_users',
			'list_tags',
			'get_tag',
			'list_releases',
			'get_latest_release',
			'list_workflows',
			'list_workflow_runs',
			'get_workflow_run',
			'rerun_workflow_run',
			'cancel_workflow_run',
			'get_job_logs',
			'list_code_scanning_alerts',
			'get_code_scanning_alert',
			'list_secret_scanning_alerts',
			'get_secret_scanning_alert',
			'list_notifications',
			'list_discussions',
			'get_discussion',
			'get_me'
		]
	},
	{
		id: 'linear',
		name: 'Linear',
		tools: [
			'list_issues',
			'get_issue',
			'create_issue',
			'update_issue',
			'list_my_issues',
			'list_comments',
			'create_comment',
			'list_projects',
			'get_project',
			'create_project',
			'update_project',
			'list_project_labels',
			'list_teams',
			'get_team',
			'list_users',
			'get_user',
			'list_cycles',
			'list_issue_statuses',
			'get_issue_status',
			'list_issue_labels',
			'create_issue_label',
			'list_documents',
			'get_document',
			'search_documentation'
		]
	},
	{
		id: 'notion',
		name: 'Notion',
		tools: [
			'search',
			'fetch',
			'create_pages',
			'update_page',
			'move_pages',
			'duplicate_page',
			'create_database',
			'update_database',
			'create_comment',
			'get_comments',
			'get_teams',
			'get_users',
			'get_user',
			'get_self'
		]
	},
	{
		id: 'supabase',
		name: 'Supabase',
		tools: [
			'list_organizations',
			'get_organization',
			'list_projects',
			'get_project',
			'create_project',
			'pause_project',
			'restore_project',
			'get_cost',
			'confirm_cost',
			'list_tables',
			'list_extensions',
			'list_migrations',
			'apply_migration',
			'execute_sql',
			'get_logs',
			'get_advisors',
			'get_project_url',
			'get_anon_key',
			'generate_typescript_types',
			'search_docs',
			'list_edge_functions',
			'deploy_edge_function',
			'create_branch',
			'list_branches',
			'delete_branch',
			'merge_branch',
			'reset_branch',
			'rebase_branch'
		]
	},
	{
		id: 'vercel',
		name: 'Vercel',
		tools: [
			'list_teams',
			'list_projects',
			'get_project',
			'list_deployments',
			'get_deployment',
			'get_deployment_build_logs',
			'deploy_to_vercel',
			'check_domain_availability_and_price',
			'get_access_to_vercel_url',
			'web_fetch_vercel_url',
			'search_documentation'
		]
	},
	{
		id: 'playwright',
		name: 'Playwright',
		tools: [
			'browser_navigate',
			'browser_navigate_back',
			'browser_click',
			'browser_type',
			'browser_hover',
			'browser_drag',
			'browser_select_option',
			'browser_press_key',
			'browser_fill_form',
			'browser_file_upload',
			'browser_handle_dialog',
			'browser_snapshot',
			'browser_take_screenshot',
			'browser_console_messages',
			'browser_network_requests',
			'browser_evaluate',
			'browser_wait_for',
			'browser_tabs',
			'browser_resize',
			'browser_close',
			'browser_install'
		]
	}
];

// The four clients on the wall. Each one carries its own copy of the list.
export const wallClients = ['Claude Code', 'Cursor', 'Codex', 'OpenCode'];

export const allClients = ['Claude Code', 'Cursor', 'Codex', 'OpenCode', 'Pi', 'Antigravity'];

import type { Lang } from '#lib/i18n.svelte.js';

export type Pick = {
	service: string;
	tool: string;
	does: Record<Lang, string>;
	/** Changes something live, so the gateway asks before running it. */
	asks?: boolean;
};

export type Task = { say: Record<Lang, string>; picks: [Pick, Pick, Pick] };

export const tasks: Task[] = [
	{
		say: { en: 'Merge this PR', 'zh-CN': '把这个 PR 合了' },
		picks: [
			{ service: 'github', tool: 'get_pull_request', does: { en: 'Read this PR', 'zh-CN': '读这个 PR' } },
			{
				service: 'github',
				tool: 'get_pull_request_status',
				does: { en: 'Check CI status', 'zh-CN': '看检查过没过' }
			},
			{
				service: 'github',
				tool: 'merge_pull_request',
				does: { en: 'Merge', 'zh-CN': '合并' },
				asks: true
			}
		]
	},
	{
		say: { en: 'Check why production is failing', 'zh-CN': '查一下线上为什么报错' },
		picks: [
			{
				service: 'vercel',
				tool: 'list_deployments',
				does: { en: 'Find latest deploy', 'zh-CN': '找到最近一次部署' }
			},
			{
				service: 'supabase',
				tool: 'get_logs',
				does: { en: 'Read DB logs', 'zh-CN': '读数据库日志' }
			},
			{
				service: 'supabase',
				tool: 'execute_sql',
				does: { en: 'Query failing rows', 'zh-CN': '查出问题的那几行' },
				asks: true
			}
		]
	},
	{
		say: { en: 'Screenshot this bug and file an issue', 'zh-CN': '给这个 bug 截图，建个 issue' },
		picks: [
			{
				service: 'playwright',
				tool: 'browser_take_screenshot',
				does: { en: 'Capture broken page', 'zh-CN': '截下出错的页面' }
			},
			{
				service: 'linear',
				tool: 'list_issue_labels',
				does: { en: 'Find matching label', 'zh-CN': '找到合适的标签' }
			},
			{
				service: 'linear',
				tool: 'create_issue',
				does: { en: 'Create issue', 'zh-CN': '建 issue' }
			}
		]
	}
];

export type Repo = { id: string; path: string; services: string[] };

// Which services each repository may use. The second one is a personal blog
// that has no business touching the team's database or tracker.
export const repos: Repo[] = [
	{ id: 'work', path: '~/work/shop-api', services: services.map((s) => s.id) },
	{ id: 'blog', path: '~/me/blog', services: ['github', 'vercel', 'playwright'] }
];

export const serviceName = (id: string) => services.find((s) => s.id === id)?.name ?? id;

export const INSTALL =
	'curl -fsSL https://github.com/DengNaichen/mcp-gateway/releases/latest/download/install.sh | sh';
export const REPO_URL = 'https://github.com/DengNaichen/mcp-gateway';
export const RELEASE_URL = 'https://github.com/DengNaichen/mcp-gateway/releases/latest';
