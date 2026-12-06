// TracePageState (traces/page.go). Module-level so the selection and cached page survive navigation.
import type { Event } from '$data/types'

class TracesState {
  query = $state('')
  clientIdx = $state(0)
  taskId = $state('')
  spanId = $state('')
  remoteByScenario = $state<Record<string, Event[]>>({})
  cursorByScenario = $state<Record<string, string>>({})
  loadedScenarios = $state<Record<string, boolean>>({})
}
export const tracesState = new TracesState()
