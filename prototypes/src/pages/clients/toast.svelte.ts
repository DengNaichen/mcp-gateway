// Page-local toast queue (Go: Core.Notify -> c.Toast). Shared shell has no toast host yet.
export const toasts = $state<{ id: number; text: string }[]>([])
let seq = 0

export function notify(text: string) {
  const id = ++seq
  toasts.push({ id, text })
  setTimeout(() => {
    const i = toasts.findIndex((x) => x.id === id)
    if (i >= 0) toasts.splice(i, 1)
  }, 2600)
}
