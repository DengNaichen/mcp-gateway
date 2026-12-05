// Brand marks bundled with the desktop (theme/assets/clients/*.svg), inlined so
// currentColor follows --sail-ink-strong like the Go ui.Image(...).TextColor.
const files = import.meta.glob('../../../../cmd/gateway-desktop/internal/theme/assets/clients/*.svg', {
  eager: true,
  query: '?raw',
  import: 'default',
}) as Record<string, string>

export function clientIcon(id: string): string | undefined {
  const hit = Object.entries(files).find(([p]) => p.endsWith(`/${id}.svg`))
  return hit?.[1]
}

// theme.ClientPathArrow
export const pathArrow =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M7 17 17 7M7 7h10v10"/></svg>'
