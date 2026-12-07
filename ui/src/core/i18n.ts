import { fromStore, writable } from 'svelte/store'
import { SvelteMap } from 'svelte/reactivity'
import { baseMessages } from './messages.js'

const locale = fromStore(writable('zh-CN'))
const overrides = new SvelteMap<string, Record<string, string>>()

export function setLocale(language: string) {
  locale.current = language
}

export function registerMessages(language: string, messages: Record<string, string>) {
  overrides.set(language, { ...overrides.get(language), ...messages })
}

function lookup(language: string, key: string): string | undefined {
  const host = overrides.get(language)
  const base = Object.prototype.hasOwnProperty.call(baseMessages, language) && baseMessages[language]
  if (host && Object.prototype.hasOwnProperty.call(host, key)) return host[key]
  if (base && Object.prototype.hasOwnProperty.call(base, key)) return base[key]
}

function message(key: string) {
  return lookup(locale.current, key) ?? lookup('zh-CN', key)
}

export function hasKey(key: string): boolean {
  return message(key) !== undefined
}

export function t(key: string, ...args: unknown[]): string {
  const tmpl = message(key)
  if (tmpl === undefined) return key
  let i = 0
  return tmpl.replace(/%(\.\d+)?[sdvwfq%]/g, (verb) => {
    if (verb === '%%') return '%'
    const v = args[i++]
    if (verb.endsWith('q')) return `"${String(v)}"`
    if (verb.endsWith('f') && typeof v === 'number') {
      const digits = verb.match(/\.(\d+)/)?.[1]
      return digits ? v.toFixed(Number(digits)) : String(v)
    }
    return String(v)
  })
}
