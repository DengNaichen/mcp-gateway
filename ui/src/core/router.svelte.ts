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
  historyIndex = $state(0)
  historyMax = $state(0)

  persistParams: 'all' | readonly string[] = 'all'

  constructor() {
    if (typeof window === 'undefined') return
    const sync = () => {
      Object.assign(this, parse())
      const state = history.state as { gwIdx?: number } | null
      if (state && typeof state.gwIdx === 'number') {
        this.historyIndex = state.gwIdx
        if (state.gwIdx > this.historyMax) this.historyMax = state.gwIdx
      }
    }
    const initial = history.state as { gwIdx?: number } | null
    if (!initial || typeof initial.gwIdx !== 'number') {
      history.replaceState({ ...initial, gwIdx: 0 }, '', location.hash || '#/')
      this.historyIndex = 0
      this.historyMax = 0
    } else {
      this.historyIndex = initial.gwIdx
      this.historyMax = initial.gwIdx
    }
    sync()
    addEventListener('hashchange', sync)
    addEventListener('popstate', sync)
  }

  get canBack(): boolean {
    return this.historyIndex > 0
  }

  get canForward(): boolean {
    return this.historyIndex < this.historyMax
  }

  back() {
    if (this.canBack) history.back()
  }

  forward() {
    if (this.canForward) history.forward()
  }

  /** Navigate to a path, keeping the current query (theme, scenario …). */
  go(path: string) {
    const params = new URLSearchParams(this.query)
    if (this.persistParams !== 'all') {
      for (const key of new Set(params.keys())) {
        if (!this.persistParams.includes(key)) params.delete(key)
      }
    }
    const q = params.toString()
    const hash = '#' + path + (q ? `?${q}` : '')
    if (location.hash !== hash) {
      const next = this.historyIndex + 1
      history.pushState({ gwIdx: next }, '', hash)
      this.historyIndex = next
      this.historyMax = next
    }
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
    history.replaceState({ gwIdx: this.historyIndex }, '', `#/${this.segments.join('/')}${s ? `?${s}` : ''}`)
    this.query = q
  }
}

export const route = new Route()
