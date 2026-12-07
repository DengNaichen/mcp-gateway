import { fileURLToPath } from 'node:url'
import { defineConfig, normalizePath } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

export default defineConfig({
  resolve: {
    dedupe: ['svelte'],
    alias: Object.fromEntries(
      Object.entries({
        '@mcp-gateway/ui': '../../../ui/src',
        $lib: './src/lib',
        $pages: './src/pages',
        $data: './src/data',
        $locales: '../../../internal/i18n/locales',
      }).map(([alias, path]) => [alias, fileURLToPath(new URL(path, import.meta.url))]),
    ),
  },
  base: './',
  plugins: [
    svelte(),
    {
      name: 'desktop-source-boundary',
      generateBundle() {
        const prototypes = normalizePath(fileURLToPath(new URL('../../../prototypes/', import.meta.url)))
        for (const id of this.getModuleIds()) {
          if (normalizePath(id).startsWith(prototypes)) this.error('Prototype source in desktop build: ' + id)
        }
      },
    },
  ],
  build: { outDir: 'web/dist', target: 'safari15' },
})
