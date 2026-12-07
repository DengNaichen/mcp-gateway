import assert from 'node:assert/strict'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { test } from 'node:test'
import { compile, compileModule } from 'svelte/compiler'
import ts from 'typescript'

function deferred() {
  let resolve
  let reject
  const promise = new Promise((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

test('Toggle, Checkbox, and Segmented remain strictly controlled when onchange is passed', async () => {
  for (const [file, propName] of [
    ['../../../ui/src/sail/Toggle.svelte', 'checked'],
    ['../../../ui/src/sail/Checkbox.svelte', 'checked'],
    ['../../../ui/src/sail/Segmented.svelte', 'value'],
  ]) {
    const src = await readFile(new URL(file, import.meta.url), 'utf8')
    // Verify compiled cleanly and source guards local mutation behind `!onchange`.
    const compiled = compile(src, { generate: 'client' })
    assert.ok(compiled.js.code.length > 0, `${file} compiles`)
    assert.match(
      src,
      new RegExp(`if\\s*\\(onchange\\)\\s*onchange\\([^)]+\\)\\s*\\n\\s*else\\s+${propName}\\s*=`),
      `${file} must not mutate ${propName} locally when onchange is provided`,
    )
  }
})

test('service-detail optimistic overlay updates immediately, coalesces refresh, and handles seq rollback', async () => {
  const dir = await mkdtemp(fileURLToPath(new URL('./.opt-detail-', import.meta.url)))
  try {
    const raw = await readFile(new URL('./src/data/service-detail.svelte.ts', import.meta.url), 'utf8')
    const rewritten = raw
      .replace("import type { View } from '$pages/services/detail/view'", 'type View = any')
      .replace(
        "import { presentReadiness } from '$pages/services/detail/model'",
        'const presentReadiness = (row: any, source: any) => ({ kind: source.status, enabled: row.enabled })',
      )
      .replace("import { route } from '@mcp-gateway/ui/core/router.svelte'", "const route = { param: () => '' }")
      .replace(
        "import type { Bootstrap, Server, ServiceReadiness, Tool, Schemas, ConnectionCheck } from './types'",
        'type Bootstrap = any; type Server = any; type ServiceReadiness = any; type Tool = any; type Schemas = any; type ConnectionCheck = any',
      )
      .replace(
        "import { servers, server, tools, readiness, checks } from './services'",
        `const servers = () => session.boot.registry.servers
const server = (_: string, id: string) => session.boot.registry.servers.find((s: any) => s.id === id)
const tools = (_: string, id: string) => session.boot.registry.tools.filter((t: any) => t.server_id === id)
const readiness = () => session.boot.setup.source_readiness ?? {}
const checks = () => session.boot.setup.source_checks ?? {}`,
      )
      .replace(
        "import { call, refresh, session } from './session.svelte'",
        'const call = (...a: unknown[]) => (globalThis as any).__call(...a); const refresh = () => (globalThis as any).__refresh(); const session = (globalThis as any).__session',
      )

    const { outputText } = ts.transpileModule(rewritten, {
      compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.ESNext },
    })
    const url = pathToFileURL(dir + '/service-detail.mjs')
    await writeFile(url, compileModule(outputText, { generate: 'client' }).js.code)

    const makeBoot = (t1Enabled, t2Enabled, srvEnabled = true) => ({
      credentials_persistent: true,
      registry: {
        servers: [{ id: 'gh', name: 'GitHub', enabled: srvEnabled, demo: false, oauth: false }],
        tools: [
          { id: 'gh.list', server_id: 'gh', name: 'list', enabled: t1Enabled, read_only: true },
          { id: 'gh.create', server_id: 'gh', name: 'create', enabled: t2Enabled, read_only: false },
        ],
      },
      setup: {
        source_readiness: {
          gh: {
            status: srvEnabled ? 'ready' : 'disabled',
            action: 'none',
            missing_vars: null,
            tool_count: 2,
            enabled_tools: Number(t1Enabled) + Number(t2Enabled),
            credentials: { credentials: null, persistent: true, oauth: null, oauth_upgrade: null },
            invoke_failure: null,
          },
        },
        source_checks: { gh: { status: 'ok', message: 'ok' } },
      },
    })

    globalThis.__session = { boot: makeBoot(false, false, true) }
    let refreshCount = 0
    const pendingCalls = []
    globalThis.__call = (method, ...args) => {
      const d = deferred()
      pendingCalls.push({ method, args, d })
      return d.promise
    }
    globalThis.__refresh = async () => {
      refreshCount += 1
    }

    const { actions, buildView, flushOptimisticRefresh } = await import(url.href)

    // 1. Rapid toggle on same tool: stale failure must NOT clobber newer optimistic state.
    const v0 = buildView('desktop', 'gh')
    const p1 = actions.patchTool(v0, 'gh.list', { enabled: true })
    assert.equal(buildView('desktop', 'gh').tools[0].enabled, true, 'immediate optimistic enable')

    const p2 = actions.patchTool(buildView('desktop', 'gh'), 'gh.list', { enabled: false })
    assert.equal(buildView('desktop', 'gh').tools[0].enabled, false, 'immediate second click')

    // Reject first (stale) call; second call succeeds.
    pendingCalls[0].d.reject(new Error('transient'))
    await assert.rejects(() => p1, /transient/)
    assert.equal(buildView('desktop', 'gh').tools[0].enabled, false, 'stale rejection must not roll back newer state')

    pendingCalls[1].d.resolve()
    await p2
    // Coalesced refresh runs once.
    await new Promise((r) => setTimeout(r, 90))
    assert.equal(refreshCount, 1, 'rapid optimistic calls coalesce into a single refresh')

    // 2. Latest-seq failure rolls back cleanly.
    const p3 = actions.patchTool(buildView('desktop', 'gh'), 'gh.create', { enabled: true })
    assert.equal(buildView('desktop', 'gh').tools[1].enabled, true)
    pendingCalls[2].d.reject(new Error('denied'))
    await assert.rejects(() => p3, /denied/)
    assert.equal(buildView('desktop', 'gh').tools[1].enabled, false, 'latest failure rolls back')

    // 3. Batch whitelist optimistic update + rollback on failure.
    const pBatch = actions.setWhitelist(buildView('desktop', 'gh'), ['gh.list', 'gh.create'])
    assert.deepEqual(
      buildView('desktop', 'gh').tools.map((t) => t.enabled),
      [true, true],
    )
    pendingCalls[3].d.reject(new Error('batch failed'))
    await assert.rejects(() => pBatch, /batch failed/)
    assert.deepEqual(
      buildView('desktop', 'gh').tools.map((t) => t.enabled),
      [false, false],
    )

    // 4. Server enable/disable optimistic update + rollback on failure.
    const pSrv = actions.setServerEnabled(buildView('desktop', 'gh'), false)
    assert.equal(buildView('desktop', 'gh').server.enabled, false)
    assert.equal(buildView('desktop', 'gh').source.status, 'disabled')
    pendingCalls[4].d.reject(new Error('disable failed'))
    await assert.rejects(() => pSrv, /disable failed/)
    assert.equal(buildView('desktop', 'gh').server.enabled, true)
    await flushOptimisticRefresh()
  } finally {
    delete globalThis.__session
    delete globalThis.__call
    delete globalThis.__refresh
    await rm(dir, { recursive: true, force: true })
  }
})

test('ReposStore performs latest-wins optimistic matrix/cell/policy updates and keeps setEnforce pessimistic', async () => {
  const dir = await mkdtemp(fileURLToPath(new URL('./.opt-repos-', import.meta.url)))
  try {
    const raw = await readFile(new URL('./src/pages/repos/store.svelte.ts', import.meta.url), 'utf8')
    const rewritten = raw
      .replace("import { toast } from '@mcp-gateway/ui/core/toast.svelte'", 'const toast = (m: string, tone?: string) => (globalThis as any).__toasts.push({ m, tone })')
      .replace("import { t } from '@mcp-gateway/ui/core/i18n'", 'const t = (k: string) => k')
      .replace("import type { ScenarioId } from '$data/scenario.svelte'", 'type ScenarioId = string')
      .replace(
        "import { repoActions, policies, scopes, type PolicyOverview, type PolicyRule, type Repository, type ScopeOverview, type ServiceGrant } from '$data/scopes'",
        `type PolicyOverview = any; type PolicyRule = any; type Repository = any; type ScopeOverview = any; type ServiceGrant = any
const repoActions = (globalThis as any).__repoActions
const scopes = () => (globalThis as any).__scopes
const policies = () => (globalThis as any).__policies`,
      )
      .replace(
        "import { buildView, serviceIDs } from '../services/detail/store.svelte'",
        'const serviceIDs = () => ["gh", "lin"]; const buildView = (_: string, id: string) => ({ server: { id, name: id, enabled: true, demo: false }, tools: [] })',
      )
      .replace("import type { Server, Tool } from '$data/types'", 'type Server = any; type Tool = any')

    const { outputText } = ts.transpileModule(rewritten, {
      compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.ESNext },
    })
    const url = pathToFileURL(dir + '/repos-store.mjs')
    await writeFile(url, compileModule(outputText, { generate: 'client' }).js.code)

    globalThis.__toasts = []
    globalThis.__scopes = {
      enforce: false,
      repositories: [
        { id: 'r1', name: 'Repo 1', remote_hint: '' },
        { id: 'r2', name: 'Repo 2', remote_hint: '' },
      ],
      observed: [],
      rules: [{ repo_key: '*', grants: [] }],
      matrix: { repo_order: ['r1', 'r2'], service_order: ['gh', 'lin'], hidden_service_ids: [] },
    }
    globalThis.__policies = {
      enforce: false,
      rules: [{ id: 'pol1', effect: 'deny', enabled: true, repo_key: '*', service_id: 'gh', access: '*' }],
    }

    const grantCalls = []
    let failMode = true
    let failPolicy = true
    let failLayout = true
    globalThis.__repoActions = {
      mode: async () => {
        if (failMode) throw new Error('mode failed')
      },
      grant: (rule) => {
        const d = deferred()
        grantCalls.push({ rule, d })
        return d.promise
      },
      layout: async (m) => {
        if (failLayout) throw new Error('layout failed')
        return m
      },
      policy: async (r) => {
        if (failPolicy) throw new Error('policy failed')
        return r
      },
    }

    const { ReposStore } = await import(url.href)
    const store = new ReposStore('desktop')

    // 1. setEnforce is strictly pessimistic: failure never flips scopes.enforce.
    await store.setEnforce(true)
    assert.equal(store.scopes.enforce, false, 'failed setEnforce must keep enforce=false')
    assert.equal(store.enforcing, false)

    // 2. Rapid matrix cell toggles on r1: immediate UI update + latest-wins coalescing + rollback on failure.
    const c1 = store.toggleCell('r1', 'gh', true)
    assert.deepEqual(store.effective('r1').map((g) => g.server_id), ['gh'])
    // Second click while first is still in flight — NOT blocked by d.saving!
    store.toggleCell('r1', 'lin', true)
    store.toggleCell('r1', 'gh', false)
    assert.deepEqual(store.effective('r1').map((g) => g.server_id), ['lin'])
    assert.equal(grantCalls.length, 1, 'only one in-flight grant per repo_key')

    // Resolve first call -> latest pending snapshot (only 'lin') is dispatched next.
    grantCalls[0].d.resolve(grantCalls[0].rule)
    await new Promise((r) => setTimeout(r, 10))
    assert.equal(grantCalls.length, 2, 'latest-wins dispatches collapsed final state')
    assert.deepEqual(grantCalls[1].rule.grants.map((g) => g.server_id), ['lin'])

    // Reject final commit -> rolls back to last confirmed rule (['gh']).
    grantCalls[1].d.reject(new Error('save grant failed'))
    await c1
    assert.deepEqual(store.effective('r1').map((g) => g.server_id), ['gh'])

    // 3. Matrix layout failure rolls back order.
    await store.setMatrix({ repo_order: ['r2', 'r1'] })
    assert.deepEqual(store.repositories.map((r) => r.id), ['r1', 'r2'], 'failed layout rolls back repo order')

    // 4. Policy optimistic toggle rolls back on failure.
    await assert.rejects(() => store.togglePolicy(store.policies.rules[0], false), /policy failed/)
    assert.equal(store.policies.rules[0].enabled, true, 'failed policy toggle rolls back')
  } finally {
    delete globalThis.__toasts
    delete globalThis.__scopes
    delete globalThis.__policies
    delete globalThis.__repoActions
    await rm(dir, { recursive: true, force: true })
  }
})
