import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import { fileURLToPath } from 'node:url'

const r = (p: string) => fileURLToPath(new URL(p, import.meta.url))

export default defineConfig({
  base: './',
  plugins: [svelte()],
  resolve: {
    dedupe: ["svelte"],
    alias: {
      '@mcp-gateway/ui': r('../ui/src'),
      $lib: r('../cmd/gateway-desktop/frontend/src/lib'),
      $data: r('./src/lib/mock'),
      $pages: r('../cmd/gateway-desktop/frontend/src/pages'),
      $explore: r('./src/explore'),
      // Desktop copy is read straight from the Go i18n catalog.
      $locales: r('../internal/i18n/locales'),
    },
  },
  server: { host: '127.0.0.1', fs: { allow: [r('..')] } },
})
