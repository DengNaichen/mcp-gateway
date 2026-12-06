// matrix_*.go reorderIDs / shiftID.
export function reorderIDs(order: string[], fromID: string, toID: string): string[] | null {
  if (!fromID || !toID || fromID === toID) return null
  const from = order.indexOf(fromID)
  const to = order.indexOf(toID)
  if (from < 0 || to < 0) return null
  const next = [...order]
  const [item] = next.splice(from, 1)
  next.splice(to, 0, item)
  return next
}

export function shiftID(order: string[], id: string, delta: number): string[] | null {
  const idx = order.indexOf(id)
  const target = idx + delta
  if (idx < 0 || target < 0 || target >= order.length || delta === 0) return null
  const next = [...order]
  ;[next[idx], next[target]] = [next[target], next[idx]]
  return next
}
