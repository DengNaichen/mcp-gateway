<script lang="ts">
  import { openPlayground } from '../../playground/state.svelte'
  import { toast } from '$lib/toast.svelte'
  import { t } from '$lib/i18n'
  import { Badge, Button, CodeBlock, DescriptionDetail, Drawer, Toggle } from '$lib/sail'
  import { toolDefaults } from '$data/services'
  import { toolHitCounts } from '$data/tool-hits'
  import type { Tool } from '$data/types'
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
  const defaults = $derived(toolDefaults(v.sc, v.server.id).find((item) => item.id === tool.id))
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
      <strong class="mono">{tool.name}</strong>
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
    <button class="close" type="button" aria-label={t('common.close')} onclick={onclose}>✕</button>
  </div>

  <div class="body">
    <div class="id-row">
      <code class="mono ellipsis" title={tool.id}>{tool.id}</code>
      <Button size="sm" onclick={copyID}>{t('services.tool.copy_id')}</Button>
    </div>

    <div class="section">
      <span class="sec-label">{editable ? t('services.tool.description_override') : t('services.tool.description')}</span>
      {#if editable}
        <Input height={88} bind:value={desc} label={t('services.tool.description_override')} />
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
  .head { display: flex; align-items: flex-start; justify-content: space-between; padding: 16px 20px; gap: 12px; border-bottom: 1px solid var(--sail-divider); }
  .titles { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 6px; }
  .head strong { font-size: 14.5px; font-weight: 650; color: var(--sail-ink-strong); word-break: break-all; }
  .meta-line { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; font-size: 12px; color: var(--sail-ink-muted); }
  .close { flex-shrink: 0; display: grid; place-items: center; width: 30px; height: 30px; border: 1px solid var(--sail-surface-border); border-radius: 6px; background: var(--sail-bg-control); box-shadow: var(--sail-control-shadow); color: var(--sail-ink-body); font-size: 12px; }
  .close:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); }

  .body { display: flex; flex-direction: column; flex: 1; min-height: 0; overflow-y: auto; padding: 18px 20px; gap: 18px; }
  .id-row { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 8px 10px; border-radius: 6px; background: var(--sail-bg-subtle); border: 1px solid var(--sail-border); }
  .id-row code { min-width: 0; flex: 1; font-size: 12px; color: var(--sail-ink-body); user-select: text; }

  .section { display: flex; flex-direction: column; gap: 8px; }
  .sec-label { font-size: 12px; font-weight: 600; color: var(--sail-ink-muted); }

  .switch-card { display: flex; align-items: center; justify-content: space-between; gap: 14px; padding: 13px 14px; border-radius: 10px; border: 1px solid var(--sail-surface-border); background: var(--sail-bg-surface); box-shadow: var(--sail-card-shadow); }
  .switch-copy { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .switch-title { font-size: 13px; font-weight: 500; color: var(--sail-ink-strong); }
  .switch-hint { font-size: 12px; color: var(--sail-ink-muted); }

  .raw-box { padding: 10px 12px; border-radius: 6px; background: var(--sail-bg-subtle); border: 1px solid var(--sail-border); font-size: 12.5px; color: var(--sail-ink-muted); white-space: pre-wrap; overflow-wrap: anywhere; line-height: 1.5; user-select: text; }

  .foot { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 12px 20px; border-top: 1px solid var(--sail-divider); }
  .foot-left { display: flex; align-items: center; gap: 8px; }
</style>
