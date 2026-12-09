export type OverviewMetrics = {
  sampleSize: number
  discoverCount: number
  invokeCount: number
  schemaCount: number
  pendingCount: number
  agentCount: number
  noMatchCount: number
  needsContextCount: number
  errorCount: number
  successRatePct: number | null
  avgEligible: number | null
  avgSelectedOnHit: number | null
  compressionPct: number | null
}

export interface ServiceCounts {
  enabledRealToolCount: number
  realToolCount: number
  errServerCount: number
  pendingServerCount: number
  readyServerCount: number
}

export interface PulseBucket {
  start: string
  end: string
  total: number
  success: number
  pending: number
  no_match: number
  needs_context: number
  error: number
}
