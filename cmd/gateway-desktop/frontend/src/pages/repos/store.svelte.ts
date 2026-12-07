// Local page state for the repository bindings page (repos.go reposPageState,
// ruleDraft, policyRulesState). High-frequency matrix and policy toggles apply
// optimistically with latest-wins serialization and rollback on failure.
import { toast } from '@mcp-gateway/ui/core/toast.svelte'
import { t } from '@mcp-gateway/ui/core/i18n'
import type { ScenarioId } from '$data/scenario.svelte'
import { repoActions, policies, scopes, type PolicyOverview, type PolicyRule, type Repository, type ScopeOverview, type ServiceGrant } from '$data/scopes'
import { buildView, serviceIDs } from '../services/detail/store.svelte'
import type { Server, Tool } from '$data/types'

type ScopeRule = NonNullable<ScopeOverview['rules']>[number]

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

const EMPTY_TOOLS: Tool[] = []

export class ReposStore {
  private readonly sc: ScenarioId
  scopes = $state<ScopeOverview>(undefined as never)
  policies = $state<PolicyOverview>(undefined as never)
  private services = $derived.by(() =>
    serviceIDs(this.sc).map((id) => buildView(this.sc, id)).filter((view) => view !== null),
  )
  allServers = $derived.by<Server[]>(() => this.services.map((view) => view.server))
  allTools = $derived.by<Tool[]>(() => this.services.flatMap((view) => view.tools))
  viewMode = $state(0)
  selectedKey = $state('*')
  columnsOpen = $state(false)
  deleteRepo = $state<{ id: string; name: string } | null>(null)
  hookOpen = $state(false)
  busy = $state(false)
  enforcing = $state(false)
  drafts = $state<Record<string, Draft>>({})
  private queue = Promise.resolve()
  private matrixSeq = 0
  private matrixInFlight = false
  private pendingMatrix: { matrix: ScopeOverview['matrix']; reorderRepos: boolean } | null = null
  private confirmedMatrix: { matrix: ScopeOverview['matrix']; repositories: Repository[] } | null = null
  private cellSeq = new Map<string, number>()
  private cellInFlight = new Set<string>()
  private pendingCells = new Map<string, ServiceGrant[]>()
  private confirmedRules = new Map<string, ScopeRule | null>()
  private policySeq = new Map<string, number>()
  private confirmedPolicyEnabled = new Map<string, boolean>()

  private change(work: () => Promise<void>) {
    const next = this.queue.then(work)
    this.queue = next.catch(error => { toast(String(error), 'danger') })
    return this.queue
  }

  constructor(sc: ScenarioId) {
    this.sc = sc
    this.scopes = clone(scopes(sc))
    this.policies = clone(policies(sc))
    for (const key of ['*', ...(this.scopes.repositories ?? []).map((r) => r.id)]) this.resetDraft(key)
  }

  // ----- derived views
  get repositories() { return this.scopes.repositories ?? [] }
  get observed() { return this.scopes.observed ?? [] }
  get rules() { return this.scopes.rules ?? [] }
  get hidden() { return this.scopes.matrix.hidden_service_ids ?? [] }
  realServers = $derived.by(() => this.allServers.filter((x) => !x.demo))
  enabledRealServers = $derived.by(() => this.allServers.filter((x) => x.enabled && !x.demo))
  private enabledToolsByServer = $derived.by(() => {
    const map = new Map<string, Tool[]>()
    for (const view of this.services) {
      map.set(view.server.id, view.tools.filter((x) => x.enabled))
    }
    return map
  })
  private ruleByKey = $derived.by(() => new Map(this.rules.map((r) => [r.repo_key, r])))
  private repoById = $derived.by(() => new Map(this.repositories.map((r) => [r.id, r])))
  private usageByServer = $derived.by(() => {
    const counts = new Map<string, number>()
    for (const r of this.rules) {
      const seen = new Set<string>()
      for (const g of r.grants ?? []) {
        if (seen.has(g.server_id)) continue
        seen.add(g.server_id)
        counts.set(g.server_id, (counts.get(g.server_id) ?? 0) + 1)
      }
    }
    return counts
  })

  /** orderedMatrixServers */
  orderedServers = $derived.by(() => {
    const byId = new Map(this.realServers.map((x) => [x.id, x]))
    const hiddenSet = new Set(this.hidden)
    const seen = new Set<string>()
    const all: Server[] = []
    for (const id of this.scopes.matrix.service_order ?? []) {
      const sv = byId.get(id)
      if (sv && !seen.has(id)) { seen.add(id); all.push(sv) }
    }
    for (const sv of this.realServers) if (!seen.has(sv.id)) { seen.add(sv.id); all.push(sv) }
    return { all, visible: all.filter((x) => !hiddenSet.has(x.id)) }
  })

  rule(key: string) { return this.ruleByKey.get(key) }
  /** ResolveEffectiveScopeRule: explicit repo rule, else global default. */
  effective(key: string): ServiceGrant[] {
    if (key !== '' && key !== '*') { const r = this.rule(key); if (r) return r.grants ?? [] }
    return this.rule('*')?.grants ?? []
  }
  usage(serverId: string) { return this.usageByServer.get(serverId) ?? 0 }
  toolsOf(serverId: string) { return this.enabledToolsByServer.get(serverId) ?? EMPTY_TOOLS }
  repoOf(key: string) { return this.repoById.get(key) }

  // ----- navigation
  select(key: string) { this.selectedKey = this.repoOf(key) ? key : '*'; this.viewMode = 1 }

  // ----- scope mode / repos
  setEnforce(v: boolean) {
    if (this.enforcing) return
    this.enforcing = true
    return this.change(async () => {
      await repoActions.mode(v)
      this.scopes.enforce = this.policies.enforce = v
      toast(t(v ? 'ops.repo-isolation-enabled' : 'ops.switched-to-compat-mode'))
    }).finally(() => { this.enforcing = false })
  }
  private async saveRepo(name: string, path: string, remote = '', commonDir = '') {
    const repo = await repoActions.save({ name, path, remote_hint: remote, git_common_dirs: commonDir ? [commonDir] : [] })
    this.scopes.repositories = [...this.repositories.filter(r => r.id !== repo.id), repo]
    this.resetDraft(repo.id)
    this.selectedKey = repo.id
    toast(t('ops.repo-bound-toast', repo.name))
  }
  pickAndBindLocalRepo() {
    if (this.busy) return
    this.busy = true
    return this.change(async () => {
      const path = await repoActions.pick()
      if (path) await this.saveRepo(baseName(path), path)
    }).finally(() => { this.busy = false })
  }
  bindObserved(i: number) {
    const obs = this.observed[i]
    if (this.busy || !obs) return
    this.busy = true
    return this.change(async () => {
      await this.saveRepo(obs.name.trim() || baseName(obs.root), obs.git_common_dir ? '' : obs.root, obs.remote_hint, obs.git_common_dir)
      this.scopes.observed = this.observed.filter(o => o.fingerprint !== obs.fingerprint)
    }).finally(() => { this.busy = false })
  }
  removeRepo(id: string, name: string) {
    return this.change(async () => {
      await repoActions.remove(id)
      this.scopes.repositories = this.repositories.filter(r => r.id !== id)
      this.scopes.rules = this.rules.filter(r => r.repo_key !== id)
      this.policies.rules = (this.policies.rules ?? []).filter(r => r.repo_key !== id)
      if (this.selectedKey === id) this.selectedKey = '*'
      delete this.drafts[id]
      this.deleteRepo = null
      toast(t('ops.repo-binding-removed-toast', name))
    })
  }

  private sortRepositoriesByOrder(order: string[] | null | undefined) {
    const index = new Map((order ?? []).map((id, i) => [id, i]))
    this.scopes.repositories = [...this.repositories].sort(
      (a, b) => (index.get(a.id) ?? Infinity) - (index.get(b.id) ?? Infinity),
    )
  }

  setMatrix(p: { repo_order?: string[]; service_order?: string[]; hidden?: string[] }) {
    if (!this.confirmedMatrix) {
      this.confirmedMatrix = {
        matrix: clone(this.scopes.matrix),
        repositories: clone(this.repositories),
      }
    }
    const nextMatrix = {
      ...this.scopes.matrix,
      repo_order: p.repo_order ?? this.scopes.matrix.repo_order,
      service_order: p.service_order ?? this.scopes.matrix.service_order,
      hidden_service_ids: p.hidden ?? this.scopes.matrix.hidden_service_ids,
    }
    this.scopes.matrix = nextMatrix
    if (p.repo_order) this.sortRepositoriesByOrder(p.repo_order)
    this.matrixSeq += 1
    this.pendingMatrix = {
      matrix: clone(nextMatrix),
      reorderRepos: Boolean(p.repo_order) || Boolean(this.pendingMatrix?.reorderRepos),
    }
    if (!this.matrixInFlight) return this.flushMatrix()
    return Promise.resolve()
  }

  private async flushMatrix() {
    this.matrixInFlight = true
    try {
      while (this.pendingMatrix !== null) {
        const target = this.pendingMatrix
        const targetSeq = this.matrixSeq
        this.pendingMatrix = null
        try {
          const saved = await repoActions.layout(target.matrix)
          this.confirmedMatrix = {
            matrix: clone(saved),
            repositories: target.reorderRepos
              ? [...this.repositories].sort((a, b) => {
                  const index = new Map((saved.repo_order ?? []).map((id, i) => [id, i]))
                  return (index.get(a.id) ?? Infinity) - (index.get(b.id) ?? Infinity)
                })
              : clone(this.repositories),
          }
          if (targetSeq === this.matrixSeq) {
            this.scopes.matrix = saved
            if (target.reorderRepos) this.sortRepositoriesByOrder(saved.repo_order)
            this.confirmedMatrix = null
          }
        } catch (error) {
          toast(String(error), 'danger')
          if (targetSeq === this.matrixSeq && this.confirmedMatrix) {
            this.scopes.matrix = clone(this.confirmedMatrix.matrix)
            this.scopes.repositories = clone(this.confirmedMatrix.repositories)
            this.confirmedMatrix = null
          }
        }
      }
    } finally {
      this.matrixInFlight = false
    }
  }

  // ----- grants
  private resetDraft(key: string) {
    this.drafts[key] = { grants: clone(this.rule(key)?.grants ?? []), dirty: false, saving: false, expanded: '' }
  }
  draft(key: string): Draft { return this.drafts[key] ?? (this.resetDraft(key), this.drafts[key]) }

  private applyRuleLocally(key: string, rule: ScopeRule | null) {
    const i = this.rules.findIndex((r) => r.repo_key === key)
    if (rule === null) {
      if (i >= 0) this.scopes.rules = this.rules.filter((r) => r.repo_key !== key)
    } else if (i >= 0) {
      this.scopes.rules = this.rules.map((r, idx) => (idx === i ? rule : r))
    } else {
      this.scopes.rules = [...this.rules, rule]
    }
    if (!this.drafts[key]?.dirty) this.resetDraft(key)
  }

  private async writeRule(key: string, grants: ServiceGrant[]) {
    const next = await repoActions.grant({ repo_key: key, grants: clone(grants), updated_at: new Date().toISOString() })
    this.applyRuleLocally(key, next)
  }

  /** ToggleRepoMatrixGrant: optimistic update with per-repo latest-wins commit & rollback. */
  toggleCell(key: string, serverId: string, on: boolean) {
    const d = this.draft(key)
    if (d.dirty) return
    if (!this.confirmedRules.has(key)) {
      const existing = this.rule(key)
      this.confirmedRules.set(key, existing ? clone(existing) : null)
    }
    const grants = clone(this.effective(key)).filter((g) => g.server_id !== serverId)
    if (on) grants.push({ server_id: serverId, access: 'ro', tool_ids: null })
    const seq = (this.cellSeq.get(key) ?? 0) + 1
    this.cellSeq.set(key, seq)
    this.applyRuleLocally(key, { repo_key: key, grants: clone(grants), updated_at: new Date().toISOString() })
    this.pendingCells.set(key, clone(grants))
    if (!this.cellInFlight.has(key)) return this.flushCell(key)
    return Promise.resolve()
  }

  private async flushCell(key: string) {
    this.cellInFlight.add(key)
    try {
      while (this.pendingCells.has(key)) {
        const targetGrants = this.pendingCells.get(key)!
        const targetSeq = this.cellSeq.get(key)!
        this.pendingCells.delete(key)
        try {
          const saved = await repoActions.grant({
            repo_key: key,
            grants: clone(targetGrants),
            updated_at: new Date().toISOString(),
          })
          this.confirmedRules.set(key, clone(saved))
          if (this.cellSeq.get(key) === targetSeq) {
            this.applyRuleLocally(key, saved)
            this.confirmedRules.delete(key)
          }
        } catch (error) {
          toast(String(error), 'danger')
          if (this.cellSeq.get(key) === targetSeq) {
            const fallback = this.confirmedRules.get(key) ?? null
            this.applyRuleLocally(key, fallback ? clone(fallback) : null)
            this.confirmedRules.delete(key)
          }
        }
      }
    } finally {
      this.cellInFlight.delete(key)
    }
  }

  saveDraft(key: string) {
    const d = this.draft(key)
    if (d.saving) return
    d.saving = true
    return this.change(async () => {
      await this.writeRule(key, d.grants)
      this.resetDraft(key)
      toast(t('ops.scope-rules-saved'))
    }).finally(() => { d.saving = false })
  }
  restoreInherit(key: string) {
    return this.change(async () => {
      await repoActions.inherit(key)
      this.scopes.rules = this.rules.filter(r => r.repo_key !== key)
      this.resetDraft(key)
      toast(t('ops.inherit-restored'))
    })
  }

  reset(key: string) { this.resetDraft(key) }

  // ----- policy
  async upsertPolicy(rule: PolicyRule) {
    const saved = await repoActions.policy(rule)
    this.policies.rules = [...(this.policies.rules ?? []).filter(r => r.id !== saved.id), saved]
  }
  async togglePolicy(rule: PolicyRule, enabled: boolean) {
    const id = rule.id
    if (!id) return this.upsertPolicy({ ...rule, enabled })
    if (!this.confirmedPolicyEnabled.has(id)) {
      this.confirmedPolicyEnabled.set(id, rule.enabled)
    }
    const seq = (this.policySeq.get(id) ?? 0) + 1
    this.policySeq.set(id, seq)
    this.policies.rules = (this.policies.rules ?? []).map((item) =>
      item.id === id ? { ...item, enabled } : item,
    )
    try {
      const saved = await repoActions.policy({ ...rule, enabled })
      this.confirmedPolicyEnabled.set(id, saved.enabled)
      if (this.policySeq.get(id) === seq) {
        this.policies.rules = (this.policies.rules ?? []).map((item) =>
          item.id === id ? saved : item,
        )
        this.confirmedPolicyEnabled.delete(id)
      }
    } catch (error) {
      if (this.policySeq.get(id) === seq) {
        const fallback = this.confirmedPolicyEnabled.get(id) ?? rule.enabled
        this.policies.rules = (this.policies.rules ?? []).map((item) =>
          item.id === id ? { ...item, enabled: fallback } : item,
        )
        this.confirmedPolicyEnabled.delete(id)
      }
      throw error
    }
  }
  deletePolicy(id: string) {
    return this.change(async () => {
      await repoActions.removePolicy(id)
      this.policies.rules = (this.policies.rules ?? []).filter(r => r.id !== id)
      toast(t('policy.rule-deleted'))
    })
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
