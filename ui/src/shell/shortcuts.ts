export function isMacOS(platform: string): boolean {
  return platform.split('/')[0] === 'darwin'
}

export function shortcutLabel(platform: string, key: string): string {
  return isMacOS(platform) ? `⌘${key.length === 1 ? '' : '+'}${key}` : `Ctrl+${key}`
}

export function hasShortcutModifier(platform: string, event: Pick<KeyboardEvent, 'metaKey' | 'ctrlKey' | 'altKey'>): boolean {
  return !event.altKey && (isMacOS(platform) ? event.metaKey && !event.ctrlKey : event.ctrlKey && !event.metaKey)
}
