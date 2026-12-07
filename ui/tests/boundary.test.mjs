import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

test('the boundary rejects host imports, escaping assets and bridge or network access', () => {
  const root = mkdtempSync(join(tmpdir(), 'ui-boundary-'))
  try {
    for (const [file, source, expected] of [
      ['view.ts', "export type { Event } from '$data/types'", /forbidden module/],
      ['view.svelte', "<script lang='ts'>import { t } from '$locales/en'</script>", /forbidden module/],
      ['view.svelte', "<button onclick={() => import('../host.js')}>Open</button>", /escapes ui\/src/],
      ['view.css', "@import '../desktop.css'", /escapes ui\/src/],
      ['view.ts', "export const bridge = window.mygo", /host bridge/],
      ['view.ts', "export const load = () => fetch('/api')", /network/],
    ]) {
      const path = join(root, file)
      writeFileSync(path, source)
      const result = spawnSync(process.execPath, ['scripts/check-boundary.mjs', root], { encoding: 'utf8' })
      assert.equal(result.status, 1)
      assert.match(result.stderr, expected)
      rmSync(path)
    }
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
