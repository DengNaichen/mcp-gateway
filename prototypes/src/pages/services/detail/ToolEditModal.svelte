<script lang="ts">
  import { openPlayground } from '../../playground/state.svelte'
  import { toast } from '$lib/toast.svelte'
  import { t } from '$lib/i18n'
  import { Button, CodeBlock, DescriptionDetail, Drawer, Toggle } from '$lib/sail'
  import { tools as mockTools } from '$lib/mock/services'
  import { toolHitCounts } from '$lib/mock/tool-hits'
  import type { Tool } from '$lib/mock/types'
  import { actions, type View } from './store.svelte'
  import { isCLI } from './model'
  import Input from './Input.svelte'

  let { v, tool, onclose }: { v: View; tool: Tool; onclose: () => void } = $props()
  let open = $state(true)
  // svelte-ignore state_referenced_locally
  let desc = $state(tool.description)
  // svelte-ignore state_referenced_locally
  let write = $state(!tool.read_only)
  const editable = $derived(!v.server.demo && !isCLI(v.server))
  const defaults = $derived(mockTools(v.sc, v.server.id).find((item) => item.id === tool.id))
  const hits = $derived(toolHitCounts(v.sc)[tool.id] ?? 0)
  const dirty = $derived(desc !== tool.description || write === tool.read_only)

  async function copyID() {
    await navigator.clipboard.writeText(tool.id)
    toast(t('services.detail.id_copied'))
  }

  function reset() {
    if (!defaults) return
    desc = defaults.description
    write = !defaults.read_only
  }

  function save() {
    actions.patchTool(v, tool.id, { description: desc.trim(), read_only: !write })
    toast(t('services.toast.tool_saved'))
    onclose()
  }

  function sandbox() {
    openPlayground(t('overview.tool.replay_with', tool.name))
  }
</script>

<Drawer bind:open {onclose} flush>
  <div class="head">
    <div class="titles">
      <strong class="mono ellipsis">{tool.name}</strong>
      <div class="id"><span class="mono ellipsis" title={tool.id}>{tool.id}</span><Button size="sm" onclick={copyID}>{t('common.copy')}</Button></div>
    </div>
    <button class="close" type="button" aria-label={t('common.close')} onclick={onclose}>×</button>
  </div>
  <div class="body">
    {#if hits}<span class="muted tnum">{t('services.tools.hits', hits)}</span>{/if}
    <div class="field">
      <span>{t('services.tool.description')}</span>
      {#if editable}<Input height={96} bind:value={desc} label={t('services.tool.description')} />
      {:else}<DescriptionDetail raw={tool.description} />{/if}
    </div>
    {#if editable}
      <div class="switch"><span>{t('common.write_operation')}</span><Toggle bind:checked={write} label={t('common.write_operation')} /></div>
    {/if}
    <CodeBlock title="Input Schema" code={JSON.stringify(tool.input_schema ?? {}, null, 2)} onCopied={() => toast(t('services.tool.schema_copied'))} />
    <div class="field">
      <span>{t('services.tool.upstream_description')}</span>
      <span class="muted upstream">{defaults?.description ?? t('services.tool.defaults_unavailable')}</span>
    </div>
  </div>
  <div class="foot">
    <Button size="sm" onclick={sandbox}>{t('overview.tool.sandbox')}</Button>
    <span></span>
    {#if editable}
      <Button size="sm" disabled={!defaults} onclick={reset}>{t('services.tool.restore_default')}</Button>
      <Button size="sm" variant="primary" disabled={!dirty} onclick={save}>{t('services.tool.save')}</Button>
    {/if}
  </div>
</Drawer>

<style>
  .head, .foot { display: flex; align-items: center; padding: 16px 20px; gap: 8px; }
  .head { border-bottom: 1px solid var(--sail-divider); }
  .head strong { font-size: 16px; color: var(--sail-ink-strong); }
  .titles { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 5px; }
  .id { min-width: 0; display: flex; align-items: center; gap: 6px; color: var(--sail-ink-muted); font-size: 12px; }
  .body { display: flex; flex-direction: column; flex: 1; min-height: 0; overflow: auto; padding: 16px 20px; gap: 14px; }
  .field { display: flex; flex-direction: column; gap: 5px; font-size: 12.5px; font-weight: 600; color: var(--sail-ink-body); }
  .muted { color: var(--sail-ink-muted); font-weight: 400; font-size: 12px; }
  .upstream { white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }
  .switch { display: flex; justify-content: space-between; align-items: center; font-size: 12.5px; }
  .close { width: 30px; height: 30px; border: 1px solid var(--sail-border); border-radius: 6px; background: var(--sail-bg-control); color: var(--sail-ink-body); }
  .foot { padding: 12px 20px; border-top: 1px solid var(--sail-divider); }
  .foot span { flex: 1; }
</style>
