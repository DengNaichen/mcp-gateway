import { mount } from 'svelte'
import Application from './src/Application.svelte'
import { load } from './src/data/session'
import './src/lib/tokens.css'
import './src/app.css'

async function start() {
  const target = document.getElementById('app')!
  try {
    await load()
    mount(Application, { target })
  } catch (error) {
    target.textContent = String(error)
    const retry = document.createElement('button')
    retry.textContent = '重新加载'
    retry.onclick = () => location.reload()
    target.append(retry)
  }
}
void start()
