import { readdirSync, readFileSync } from 'node:fs'
import { dirname, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parse } from 'svelte/compiler'
import ts from 'typescript'

const root = resolve(process.argv[2] ?? fileURLToPath(new URL('../src', import.meta.url)))
const peers = new Set(['svelte', 'svelte/store', 'svelte/reactivity'])
const hostDirectory = /(?:^|\/)(?:cmd|prototypes|repos|clients|market|approvals|skills)(?:\/|$)/

function checkModule(file, specifier) {
  if (peers.has(specifier)) return
  if (typeof specifier !== 'string' || !(specifier.startsWith('./') || specifier.startsWith('../')) || hostDirectory.test(specifier)) {
    throw new Error(`${file}: forbidden module ${specifier ?? '(computed import)'}`)
  }
  const target = relative(root, resolve(dirname(file), specifier))
  if (target === '..' || target.startsWith('..' + sep)) throw new Error(`${file}: import escapes ui/src: ${specifier}`)
}

function checkCSS(file, css) {
  for (const match of css.matchAll(/@import\s+["']([^"']+)["']|url\(\s*["']?([^)"'\s]+)["']?\s*\)/gi)) {
    const url = match[1] ?? match[2]
    if (!url.startsWith('#') && !url.startsWith('data:')) checkModule(file, url)
  }
}

function checkTS(file, source) {
  const tree = ts.createSourceFile(file, source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS)
  function visit(node) {
    if (ts.isImportDeclaration(node) || ts.isExportDeclaration(node) && node.moduleSpecifier) {
      checkModule(file, node.moduleSpecifier.text)
    } else if (ts.isCallExpression(node) && node.expression.kind === ts.SyntaxKind.ImportKeyword) {
      checkModule(file, node.arguments[0]?.text)
    } else if (ts.isImportTypeNode(node)) {
      checkModule(file, node.argument.literal?.text)
    }
    ts.forEachChild(node, visit)
  }
  for (const ref of [...tree.referencedFiles, ...tree.typeReferenceDirectives]) checkModule(file, ref.fileName)
  visit(tree)
}

function checkSvelte(file, source) {
  const component = parse(source, { modern: true, filename: file })
  for (const script of [component.instance, component.module]) {
    if (script) checkTS(file, source.slice(script.content.start, script.content.end))
  }
  if (component.css) checkCSS(file, component.css.content.styles)
  function visit(node) {
    if (!node || typeof node !== 'object') return
    if (node.type === 'ImportExpression') checkModule(file, node.source.value)
    for (const child of Object.values(node)) visit(child)
  }
  visit(component.fragment)
}

function scan(dir) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const file = resolve(dir, entry.name)
    if (entry.isSymbolicLink()) throw new Error(`${file}: source symlink crosses the package boundary`)
    if (entry.isDirectory()) { scan(file); continue }
    const source = readFileSync(file, 'utf8')
    if (/\b(?:mygo|fetch|require)\b|\bimport\s*\.\s*meta\b/.test(source)) {
      throw new Error(`${file}: host bridge, network or dynamic module lookup in SDK source`)
    }
    if (file.endsWith('.svelte')) checkSvelte(file, source)
    else if (file.endsWith('.ts') || file.endsWith('.js')) checkTS(file, source)
    else if (file.endsWith('.css')) checkCSS(file, source)
    else throw new Error(`${file}: add a boundary check for this source format`)
  }
}

scan(root)
console.log('UI source boundary verified')
