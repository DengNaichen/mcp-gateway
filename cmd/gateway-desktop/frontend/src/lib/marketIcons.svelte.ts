// Shared reactive cache for market & service brand icons.
// Uses bundled PNGs (github, linear) immediately when available and lazily fetches
// other icons through the desktop MarketIcon RPC (backed by /api/market/icon disk cache).
import { SvelteMap } from 'svelte/reactivity'
import { marketIcon } from '$data/market'

const bundledPngs = import.meta.glob('../assets/services/*.png', {
  eager: true,
  import: 'default',
}) as Record<string, string>

const bundledById = new Map<string, string>()
for (const [path, url] of Object.entries(bundledPngs)) {
  const match = path.match(/\/([^/]+)\.png$/)
  if (match) bundledById.set(match[1], url)
}

// null means fetched and unavailable (404 / empty / error); never re-requested in-session.
const fetched = new SvelteMap<string, string | null>()
const inflight = new Set<string>()

function cacheKey(id: string, iconUrl: string): string {
  return iconUrl ? `${id}\0${iconUrl}` : id
}

export function isSvgIconUrl(url: string): boolean {
  return url.startsWith('data:image/svg+xml') || url.toLowerCase().endsWith('.svg')
}

export function getMarketIcon(id: string, iconUrl = ''): string | undefined {
  if (!id && !iconUrl) return undefined
  const key = cacheKey(id, iconUrl)
  const hit = fetched.get(key)
  if (typeof hit === 'string') return hit
  if (id) {
    const byId = fetched.get(id)
    if (typeof byId === 'string') return byId
    const bundled = bundledById.get(id)
    if (bundled) return bundled
  }
  return undefined
}

export function loadMarketIcon(id: string, iconUrl = ''): void {
  if (!id && !iconUrl) return
  if (id && bundledById.has(id) && !iconUrl) return
  const key = cacheKey(id, iconUrl)
  if (fetched.has(key) || inflight.has(key)) return
  inflight.add(key)
  void marketIcon(id, iconUrl)
    .then((url) => {
      fetched.set(key, url || null)
      if (url && id && iconUrl && !fetched.has(id)) {
        fetched.set(id, url)
      }
    })
    .catch(() => {
      fetched.set(key, null)
    })
    .finally(() => {
      inflight.delete(key)
    })
}
