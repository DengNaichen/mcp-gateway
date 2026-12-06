// t() reads the desktop's Go i18n catalogs, so
// prototype copy matches the shipped app. Keys and printf verbs (%s, %d, %v)
// behave like i18n.T in Go; a missing key renders as the raw key.
import { route } from './router.svelte'

const modules = import.meta.glob<Record<string, string>>('$locales/{zh-CN,en}/*.json', {
  eager: true,
  import: 'default',
})

const catalogs: Record<string, Record<string, string>> = { 'zh-CN': {}, en: {} }
for (const [path, messages] of Object.entries(modules)) {
  const locale = path.includes('/en/') ? 'en' : 'zh-CN'
  Object.assign(catalogs[locale], messages)
}

function catalog() {
  return route.param('lang') === 'en' ? catalogs.en : catalogs['zh-CN']
}

export function t(key: string, ...args: unknown[]): string {
  const tmpl = catalog()[key] ?? catalogs['zh-CN'][key]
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

export function hasKey(key: string): boolean {
  return key in catalog() || key in catalogs['zh-CN']
}
