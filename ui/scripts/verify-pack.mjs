import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { cpSync, existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const ui = fileURLToPath(new URL('../', import.meta.url))
const dir = mkdtempSync(join(tmpdir(), 'gateway-ui-consumer-'))
const manifest = JSON.parse(readFileSync(join(ui, 'package.json'), 'utf8'))
const write = (name, data) => writeFileSync(join(dir, name), data)
function npm(cwd, ...args) {
  const cli = process.env.npm_execpath
  const [exe, ...argv] = cli ? [process.execPath, cli, ...args] : ['npm', ...args]
  execFileSync(exe, argv, { cwd, stdio: 'inherit', env: { ...process.env, npm_config_offline: 'true', npm_config_cache: join(dir, 'cache') } })
}

try {
  assert.equal(manifest.private, true)
  npm(ui, 'pack', '--silent', '--pack-destination', dir)
  const tarball = readdirSync(dir).find(name => name.endsWith('.tgz'))
  assert.ok(tarball)

  // Seed an existing Svelte/Vite installation with physical files. This also
  // works when worktree setup cloned node_modules and the npm cache is empty.
  cpSync(join(ui, 'node_modules'), join(dir, 'node_modules'), {
    recursive: true, verbatimSymlinks: true,
    filter: path => !path.includes('/.vite'),
  })
  const lock = JSON.parse(readFileSync(join(ui, 'package-lock.json'), 'utf8'))
  const consumer = { name: 'offline-consumer', version: '1.0.0', private: true, type: 'module', devDependencies: manifest.devDependencies }
  // npm resolves peer ranges against registry metadata even for installed
  // peers. Supply the host's exact Svelte release locally as well.
  npm(join(ui, 'node_modules/svelte'), 'pack', '--ignore-scripts', '--silent', '--pack-destination', dir)
  consumer.devDependencies.svelte = 'file:./svelte-' + lock.packages['node_modules/svelte'].version + '.tgz'
  lock.name = consumer.name
  lock.version = consumer.version
  lock.packages[''] = consumer
  write('package.json', JSON.stringify(consumer))
  write('package-lock.json', JSON.stringify(lock))
  npm(dir, 'install', '--offline', '--ignore-scripts', '--no-audit', '--no-fund', 'file:./' + tarball)

  const installed = join(dir, 'node_modules', manifest.name)
  const packed = JSON.parse(readFileSync(join(installed, 'package.json'), 'utf8'))
  assert.deepEqual(packed.exports, manifest.exports)
  assert.equal(readFileSync(join(installed, 'dist/LICENSE'), 'utf8'), readFileSync(join(ui, '../LICENSE'), 'utf8'))
  const imports = []
  for (const [key, entry] of Object.entries(packed.exports)) {
    const specifier = packed.name + key.slice(1)
    if (key === './sail' || key === './shell' || key.startsWith('./views/')) {
      assert.deepEqual(Object.keys(entry), ['types', 'svelte', 'default'], 'barrel export conditions for ' + key)
      assert.equal(entry.default, entry.svelte, 'default and Svelte entry points differ for ' + key)
    }
    for (const target of typeof entry === 'string' ? [entry] : Object.values(entry)) {
      assert.ok(existsSync(join(installed, target)), 'missing export ' + target)
    }
    if (key.endsWith('.css')) imports.push(`import '${specifier}'`)
    else imports.push(`export * as module${imports.length} from '${specifier}'`)
  }
  for (const file of readdirSync(join(ui, 'src'), { recursive: true })) {
    if (file.endsWith('.css') || file.endsWith('.svelte')) {
      assert.ok(existsSync(join(installed, 'dist', file)), file)
      if (file.endsWith('.svelte')) assert.ok(existsSync(join(installed, 'dist', file + '.d.ts')), file + '.d.ts')
    }
  }

  write('surface.ts', imports.join('\n'))
  write('index.html', '<div id="app"></div><script type="module" src="/main.ts"></script>')
  write('main.ts', `import { mount } from 'svelte'
import * as sdk from './surface'
import App from './App.svelte'
console.debug(sdk)
mount(App, { target: document.getElementById('app')! })`)
  write('App.svelte', `<script lang="ts">
  import { Button } from '@mcp-gateway/ui/sail'
  import { Waterfall, type WaterfallSpan } from '@mcp-gateway/ui/views/traces'
  let spans: WaterfallSpan[] = []
</script>
<Button>Gateway</Button>
<Waterfall {spans} start={0} end={1} selected="" onselect={() => {}} />`)
  write('vite.config.js', `import { svelte } from '@sveltejs/vite-plugin-svelte'
export default { plugins: [svelte()] }`)
  write('tsconfig.json', JSON.stringify({
    compilerOptions: { target: 'ES2022', module: 'ESNext', moduleResolution: 'bundler', strict: true, verbatimModuleSyntax: true },
    include: ['*.ts', '*.svelte'],
  }))
  npm(dir, 'exec', '--offline', '--', 'svelte-check', '--tsconfig', './tsconfig.json', '--fail-on-warnings')
  npm(dir, 'exec', '--offline', '--', 'vite', 'build')
  console.log(`Offline consumer verified all ${imports.length} exports of ${tarball}`)
} finally {
  rmSync(dir, { recursive: true, force: true })
}
