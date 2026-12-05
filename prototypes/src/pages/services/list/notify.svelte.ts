// Stand-in for the desktop's u.Notify toast.
export const toast = $state({ text: '', seq: 0 })
let timer: ReturnType<typeof setTimeout> | undefined

export function notify(text: string) {
  toast.text = text
  toast.seq++
  clearTimeout(timer)
  timer = setTimeout(() => (toast.text = ''), 3200)
}
