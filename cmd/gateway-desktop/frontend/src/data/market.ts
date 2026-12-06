import type { Schemas } from './types'
export type MarketServer = Schemas['MarketServer']
export type MarketInput = Schemas['MarketInput']
export type MarketSearchResult = Schemas['MarketSearchResult']

import { call } from './session.svelte'
import { mutate } from './service-detail.svelte'
export const marketItems = (_s: string, query = '') => call<MarketSearchResult>('Market', query)
export const marketIcon = (id: string, iconUrl = '') => call<string>('MarketIcon', id, iconUrl)
export const installMarket = (_s: string, item: MarketServer, inputs: Record<string, string>) =>
  mutate<Schemas['InstallMarketResult']>('InstallMarket', { id: item.id, server: item, inputs })
