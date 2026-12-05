// Local page state for the repository bindings page (repos.go reposPageState,
// ruleDraft, policyRulesState). Mutations mimic the daemon: save → refresh.
import { toast } from '$lib/toast.svelte'
import { t } from '$lib/i18n'
import type { ScenarioId } from '$lib/mock/scenario.svelte'
import { policies, scopes, type PolicyOverview, type PolicyRule, type Repository, type ScopeOverview, type ServiceGrant } from '$lib/mock/scopes'
import { buildView, serviceIDs } from '../services/detail/store.svelte'
import type { Server, Tool } from '$lib/mock/types'

export type Draft = { grants: ServiceGrant[]; dirty: boolean; saving: boolean; expanded: string }

const clone = <T,>(v: T): T => JSON.parse(JSON.stringify(v))

export function shortRemoteHint(remote: string): string {
  let r = remote.trim()
  if (r === '') return t('ops.local-repos')
  r = r.replace(/\.git$/, '')
  for (const p of ['https://', 'http://', 'ssh://', 'git://']) if (r.startsWith(p)) r = r.slice(p.length)
  const at = r.indexOf('@')
  if (at >= 0) r = r.slice(at + 1)
  const colon = r.indexOf(':')
  if (colon > 0 && !r.slice(0, colon).includes('/')) {
    const tail = r.slice(colon + 1)
    const isPort = tail.length > 0 && tail[0] >= '0' && tail[0] <= '9'
    if (!isPort) r = r.slice(0, colon) + '/' + tail
  }
  const parts = r.replace(/^\/+|\/+$/g, '').split('/')
  if (parts.length >= 3 && ['github.com', 'gitlab.com', 'bitbucket.org'].includes(parts[0])) return parts.slice(1).join('/')
  return r
}

export function primaryRepoPath(repo: Repository): string {
  for (const p of repo.root_paths ?? []) if (p.trim()) return p.trim()
  for (const p of repo.git_common_dirs ?? []) if (p.trim()) return p.endsWith('/.git') ? p.slice(0, -5) : p.trim()
  return ''
}

const baseName = (p: string) => p.replace(/\/+$/, '').split('/').pop() ?? p

export class ReposStore {
  scopes = $state<ScopeOverview>(undefined as never)
  policies = $state<PolicyOverview>(undefined as never)
  get allServers(): Server[] { return this.services.map((view) => view.server) }
  get allTools(): Tool[] { return this.services.flatMap((view) => view.tools) }
  private get services() {
    return serviceIDs(this.sc).map((id) => buildView(this.sc, id)).filter((view) => view !== null)
  }
  viewMode = $state(0)
  selectedKey = $state('*')
  columnsOpen = $state(false)
  deleteRepo = $state<{ id: string; name: string } | null>(null)
  hookOpen = $state(false)
  busy = $state(false)
  drafts = $state<Record<string, Draft>>({})
  private seq = 0

  constructor(private readonly sc: ScenarioId) {
    this.scopes = clone(scopes(sc))
    this.policies = clone(policies(sc))
    for (const key of ['*', ...(this.scopes.repositories ?? []).map((r) => r.id)]) this.resetDraft(key)
  }

  // ----- derived views
  get repositories() { return this.scopes.repositories ?? [] }
  get observed() { return this.scopes.observed ?? [] }
  get rules() { return this.scopes.rules ?? [] }
  get hidden() { return this.scopes.matrix.hidden_service_ids ?? [] }
  get realServers() { return this.allServers.filter((x) => !x.demo) }
  get enabledRealServers() { return this.allServers.filter((x) => x.enabled && !x.demo) }

  /** orderedMatrixServers */
  get orderedServers() {
    const byId = new Map(this.realServers.map((x) => [x.id, x]))
    const seen = new Set<string>()
    const all: Server[] = []
    for (const id of this.scopes.matrix.service_order ?? []) {
      const sv = byId.get(id)
      if (sv && !seen.has(id)) { seen.add(id); all.push(sv) }
    }
    for (const sv of this.realServers) if (!seen.has(sv.id)) { seen.add(sv.id); all.push(sv) }
    return { all, visible: all.filter((x) => !this.hidden.includes(x.id)) }
  }

  rule(key: string) { return this.rules.find((r) => r.repo_key === key) }
  /** ResolveEffectiveScopeRule: explicit repo rule, else global default. */
  effective(key: string): ServiceGrant[] {
    if (key !== '' && key !== '*') { const r = this.rule(key); if (r) return r.grants ?? [] }
    return this.rule('*')?.grants ?? []
  }
  usage(serverId: string) { return this.rules.filter((r) => (r.grants ?? []).some((g) => g.server_id === serverId)).length }
  toolsOf(serverId: string) { return this.allTools.filter((x) => x.enabled && x.server_id === serverId) }
  repoOf(key: string) { return this.repositories.find((r) => r.id === key) }

  // ----- navigation
  select(key: string) { this.selectedKey = this.repoOf(key) ? key : '*'; this.viewMode = 1 }

  // ----- scope mode / repos
  setEnforce(v: boolean) {
    this.scopes.enforce = v
    this.policies.enforce = v
    toast(t(v ? 'ops.repo-isolation-enabled' : 'ops.switched-to-compat-mode'))
  }

  addRepo(name: string, path: string, remote = '', commonDir = '') {
    const id = `repo_${(++this.seq).toString(16).padStart(2, '0')}${Math.abs(path.length * 2654435).toString(16).slice(0, 6)}`
    const repo: Repository = {
      id, name, remote_hint: remote, root_paths: path ? [path] : [], git_common_dirs: commonDir ? [commonDir] : [],
      created_at: new Date().toISOString(),
    }
    this.scopes.repositories = [...this.repositories, repo]
    this.resetDraft(id)
    this.selectedKey = id
    toast(t('ops.repo-bound-toast', name))
  }

  private nextLocal = 0
  pickAndBindLocalRepo() {
    if (this.busy) return
    const pool = ['side-project', 'infra-scripts', 'design-system', 'data-pipeline']
    const name = pool[this.nextLocal++ % pool.length] + (this.nextLocal > pool.length ? `-${this.nextLocal}` : '')
    this.busy = true
    setTimeout(() => { this.busy = false; this.addRepo(name, `/Users/nd/Developer/${name}`) }, 500)
  }

  bindObserved(i: number) {
    const obs = this.observed[i]
    if (!obs || this.busy) return
    const name = obs.name.trim() || baseName(obs.root)
    this.busy = true
    setTimeout(() => {
      this.busy = false
      this.scopes.observed = this.observed.filter((_, j) => j !== i)
      this.addRepo(name, obs.git_common_dir ? '' : obs.root, obs.remote_hint, obs.git_common_dir)
    }, 400)
  }

  removeRepo(id: string, name: string) {
    this.scopes.repositories = this.repositories.filter((r) => r.id !== id)
    this.scopes.rules = this.rules.filter((r) => r.repo_key !== id)
    this.policies.rules = (this.policies.rules ?? []).filter((r) => r.repo_key !== id)
    if (this.selectedKey === id) this.selectedKey = '*'
    delete this.drafts[id]
    toast(t('ops.repo-binding-removed-toast', name))
  }

  // ----- matrix layout
  setMatrix(p: { repo_order?: string[]; service_order?: string[]; hidden?: string[] }) {
    if (p.repo_order) {
      const m = new Map(this.repositories.map((r) => [r.id, r]))
      this.scopes.repositories = p.repo_order.flatMap((id) => (m.get(id) ? [m.get(id)!] : []))
      this.scopes.matrix.repo_order = p.repo_order
    }
    if (p.service_order) this.scopes.matrix.service_order = p.service_order
    if (p.hidden) this.scopes.matrix.hidden_service_ids = p.hidden
  }

  // ----- grants
  private resetDraft(key: string) {
    this.drafts[key] = { grants: clone(this.rule(key)?.grants ?? []), dirty: false, saving: false, expanded: '' }
  }
  draft(key: string): Draft { return this.drafts[key] ?? (this.resetDraft(key), this.drafts[key]) }

  private writeRule(key: string, grants: ServiceGrant[]) {
    const next = { repo_key: key, grants: clone(grants), updated_at: new Date().toISOString() }
    const i = this.rules.findIndex((r) => r.repo_key === key)
    if (i >= 0) this.rules[i] = next
    else this.rules.push(next)
  }

  /** ToggleRepoMatrixGrant: materialize inherited grants, then toggle one cell. */
  toggleCell(key: string, serverId: string, on: boolean) {
    const d = this.draft(key)
    if (d.saving || d.dirty) return
    const grants = clone(this.effective(key)).filter((g) => g.server_id !== serverId)
    if (on) grants.push({ server_id: serverId, access: 'ro', tool_ids: null })
    this.writeRule(key, grants)
    this.resetDraft(key)
  }

  saveDraft(key: string) {
    const d = this.draft(key)
    if (d.saving) return
    d.saving = true
    setTimeout(() => {
      this.writeRule(key, d.grants)
      d.saving = false
      d.dirty = false
      toast(t('ops.scope-rules-saved'))
    }, 300)
  }

  restoreInherit(key: string) {
    this.scopes.rules = this.rules.filter((r) => r.repo_key !== key)
    this.resetDraft(key)
    toast(t('ops.inherit-restored'))
  }

  reset(key: string) { this.resetDraft(key) }

  // ----- policy
  upsertPolicy(rule: PolicyRule) {
    const list = this.policies.rules ?? (this.policies.rules = [])
    const i = list.findIndex((r) => r.id === rule.id)
    if (i >= 0) list[i] = rule
    else list.push({ ...rule, id: `pol_${(0x1000 + ++this.seq).toString(16)}`, updated_at: new Date().toISOString() })
  }
  deletePolicy(id: string) {
    this.policies.rules = (this.policies.rules ?? []).filter((r) => r.id !== id)
    toast(t('policy.rule-deleted'))
  }
}

const repoSessions = new Map<ScenarioId, ReposStore>()

export function reposStore(sc: ScenarioId) {
  let store = repoSessions.get(sc)
  if (!store) {
    store = new ReposStore(sc)
    repoSessions.set(sc, store)
  }
  return store
}
