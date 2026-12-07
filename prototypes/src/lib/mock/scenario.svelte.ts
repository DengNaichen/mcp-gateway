import { route } from '@mcp-gateway/ui/core/router.svelte'

/**
 * Scenarios are named states of the whole gateway. Every mock domain answers
 * for every scenario, so switching one control re-renders all pages and all
 * compared variants against the same data.
 */
export const scenarios = {
  default: '日常：多数就绪，个别需处理',
  healthy: '全部就绪',
  attention: '多处异常：缺凭据 / OAuth / 连接失败 / 调用失败',
  'first-run': '首次启动：只有演示服务，未配置模型',
  empty: '空：无服务、无事件',
  dirty: '脏数据：超长名称与 Markdown 混排描述',
} as const

export type ScenarioId = keyof typeof scenarios

export function scenario(): ScenarioId {
  const s = route.param('scenario', 'default')
  return (s in scenarios ? s : 'default') as ScenarioId
}
