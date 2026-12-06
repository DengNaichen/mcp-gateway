import { mount } from 'svelte'
import Application from './src/Application.svelte'
import { load, refresh, session } from './src/data/session.svelte'
import './src/lib/tokens.css'
import './src/app.css'
import { toast } from './src/lib/toast.svelte'

import { refreshClients } from './src/pages/clients/state.svelte'
import { route } from './src/lib/router.svelte'
import { ls } from './src/pages/services/list/model.svelte'

declare const mygo: { on(event: string, fn: (command: { kind: string; value: string }) => void): void }

async function start() {
  const target = document.getElementById('app')!
  try {
    await load()
    const prefs = session.preferences
    route.setParam('theme', prefs.theme === 'system' ? null : prefs.theme)
    route.setParam('lang', prefs.lang === 'en' ? 'en' : null)
    document.title = session.info.name + ' · ' + session.info.version
    mount(Application, { target })
    let pending = false
    const sync = async () => {
      if (document.hidden || pending) return
      pending = true
      try {
        if (route.segments[1] === 'clients') await refreshClients('desktop')
        else await refresh()
      } catch (error) {
        toast(String(error), 'danger')
      } finally {
        pending = false
      }
    }
    mygo.on('desktop-command', ({ kind, value }) => {
      if (kind === 'navigate') {
        if (value === 'market' || value === 'services') ls.subtab = value === 'market' ? 1 : 0
        route.go('/app/' + (value === 'market' ? 'services' : value))
      } else if (kind === 'theme') route.setParam('theme', value === 'system' ? null : value)
      else if (kind === 'refresh') void sync()
      else if (kind === 'clients') void refreshClients('desktop').catch((e) => toast(String(e), 'danger'))
      else if (kind === 'toast') toast(value)
    })
    window.addEventListener('focus', sync)
    document.addEventListener('visibilitychange', sync)
    window.setInterval(sync, 4000)
  } catch (error) {
    target.textContent = String(error)
    const retry = document.createElement('button')
    retry.textContent = '重新加载'
    retry.onclick = () => location.reload()
    target.append(retry)
  }
}
void start()
