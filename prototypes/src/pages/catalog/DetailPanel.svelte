<script lang="ts">
  // renderCatalogDetailPanel / OverviewTab / EditTab (catalog/detail.go).
  import { t } from '$lib/i18n'
  import { Badge, Button, CodeBlock, DescriptionDetail, KeyValueRow, QuietStatus, Segmented, SubtleCard, Toggle } from '$lib/sail'
  import '$lib/sail/sail.css'
  import type { Server, Tool } from '$lib/mock/types'
  import { cliCommandSummary, splitCSV } from './logic'

  let {
    tool, srv, hits, toggling, ontoggle, onclose, onnotify, onsandbox, onservice, onsave,
  }: {
    tool: Tool
    srv: Server | undefined
    hits: number
    toggling: boolean
    ontoggle: () => void
    onclose: () => void
    onnotify: (msg: string) => void
    onsandbox: () => void
    onservice: () => void
    onsave: (patch: Pick<Tool, 'description' | 'read_only' | 'tags'>) => void
  } = $props()

  let tab = $state(0)
  let saving = $state(false)
  let desc = $state('')
  let readOnly = $state(true)
  let tags = $state('')
  let loadedSig = ''

  // catalogEditFormState.sync: reload the form whenever the tool (or its contract) changes.
  $effect(() => {
    const sig = `${tool.id}|${tool.revision ?? ''}|${tool.description}|${tool.read_only}|${(tool.tags ?? []).join(',')}`
    if (sig === loadedSig) return
    loadedSig = sig
    desc = tool.description
    readOnly = tool.read_only
    tags = (tool.tags ?? []).join(', ')
  })
  $effect(() => {
    void tool.id
    tab = 0
  })

  const isCLI = $derived(srv?.kind === 'cli')
  const srvDisplay = $derived(!srv?.name ? tool.server_id : srv.id && srv.name !== srv.id ? `${srv.name} (${srv.id})` : srv.name)
  const cleanTags = $derived((tool.tags ?? []).map((x) => x.trim()).filter(Boolean).map((x) => '#' + x))
  const schema = $derived(
    tool.input_schema && Object.keys(tool.input_schema).length > 0 ? tool.input_schema : { type: 'object', properties: {} },
  )
  const hasExample = $derived(!!tool.example && Object.keys(tool.example).length > 0)
  const pretty = (v: unknown) => JSON.stringify(v, null, 2)

  function save() {
    saving = true
    setTimeout(() => {
      saving = false
      onsave({ description: desc.trim(), read_only: readOnly, tags: splitCSV(tags) })
      tab = 0
    }, 500)
  }
  function resetForm() {
    desc = tool.description
    readOnly = tool.read_only
    tags = (tool.tags ?? []).join(', ')
  }
  function copyId() {
    void navigator.clipboard?.writeText(tool.id)
    onnotify(t('ops.copied-tool-id', tool.id))
  }
</script>

<aside class="panel sail-elev-card">
  <div class="top">
    <div class="status">
      {#if tool.enabled}
        <QuietStatus label={t('ops.filter-enabled')} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-strong)" />
      {:else}
        <QuietStatus label={t('ops.filter-disabled')} dotColor="var(--sail-ink-faint)" textColor="var(--sail-ink-muted)" />
      {/if}
      {#if tool.read_only}<span class="ro">{t('ops.read-only')}</span>{:else}<Badge tone="warning" label={t('ops.write-access')} />{/if}
      {#if srv?.demo}<span class="demo">{t('ops.demo-badge')}</span>{/if}
    </div>
    <Button size="sm" onclick={onclose}>{t('ops.collapse')}</Button>
  </div>

  <div class="ident">
    <span class="tname mono">{tool.name}</span>
    <div class="idrow">
      <span class="tid mono ellipsis">{tool.id}</span>
      <button class="copy sail-elev-control" type="button" onclick={copyId}>{t('ops.copy-id')}</button>
    </div>
  </div>

  <SubtleCard>
    <div class="gov">
      <span class="gl">{t('ops.allowlist')}</span>
      <Toggle checked={tool.enabled} disabled={toggling} label={t('ops.toggle-allowlist')} onchange={ontoggle} />
    </div>
    <div class="jump">
      <span class="grow"><Button variant="primary" size="sm" onclick={onsandbox}>{t('ops.sandbox-test')}</Button></span>
      <Button size="sm" onclick={onservice}>{t('ops.owning-service')}</Button>
    </div>
  </SubtleCard>

  <div class="fill">
    <Segmented options={[t('ops.props-schema'), t('ops.edit-contract'), t('ops.raw-json')]} bind:value={tab} />
  </div>

  {#if tab === 1}
    {#if isCLI}
      <p class="locked">{t('ops.cli-contract-locked')}</p>
    {:else}
      <div class="edit">
        <div class="ro-row">
          <span class="gl">{t('ops.read-only-mode')}</span>
          <Toggle bind:checked={readOnly} label={t('ops.read-only-mode')} />
        </div>
        <div class="field">
          <span class="fl">{t('ops.description')}</span>
          <textarea rows="6" bind:value={desc}></textarea>
        </div>
        <div class="field">
          <span class="fl">{t('ops.tags-label')}</span>
          <input type="text" placeholder="github, pr" bind:value={tags} />
        </div>
        <div class="actions">
          <Button disabled={saving} onclick={resetForm}>{t('ops.reset')}</Button>
          <Button variant="primary" disabled={saving} onclick={save}>{saving ? t('ops.saving') : t('ops.save-contract')}</Button>
        </div>
      </div>
    {/if}
  {:else if tab === 2}
    <CodeBlock title="TOOL CONTRACT JSON" code={pretty(tool)} onCopied={() => onnotify(t('ops.copied-contract-json'))} />
  {:else}
    <div class="sec">
      <span class="st">{t('ops.description')}</span>
      {#key tool.id}<DescriptionDetail raw={tool.description} />{/key}
    </div>
    <div class="rule"></div>
    <div class="kv">
      <KeyValueRow key={t('ops.full-tool-id')} value={tool.id} mono />
      <KeyValueRow key={t('ops.owning-service')} value={srvDisplay} />
      <KeyValueRow key={t('ops.access-mode')} value={tool.read_only ? t('ops.access-ro') : t('ops.access-rw')} />
      <KeyValueRow key={t('ops.recent-hits')} value={t('ops.hits-count', hits)} />
      {#if tool.method || tool.path}
        <KeyValueRow key={t('ops.http-mapping')} value={`${tool.method ?? ''} ${tool.path ?? ''}`.trim()} mono />
      {/if}
      {#if isCLI}
        <KeyValueRow key={t('ops.cli-subcommand')} value={cliCommandSummary(srv?.id ?? '', tool.id)} mono />
      {/if}
      {#if cleanTags.length > 0}
        <KeyValueRow key={t('ops.tags')} value={cleanTags.join('  ')} mono />
      {/if}
    </div>
    <div class="sec tight">
      <span class="st">{t('ops.input-schema')}</span>
      <CodeBlock title="INPUT SCHEMA" code={pretty(schema)} onCopied={() => onnotify(t('ops.copied-input-schema'))} />
    </div>
    {#if hasExample}
      <div class="sec tight">
        <span class="st">{t('ops.param-example')}</span>
        <CodeBlock title="EXAMPLE" code={pretty(tool.example)} onCopied={() => onnotify(t('ops.copied-example-args'))} />
      </div>
    {/if}
  {/if}
</aside>

<style>
  .panel { display: flex; flex-direction: column; width: 420px; flex-shrink: 0; padding: 20px 22px; gap: 16px; border-radius: 10px; background: var(--sail-bg-surface); }
  .top { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 8px; }
  .status { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
  .ro { font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; }
  .demo { font-size: 12px; color: var(--sail-ink-faint); white-space: nowrap; }
  .ident { display: flex; flex-direction: column; width: 100%; gap: 4px; }
  .tname { font-size: 16px; font-weight: 700; color: var(--sail-ink-strong); user-select: text; overflow-wrap: anywhere; }
  .idrow { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 8px; }
  .tid { flex: 1 1 0; font-size: 12px; color: var(--sail-ink-muted); user-select: text; }
  .copy { display: inline-flex; align-items: center; padding: 2px 8px; height: 28px; border-radius: 6px; background: var(--sail-bg-control); color: var(--sail-ink-body); font-size: 11px; font-weight: 500; white-space: nowrap; flex-shrink: 0; }
  .copy:hover { background: var(--sail-bg-hover); }
  .gov, .ro-row { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 10px; }
  .gl { font-size: 12.5px; font-weight: 600; color: var(--sail-ink-strong); }
  .jump { display: flex; flex-wrap: wrap; align-items: center; width: 100%; gap: 8px; }
  .grow { flex: 1 1 0; display: flex; }
  .grow :global(.btn) { width: 100%; }
  .fill :global(.seg) { display: flex; width: 100%; }
  .fill :global(.opt) { flex: 1 1 0; }
  .locked { margin: 0; font-size: 12.5px; line-height: 1.5; color: var(--sail-ink-muted); }
  .edit { display: flex; flex-direction: column; width: 100%; gap: 12px; }
  .field { display: flex; flex-direction: column; width: 100%; gap: 5px; }
  .fl { font-size: 12px; font-weight: 600; color: var(--sail-ink-body); }
  textarea, input[type='text'] { width: 100%; padding: 7px 10px; border-radius: 6px; border: 1px solid var(--sail-border); background: var(--sail-bg-control); color: var(--sail-ink-body); font-size: 12.5px; line-height: 1.45; outline: none; resize: vertical; box-sizing: border-box; }
  input[type='text'] { height: 32px; padding: 0 10px; }
  textarea:focus, input[type='text']:focus { border-color: var(--sail-accent); box-shadow: 0 0 0 2px var(--sail-accent-soft); }
  .actions { display: flex; align-items: center; justify-content: flex-end; width: 100%; gap: 8px; }
  .sec { display: flex; flex-direction: column; width: 100%; gap: 8px; }
  .sec.tight { gap: 6px; }
  .st { font-size: 12px; font-weight: 600; color: var(--sail-ink-muted); }
  .rule { width: 100%; height: 1px; background: var(--sail-divider); }
  .kv { display: flex; flex-direction: column; width: 100%; gap: 2px; }
</style>
