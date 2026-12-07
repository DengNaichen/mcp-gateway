import type { IconName } from '../core/icons.js'

export type NavBadge =
  | { kind: 'dot'; tone: 'danger' | 'warning'; title?: string }
  | { kind: 'count'; tone: 'danger' | 'warning'; count: number; title?: string }
  | { kind: 'shortcut'; text: string }
  | null

export interface NavItem {
  id: string
  label: string
  icon: IconName
  badge?: NavBadge
}
export interface NavGroup {
  label: string
  items: NavItem[]
}
