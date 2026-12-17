import assert from 'node:assert/strict'
import { test } from 'node:test'
import { hasShortcutModifier, shortcutLabel } from '../src/shell/shortcuts.ts'

test('Go host platform selects the label and matching modifier', () => {
  for (const [platform, prefix] of [['windows/amd64', 'Ctrl+'], ['linux/arm64', 'Ctrl+'], ['darwin/arm64', '⌘']]) {
    for (const key of ['K', '[', ']', ',', 'Enter']) {
      assert.equal(shortcutLabel(platform, key), `${prefix}${prefix === '⌘' && key === 'Enter' ? '+' : ''}${key}`)
    }
    const mac = prefix === '⌘'
    assert.ok(hasShortcutModifier(platform, { metaKey: mac, ctrlKey: !mac, altKey: false }))
    assert.ok(!hasShortcutModifier(platform, { metaKey: !mac, ctrlKey: mac, altKey: false }))
    assert.ok(!hasShortcutModifier(platform, { metaKey: mac, ctrlKey: !mac, altKey: true }))
  }
})
