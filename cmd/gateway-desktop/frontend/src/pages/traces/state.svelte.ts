// TracePageState (traces/page.go). Module-level so the selection survives navigation.
class TracesState {
  query = $state('')
  clientIdx = $state(0)
  taskId = $state('')
  spanId = $state('')
}
export const tracesState = new TracesState()
