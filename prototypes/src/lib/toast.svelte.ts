// Port of mygo ui.Context.Toast / Core.Notify: a toast shows for 4s, a message
// already showing shows anew (same ID = text), three at most (the newest).
export type ToastTone = 'default' | 'danger'
export type ToastItem = { key: number; text: string; tone: ToastTone }

const TOAST_MS = 4000
const TOAST_LIMIT = 3

export const toasts = $state<ToastItem[]>([])
const timers = new Map<string, ReturnType<typeof setTimeout>>()
let seq = 0

export function toast(text: string, tone: ToastTone = 'default') {
  if (!text) return
  const i = toasts.findIndex((x) => x.text === text)
  if (i >= 0) toasts.splice(i, 1)
  toasts.push({ key: ++seq, text, tone })
  clearTimeout(timers.get(text))
  timers.set(text, setTimeout(() => {
    timers.delete(text)
    const j = toasts.findIndex((x) => x.text === text)
    if (j >= 0) toasts.splice(j, 1)
  }, TOAST_MS))
}
