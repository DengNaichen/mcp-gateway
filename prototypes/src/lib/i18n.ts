// t() reads the desktop's Go i18n catalog (internal/i18n/locales/zh-CN), so
// prototype copy matches the shipped app. Keys and printf verbs (%s, %d, %v)
// behave like i18n.T in Go; a missing key renders as the raw key.
const modules = import.meta.glob<Record<string, string>>('$locales/zh-CN/*.json', {
  eager: true,
  import: 'default',
})

const catalog: Record<string, string> = Object.assign({}, ...Object.values(modules))

export function t(key: string, ...args: unknown[]): string {
  const tmpl = catalog[key]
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
  return key in catalog
}
