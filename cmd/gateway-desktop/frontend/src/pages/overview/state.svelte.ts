// overviewLocalState (overview.go): page-local UI state, module-level so it survives navigation like the Go page.
export type DrawerKind = 'service' | 'tool' | 'history'

class OverviewState {
  bannerDismissed = $state(false)
  drawerOpen = $state(false)
  drawerType = $state<DrawerKind>('service')
  drawerId = $state('')

  openDrawer(kind: DrawerKind, id: string) {
    this.drawerType = kind
    this.drawerId = id
    this.drawerOpen = true
  }
}

export const ov = new OverviewState()
