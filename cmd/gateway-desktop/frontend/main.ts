import { mount } from 'svelte'
import Application from './src/Application.svelte'
import { load, refresh, session } from './src/data/session.svelte'
import './src/lib/tokens.css'
import './src/app.css'
import { toast } from './src/lib/toast.svelte'

async function start() {
  const target = document.getElementById('app')!
  try {
    await load()
    const { route } = await import('./src/lib/router.svelte')
    const prefs = session.preferences
    route.setParam('theme', prefs.theme === 'system' ? null : prefs.theme)
    route.setParam('lang', prefs.lang === 'en' ? 'en' : null)
    mount(Application, { target })
    let pending = false
    const sync = async () => {
      if (document.hidden || pending) return
      pending = true
      try { await refresh() } catch (error) { toast(String(error), 'danger') }
      finally { pending = false }
    }
    window.addEventListener('focus', sync)
    document.addEventListener('visibilitychange', sync)
    window.setInterval(sync, 15000)
  } catch (error) {
    target.textContent = String(error)
    const retry = document.createElement('button')
    retry.textContent = '重新加载'
    retry.onclick = () => location.reload()
    target.append(retry)
  }
}
void start()
