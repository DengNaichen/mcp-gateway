import assert from 'node:assert/strict'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { test } from 'node:test'
import { compileModule } from 'svelte/compiler'
import { flushSync } from 'svelte'
import ts from 'typescript'
import { approvalStrip } from './src/pages/overview/approvals.ts'

test('strip counts the whole queue and only subtracts decisions still pending in the preview', () => {
  const rows = Array.from({ length: 50 }, (_, id) => ({ id: String(id), status: 'pending' }))
  assert.equal(approvalStrip(rows, 51, {}).total, 51)
  const after = approvalStrip(rows, 51, { 0: {}, older: {} })
  assert.equal(after.total, 50)
  assert.equal(after.latest.id, '1')
  rows[0].status = 'denied'
  assert.equal(approvalStrip(rows, 50, { 0: {} }).total, 50)
})

test('visible approval deadline advances on an idle snapshot and releases its timer', async (t) => {
  const dir = await mkdtemp(fileURLToPath(new URL('./.deadline-test-', import.meta.url)))
  t.after(() => rm(dir, { recursive: true, force: true }))
  const source = await readFile(new URL('./src/pages/logs/deadline-clock.svelte.ts', import.meta.url), 'utf8')
  const fixture = source.replace("import { activityTime } from '$data/events'", 'const activityTime = () => Date.now()') + `
    export function watch(run) {
      let visible = $state(true)
      const stop = $effect.root(() => {
        const now = deadlineClock(() => visible)
        $effect(() => run(now()))
      })
      return { hide: () => { visible = false }, stop }
    }`
  const { outputText } = ts.transpileModule(fixture, { compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.ESNext } })
  const url = pathToFileURL(dir + '/clock.mjs')
  await writeFile(url, compileModule(outputText, { generate: 'client' }).js.code)
  const { watch } = await import(url.href)
  t.mock.timers.enable({ apis: ['setInterval', 'Date'], now: 1000 })
  const times = []
  const { hide, stop } = watch(time => times.push(time))
  t.after(stop)
  flushSync()
  t.mock.timers.tick(300_000)
  flushSync()
  assert.deepEqual(times, [1000, 301000])
  hide()
  flushSync()
  t.mock.timers.tick(1000)
  flushSync()
  assert.equal(times.length, 2)
})
