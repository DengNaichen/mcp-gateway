# 共享概览

两侧都挂载[桌面概览](../../../../cmd/gateway-desktop/frontend/src/pages/overview/Page.svelte)，分别从当前场景创建审批列表。展开或拒绝一侧的请求可以与另一侧比较；切换场景会重建两侧状态。

从仓库根目录执行 `GATEWAY_SHARED_OVERVIEW=1 make package` 可以构建使用同一页面的 Dev 应用。窗口经 Go 客户端读取真实的待审批请求，拒绝操作调用当前网关的审批接口。
