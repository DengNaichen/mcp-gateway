// overviewLocalState (overview.go): page-local UI state, module-level so it survives navigation like the Go page.
export type DrawerKind = 'log' | 'service' | 'tool'

class OverviewState {
  bannerDismissed = $state(false)
  recentTab = $state(0) // 0: 调用, 1: 发现, 2: 全部
  rightTab = $state(0) // 0: 服务, 1: 高频工具
  drawerOpen = $state(false)
  drawerType = $state<DrawerKind>('log')
  drawerId = $state('')
  bindingRepo = $state(false)

  openDrawer(kind: DrawerKind, id: string) {
    this.drawerType = kind
    this.drawerId = id
    this.drawerOpen = true
  }
}

export const ov = new OverviewState()
