import assert from 'node:assert/strict'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { test } from 'node:test'
import { compileModule } from 'svelte/compiler'
import { flushSync } from 'svelte'
import ts from 'typescript'

async function compileSessionModule(extra = '') {
  const dir = await mkdtemp(fileURLToPath(new URL('./.session-test-', import.meta.url)))
  const source = await readFile(new URL('./src/data/session.svelte.ts', import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source + extra, {
    compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.ESNext },
  })
  const url = pathToFileURL(dir + '/session.mjs')
  await writeFile(url, compileModule(outputText, { generate: 'client' }).js.code)
  const mod = await import(url.href)
  return { mod, cleanup: () => rm(dir, { recursive: true, force: true }) }
}

test('bootstrap 304 preserves the rendered session and a later refresh applies a new snapshot', async () => {
  const originalBridge = globalThis.mygo
  const { mod, cleanup } = await compileSessionModule(`
export function observe(run) {
  return $effect.root(() => {
    $effect(() => run(session.boot, snapshotTime()))
  })
}
`)
  try {
    const initial = { registry: { tools: Array.from({ length: 655 }, (_, id) => ({ id })) } }
    const replacement = { registry: { tools: [] } }
    const tags = []
    const replies = [{ etag: '"first"' }, { boot: replacement, etag: '"second"' }, { etag: '"second"' }]
    globalThis.mygo = {
      async call(method, etag) {
        if (method === 'Gateway.Snapshot') return { boot: initial, etag: '"first"' }
        assert.equal(method, 'Gateway.Bootstrap')
        tags.push(etag)
        return replies.shift()
      },
    }
    const { load, refresh, session, observe } = mod
    await load()
    const draws = []
    const stop = observe((boot, time) => draws.push({ boot, time }))
    try {
      flushSync()
      assert.equal(draws.length, 1)
      const firstDraw = draws[0]
      await refresh()
      flushSync()
      assert.strictEqual(session.boot, initial)
      assert.deepEqual(draws, [firstDraw])

      // Two concurrent callers must carry the validator for the latest
      // applied snapshot, including when queued during a mutation refresh.
      await Promise.all([refresh(), refresh()])
      flushSync()
      assert.deepEqual(tags, ['"first"', '"first"', '"second"'])
      assert.strictEqual(session.boot, replacement)
      assert.equal(draws.length, 2)
    } finally {
      stop()
    }
  } finally {
    globalThis.mygo = originalBridge
    await cleanup()
  }
})

test('session call guards missing bridge, times out hung calls, and tracks syncState with backoff', async () => {
  const originalBridge = globalThis.mygo
  const { mod, cleanup } = await compileSessionModule()
  try {
    const { call, callWithTimeout, load, nextPollDelayMs, refresh, session, syncState } = mod

    globalThis.mygo = undefined
    assert.throws(() => call('Snapshot'), /Desktop bridge unavailable/)

    globalThis.mygo = {
      call() {
        return new Promise(() => {})
      },
    }
    await assert.rejects(() => callWithTimeout('Bootstrap', 20), /timed out after 20ms/)

    const initial = { registry: { tools: [{ id: 'github.list_issues' }] } }
    let failCount = 0
    globalThis.mygo = {
      async call(method) {
        if (method === 'Gateway.Snapshot') return { boot: initial, etag: '"v1"' }
        if (failCount > 0) {
          failCount -= 1
          throw new Error('connection refused')
        }
        return { etag: '"v1"' }
      },
    }

    await load()
    assert.equal(syncState.status, 'ok')
    assert.equal(syncState.consecutiveFailures, 0)
    assert.ok(syncState.lastSyncAt > 0)

    failCount = 3
    await assert.rejects(() => refresh(), /connection refused/)
    assert.equal(syncState.status, 'retrying')
    assert.equal(syncState.consecutiveFailures, 1)
    assert.equal(syncState.lastError, 'connection refused')
    assert.strictEqual(session.boot, initial)

    await assert.rejects(() => refresh(), /connection refused/)
    assert.equal(syncState.status, 'retrying')
    assert.equal(syncState.consecutiveFailures, 2)

    await assert.rejects(() => refresh(), /connection refused/)
    assert.equal(syncState.status, 'offline')
    assert.equal(syncState.consecutiveFailures, 3)
    assert.strictEqual(session.boot, initial)

    assert.equal(nextPollDelayMs(0), 4000)
    assert.equal(nextPollDelayMs(1), 8000)
    assert.equal(nextPollDelayMs(2), 16000)
    assert.equal(nextPollDelayMs(3), 30000)
    assert.equal(nextPollDelayMs(10), 30000)

    await refresh()
    assert.equal(syncState.status, 'ok')
    assert.equal(syncState.consecutiveFailures, 0)
    assert.equal(syncState.lastError, '')
    assert.strictEqual(session.boot, initial)
  } finally {
    globalThis.mygo = originalBridge
    await cleanup()
  }
})
