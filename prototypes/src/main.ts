import '$lib/catalogs.svelte'
import { mount } from 'svelte'
import '@mcp-gateway/ui/styles/tokens.css'
import '@mcp-gateway/ui/styles/base.css'
import App from './App.svelte'

mount(App, { target: document.getElementById('app')! })
