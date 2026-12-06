import type { Schemas } from './types'
export type MarketServer = Schemas['MarketServer']
export type MarketInput = Schemas['MarketInput']
export type MarketSearchResult = Schemas['MarketSearchResult']


export const marketItems = (_: string, query = ''): MarketSearchResult => ({ items: [], registry_error: '请在原生窗口中搜索服务' })
