// Hash router: #/<path>?<query>. Path segments pick the page; the query holds
// prototype controls (theme, scenario, variant, layout) so any view is a
// shareable link.
function parse() {
  const raw = location.hash.replace(/^#/, '') || '/'
  const [path, query = ''] = raw.split('?')
  return { segments: path.split('/').filter(Boolean), query: new URLSearchParams(query) }
}

class Route {
  segments = $state<string[]>([])
  query = $state(new URLSearchParams())

  constructor() {
    const sync = () => Object.assign(this, parse())
    sync()
    addEventListener('hashchange', sync)
    addEventListener('popstate', sync)
  }

  /** Navigate to a path, keeping the current query (theme, scenario …). */
  go(path: string) {
    const q = this.query.toString()
    const hash = '#' + path + (q ? `?${q}` : '')
    if (location.hash !== hash) history.pushState(null, '', hash)
    Object.assign(this, parse())
  }

  param(key: string, fallback = ''): string {
    return this.query.get(key) ?? fallback
  }

  setParam(key: string, value: string | null) {
    const q = new URLSearchParams(this.query)
    if (value === null || value === '') q.delete(key)
    else q.set(key, value)
    const s = q.toString()
    history.replaceState(null, '', `#/${this.segments.join('/')}${s ? `?${s}` : ''}`)
    this.query = q
  }
}

export const route = new Route()
