export type MatchedTool = {
  id: string; name: string; description: string; reason: string; readOnly: boolean; hasReadOnly: boolean
}
export type LogDetail = {
  model: string; summary: string; question: string; error: string
  eligible?: number; promptTokens?: number; outputTokens?: number
  servers: string[]; tools: MatchedTool[]; fields: string[]
  client: string; method: string; agentToolName: string
  detailJson: string; fullEventJson: string
}

export interface LogEntry {
  id: string
  title: string
  status: string
  kind: string
  verb: string
  durationMs: number
  time: string
}
