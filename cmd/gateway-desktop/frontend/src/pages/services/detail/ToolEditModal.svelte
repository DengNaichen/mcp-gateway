<script lang="ts">
  import { openPlayground } from '../../playground/state.svelte'
  import { copyWithToast } from '@mcp-gateway/ui/core/clipboard'
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { Badge, Button, CodeBlock, DescriptionDetail, Drawer, TextArea, Toggle } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import { toolDefaults } from '$data/services'
  import { toolHitCounts } from '$data/tool-hits'
  import type { Tool } from '$data/types'
  import { actions, type View } from './store.svelte'
  import { isCLI } from './model'

  let { v, tool, onclose }: { v: View; tool: Tool; onclose: () => void } = $props()
  let open = $state(true)
  // svelte-ignore state_referenced_locally
  let desc = $state(tool.description)
  // svelte-ignore state_referenced_locally
  let write = $state(!tool.read_only)
  const editable = $derived(!v.server.demo && !isCLI(v.server))
  const defaults = $derived(toolDefaults(v.sc, v.server.id).find((item) => item.id === tool.id))
  const hits = $derived(toolHitCounts(v.sc)[tool.id] ?? 0)
  const dirty = $derived(desc !== tool.description || write === tool.read_only)

  async function copyID() {
    await copyWithToast(tool.id, t('services.detail.id_copied'))
  }

  function reset() {
    if (!defaults) return
    desc = defaults.description
    write = !defaults.read_only
  }

  async function save() {
    try { await actions.patchTool(v, tool.id, { description: desc.trim(), read_only: !write }) } catch(error){toast(String(error),'danger');return}
    toast(t('services.toast.tool_saved'))
    onclose()
  }

  function sandbox() {
    openPlayground(t('overview.tool.replay_with', tool.name))
  }
</script>

<Drawer bind:open {onclose} width={440} flush>
  <div class="head">
    <div class="titles">
      <span class="tname mono">{tool.name}</span>
      <div class="meta-line">
        {#if !tool.read_only}
          <Badge tone="warning" label={t('common.write_operation')} />
          <span>{t('services.tool.write_constraint')}</span>
        {:else}
          <span>{t('services.tool.read_only_label')}</span>
        {/if}
        {#if hits > 0}
          <span class="tnum">{t('services.tool.recent_hits', hits)}</span>
        {/if}
      </div>
    </div>
    <button class="close sail-elev-control" type="button" aria-label={t('common.close')} onclick={onclose}>✕</button>
  </div>

  <div class="body sail-scroll">
    <div class="id-row">
      <code class="mono ellipsis" title={tool.id}>{tool.id}</code>
      <Button size="sm" onclick={copyID}>{t('services.tool.copy_id')}</Button>
    </div>

    <div class="section">
      <span class="sec-label">{editable ? t('services.tool.description_override') : t('services.tool.description')}</span>
      {#if editable}
        <TextArea minHeight={88} bind:value={desc} ariaLabel={t('services.tool.description_override')} />
      {:else}
        <DescriptionDetail raw={tool.description} />
      {/if}
    </div>

    {#if editable}
      <div class="switch-card">
        <div class="switch-copy">
          <span class="switch-title">{t('services.tool.write_switch_label')}</span>
          <span class="switch-hint">{t('services.tool.write_switch_hint')}</span>
        </div>
        <Toggle bind:checked={write} label={t('services.tool.write_switch_label')} />
      </div>
    {/if}

    <div class="section">
      <CodeBlock title="Input Schema" code={JSON.stringify(tool.input_schema ?? {}, null, 2)} onCopied={() => toast(t('services.tool.schema_copied'))} />
    </div>

    <div class="section">
      <span class="sec-label">{t('services.tool.upstream_description')}</span>
      <div class="raw-box">{defaults?.description ?? t('services.tool.defaults_unavailable')}</div>
    </div>
  </div>

  <div class="foot">
    <div class="foot-left">
      <Button size="sm" onclick={sandbox}>{t('overview.tool.sandbox')}</Button>
      {#if editable}
        <Button size="sm" disabled={!defaults} onclick={reset}>{t('services.tool.restore_default')}</Button>
      {/if}
    </div>
    {#if editable}
      <Button size="sm" variant="primary" disabled={!dirty} onclick={save}>{t('services.tool.save')}</Button>
    {/if}
  </div>
</Drawer>

<style>
  .head { display: flex; align-items: flex-start; justify-content: space-between; padding: var(--sail-space-4) var(--sail-space-5); gap: var(--sail-space-3); border-bottom: 1px solid var(--sail-divider); }
  .titles { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: var(--sail-space-1_5); }
  .tname { font-size: var(--sail-text-md); font-weight: var(--sail-weight-semibold); color: var(--sail-ink-strong); word-break: break-all; }
  .meta-line { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sail-space-2); font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .close {
    flex-shrink: 0;
    display: grid;
    place-items: center;
    width: var(--sail-control-h-sm);
    height: var(--sail-control-h-sm);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-control);
    color: var(--sail-ink-body);
    font-size: var(--sail-text-xs);
    transition: background-color var(--sail-duration-fast) var(--sail-ease), color var(--sail-duration-fast) var(--sail-ease);
  }
  .close:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); }
  .close:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }

  .body { display: flex; flex-direction: column; flex: 1; min-height: 0; overflow-y: auto; padding: var(--sail-space-5); gap: var(--sail-space-4); }
  .id-row { display: flex; align-items: center; justify-content: space-between; gap: var(--sail-space-2); padding: var(--sail-space-2) var(--sail-space-3); border-radius: var(--sail-radius-sm); background: var(--sail-bg-subtle); border: 1px solid var(--sail-divider); }
  .id-row code { min-width: 0; flex: 1; font-size: var(--sail-text-xs); color: var(--sail-ink-body); user-select: text; }

  .section { display: flex; flex-direction: column; gap: var(--sail-space-2); }
  .sec-label { font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); letter-spacing: var(--sail-tracking-eyebrow); color: var(--sail-ink-muted); }

  .switch-card {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--sail-space-4);
    padding: var(--sail-space-3) var(--sail-space-4);
    border-radius: var(--sail-radius-md);
    border: 1px solid var(--sail-divider);
    background: var(--sail-bg-subtle);
  }
  .switch-copy { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .switch-title { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .switch-hint { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }

  .raw-box { padding: var(--sail-space-3); border-radius: var(--sail-radius-sm); background: var(--sail-bg-subtle); border: 1px solid var(--sail-divider); font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: pre-wrap; overflow-wrap: anywhere; line-height: var(--sail-leading-normal); user-select: text; }

  .foot { display: flex; align-items: center; justify-content: space-between; gap: var(--sail-space-2); padding: var(--sail-space-3) var(--sail-space-5); border-top: 1px solid var(--sail-divider); }
  .foot-left { display: flex; align-items: center; gap: var(--sail-space-2); }
</style>
