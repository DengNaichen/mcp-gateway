import { registerMessages, setLocale } from '@mcp-gateway/ui/core/i18n'
import { route } from '@mcp-gateway/ui/core/router.svelte'

const modules = import.meta.glob<Record<string, string>>('$locales/{zh-CN,en}/*.json', {
  eager: true,
  import: 'default',
})
for (const [path, messages] of Object.entries(modules)) {
  registerMessages(path.includes('/en/') ? 'en' : 'zh-CN', messages)
}

const syncLocale = () => setLocale(route.param('lang') === 'en' ? 'en' : 'zh-CN')
syncLocale()
$effect.root(() => { $effect.pre(syncLocale) })
