import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

export default defineConfig({
  resolve: { alias: Object.fromEntries(Object.entries({
    $lib: './src/lib', $pages: './src/pages', $data: './src/data', $locales: '../../../internal/i18n/locales',
  }).map(([alias, path]) => [alias, fileURLToPath(new URL(path, import.meta.url))])) },
  base: './',
  plugins: [svelte()],
  build: { target: 'safari15' },
})
