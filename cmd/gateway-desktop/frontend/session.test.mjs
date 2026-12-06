import assert from 'node:assert/strict'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { test } from 'node:test'
import { compileModule } from 'svelte/compiler'
import { flushSync } from 'svelte'
import ts from 'typescript'

test('bootstrap 304 preserves the rendered session and a later refresh applies a new snapshot', async () => {
  const dir = await mkdtemp(fileURLToPath(new URL('./.session-test-', import.meta.url)))
  const originalBridge = globalThis.mygo
  try {
    const source = await readFile(new URL('./src/data/session.svelte.ts', import.meta.url), 'utf8')
    const { outputText } = ts.transpileModule(source + `
export function observe(run) {
  return $effect.root(() => {
    $effect(() => run(session.boot, snapshotTime()))
  })
}
`, { compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.ESNext } })
    const url = pathToFileURL(dir + '/session.mjs')
    await writeFile(url, compileModule(outputText, { generate: 'client' }).js.code)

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
    const { load, refresh, session, observe } = await import(url.href)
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
    await rm(dir, { recursive: true, force: true })
  }
})
