// Pages of the current desktop app, in sidebar order (cmd/gateway-desktop/frontend/src/Application.svelte).
// Static imports avoid blank frames when switching tabs in the embedded desktop bundle.
import type { Component } from 'svelte'
import type { IconName } from '@mcp-gateway/ui/core/icons'
import type { ScenarioId } from '$data/scenario.svelte'

export type NavBadge =
  | { kind: 'dot'; tone: 'danger' | 'warning'; title?: string }
  | { kind: 'count'; tone: 'danger' | 'warning'; count: number; title?: string }
  | { kind: 'shortcut'; text: string }
  | null
export type PageProps = { path: string[] }
type PageDef = {
  id: string
  labelKey: string
  icon: IconName
  group: 'workspace' | 'observability' | 'footer'
  component: Component<PageProps>
  load: () => Promise<{ default: Component<PageProps> }>
  badge: (s: ScenarioId) => NavBadge
}

import OverviewPage from './overview/Page.svelte'
import ServicesPage from './services/Page.svelte'
import ReposPage from './repos/Page.svelte'
import ClientsPage from './clients/Page.svelte'
import TracesPage from './traces/Page.svelte'
import LogsPage from './logs/Page.svelte'
import PlaygroundPage from './playground/Page.svelte'
import SettingsPage from './settings/Page.svelte'

import * as overview from './overview/nav'
import * as services from './services/nav'
import * as repos from './repos/nav'
import * as clients from './clients/nav'
import * as traces from './traces/nav'
import * as logs from './logs/nav'
import * as playground from './playground/nav'
import * as settings from './settings/nav'

const resolved = (component: Component<PageProps>) => () => Promise.resolve({ default: component })

export const pages: PageDef[] = [
  { id: 'overview', labelKey: 'nav.overview', icon: 'home', group: 'workspace', component: OverviewPage, load: resolved(OverviewPage), badge: overview.badge },
  { id: 'services', labelKey: 'nav.services', icon: 'server', group: 'workspace', component: ServicesPage, load: resolved(ServicesPage), badge: services.badge },
  { id: 'repos', labelKey: 'nav.repos', icon: 'folderGit', group: 'workspace', component: ReposPage, load: resolved(ReposPage), badge: repos.badge },
  { id: 'clients', labelKey: 'nav.clients', icon: 'plug', group: 'workspace', component: ClientsPage, load: resolved(ClientsPage), badge: clients.badge },
  { id: 'traces', labelKey: 'nav.traces', icon: 'gantt', group: 'observability', component: TracesPage, load: resolved(TracesPage), badge: traces.badge },
  { id: 'logs', labelKey: 'nav.logs', icon: 'activity', group: 'observability', component: LogsPage, load: resolved(LogsPage), badge: logs.badge },
  { id: 'playground', labelKey: 'nav.playground', icon: 'waypoints', group: 'observability', component: PlaygroundPage, load: resolved(PlaygroundPage), badge: playground.badge },
  { id: 'settings', labelKey: 'nav.settings', icon: 'settings', group: 'footer', component: SettingsPage, load: resolved(SettingsPage), badge: settings.badge },
]
