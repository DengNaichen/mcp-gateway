// Port of settings/model.go helpers.

/** displayEndpoint: drop user info, query and fragment before a base URL is shown. */
export function displayEndpoint(raw: string): string {
  const s = raw.trim()
  try {
    const u = new URL(s)
    if (!u.host) return s
    const bare = s.split('#')[0].split('?')[0]
    const path = u.pathname === '/' && !bare.endsWith('/') ? '' : u.pathname
    return `${u.protocol}//${u.host}${path}`
  } catch {
    return s
  }
}

/** endpointLabel: host + path, no scheme. */
export function endpointLabel(raw: string): string {
  const shown = displayEndpoint(raw)
  try {
    const u = new URL(shown)
    if (!u.host) return shown
    return u.host + u.pathname.replace(/\/$/, '').replace(/^\/$/, '')
  } catch {
    return shown
  }
}

export const minTools = 1, maxTools = 12, minTimeout = 5, maxTimeout = 180
export const newProfileTools = 6, newProfileTimeout = 45
