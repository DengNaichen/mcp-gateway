// Port of mygo ui.Context.Toast / Core.Notify: a toast shows for 4s, a message
// already showing shows anew (same ID = text), three at most (the newest).
export type ToastTone = 'default' | 'danger'
type ToastAction = { label: string; run: () => void }
export type ToastItem = { key: number; text: string; tone: ToastTone; action?: ToastAction }

const TOAST_MS = 4000
const TOAST_LIMIT = 3

export const toasts = $state<ToastItem[]>([])
const timers = new Map<string, ReturnType<typeof setTimeout>>()
let seq = 0

export function toast(text: string, tone: ToastTone = 'default', action?: ToastAction) {
  if (!text) return
  const i = toasts.findIndex((x) => x.text === text)
  if (i >= 0) toasts.splice(i, 1)
  toasts.push({ key: ++seq, text, tone, action })
  clearTimeout(timers.get(text))
  timers.set(text, setTimeout(() => {
    timers.delete(text)
    const j = toasts.findIndex((x) => x.text === text)
    if (j >= 0) toasts.splice(j, 1)
  }, TOAST_MS))
}

export function runToastAction(item: ToastItem) {
  const index = toasts.findIndex((toast) => toast.key === item.key)
  if (index === -1) return
  toasts.splice(index, 1)
  clearTimeout(timers.get(item.text))
  timers.delete(item.text)
  item.action?.run()
}
