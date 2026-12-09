import { activityTime } from '$data/events'

export function deadlineClock(visible: () => boolean) {
  let now = $state(activityTime())
  $effect(() => {
    if (!visible()) return
    now = activityTime()
    const timer = setInterval(() => { now = activityTime() }, 1000)
    return () => clearInterval(timer)
  })
  return () => now
}
