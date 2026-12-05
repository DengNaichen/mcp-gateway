// Pages of the current desktop app, in sidebar order (cmd/gateway-desktop/internal/shell/app.go).
// Each page folder owns Page.svelte (receives `path`: segments after the page id)
// and nav.ts (sidebar badge). Keep this list in sync with the desktop sidebar.
import type { Component } from 'svelte'
import type { IconName } from '$lib/icons'
import type { ScenarioId } from '$lib/mock/scenario.svelte'

export type NavBadge = { text: string; tone?: 'danger' | 'warning' } | null
export type PageProps = { path: string[] }
type PageDef = {
  id: string
  labelKey: string
  icon: IconName
  group: 'workspace' | 'observability' | 'footer'
  load: () => Promise<{ default: Component<PageProps> }>
  badge: (s: ScenarioId) => NavBadge
}

import * as overview from './overview/nav'
import * as services from './services/nav'
import * as catalog from './catalog/nav'
import * as repos from './repos/nav'
import * as clients from './clients/nav'
import * as traces from './traces/nav'
import * as logs from './logs/nav'
import * as playground from './playground/nav'
import * as settings from './settings/nav'

export const pages: PageDef[] = [
  { id: 'overview', labelKey: 'nav.overview', icon: 'home', group: 'workspace', load: () => import('./overview/Page.svelte'), badge: overview.badge },
  { id: 'services', labelKey: 'nav.services', icon: 'server', group: 'workspace', load: () => import('./services/Page.svelte'), badge: services.badge },
  { id: 'catalog', labelKey: 'nav.catalog', icon: 'layers', group: 'workspace', load: () => import('./catalog/Page.svelte'), badge: catalog.badge },
  { id: 'repos', labelKey: 'nav.repos', icon: 'folderGit', group: 'workspace', load: () => import('./repos/Page.svelte'), badge: repos.badge },
  { id: 'clients', labelKey: 'nav.clients', icon: 'server', group: 'workspace', load: () => import('./clients/Page.svelte'), badge: clients.badge },
  { id: 'traces', labelKey: 'nav.traces', icon: 'gantt', group: 'observability', load: () => import('./traces/Page.svelte'), badge: traces.badge },
  { id: 'logs', labelKey: 'nav.logs', icon: 'activity', group: 'observability', load: () => import('./logs/Page.svelte'), badge: logs.badge },
  { id: 'playground', labelKey: 'nav.playground', icon: 'waypoints', group: 'observability', load: () => import('./playground/Page.svelte'), badge: playground.badge },
  { id: 'settings', labelKey: 'nav.settings', icon: 'settings', group: 'footer', load: () => import('./settings/Page.svelte'), badge: settings.badge },
]
