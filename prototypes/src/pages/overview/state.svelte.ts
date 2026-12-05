// overviewLocalState (overview.go): page-local UI state, module-level so it survives navigation like the Go page.
export type DrawerKind = 'log' | 'service' | 'tool'

class OverviewState {
  bannerDismissed = $state(false)
  rightTab = $state(0) // 0: 服务, 1: 高频工具
  hoveredPulseIdx = $state(-1)
  drawerOpen = $state(false)
  drawerType = $state<DrawerKind>('log')
  drawerId = $state('')
  bindingRepo = $state(false)
  /** Repo keys (root) bound from the log drawer in this session. */
  bound = $state<string[]>([])
  toast = $state('')
  private timer: ReturnType<typeof setTimeout> | undefined

  openDrawer(kind: DrawerKind, id: string) {
    this.drawerType = kind
    this.drawerId = id
    this.drawerOpen = true
  }

  notify(text: string) {
    this.toast = text
    clearTimeout(this.timer)
    this.timer = setTimeout(() => (this.toast = ''), 3200)
  }
}

export const ov = new OverviewState()
