export type MatchedTool = {
  id: string; name: string; description: string; reason: string; readOnly: boolean; hasReadOnly: boolean
}
// A host can supply already formatted JSON or defer serialization until a user reads it.
export type LogJson = string | (() => string)

export type LogDetail = {
  model: string; summary: string; question: string; error: string
  eligible?: number; promptTokens?: number; outputTokens?: number
  servers: string[]; tools: MatchedTool[]; fields: string[]
  client: string; method: string; agentToolName: string
  detailJson?: LogJson
  fullEventJson?: LogJson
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
