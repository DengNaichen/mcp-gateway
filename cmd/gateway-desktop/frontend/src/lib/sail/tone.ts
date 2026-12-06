// BadgeTone and ColorsForTone from internal/theme/theme.go, as CSS variables.
export type BadgeTone = 'neutral' | 'success' | 'warning' | 'danger' | 'info' | 'accent'

export interface ToneColors {
  bg: string
  border: string
  ink: string
}

export function colorsForTone(tone: BadgeTone): ToneColors {
  switch (tone) {
    case 'success':
    case 'warning':
    case 'danger':
    case 'info':
      return { bg: `var(--sail-${tone}-bg)`, border: `var(--sail-${tone}-border)`, ink: `var(--sail-${tone}-ink)` }
    case 'accent':
      return { bg: 'var(--sail-accent-soft)', border: 'var(--sail-accent-border)', ink: 'var(--sail-accent)' }
    default:
      return { bg: 'var(--sail-neutral-bg)', border: 'var(--sail-neutral-border)', ink: 'var(--sail-neutral-ink)' }
  }
}

export function toneStyle(tone: BadgeTone): string {
  const c = colorsForTone(tone)
  return `--tone-bg:${c.bg};--tone-border:${c.border};--tone-ink:${c.ink}`
}
