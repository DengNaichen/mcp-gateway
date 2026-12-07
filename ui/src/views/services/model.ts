export interface ServiceRowModel {
  name: string
  enabled: boolean
  description?: string
  target: string
  showTarget: boolean
  counts: { total: number; enabled: number; writable: number }
  readiness: {
    kind: string
    missingVars: string[]
    supportsOAuth: boolean
    badgeTone: string
    badgeLabel: string
    rowSummary: string
  }
}

export interface SearchTool {
  id: string
  name: string
  description: string
  read_only: boolean
  enabled: boolean
}
