<script lang="ts">
  // renderToolEditModal: properties + schema tab, full JSON tab.
  import { toast } from '$lib/toast.svelte'
  import { t } from '$lib/i18n'
  import { Button, CodeBlock, DescriptionDetail, KeyValueRow, Modal, Segmented, SubtleCard, AlertBox, Toggle } from '$lib/sail'
  import type { Tool } from '$lib/mock/types'
  import { actions, type View } from './store.svelte'
  import Input from './Input.svelte'

  let { v, tool, onclose }: { v: View; tool: Tool; onclose: () => void } = $props()

  // svelte-ignore state_referenced_locally
  let open = $state(true)
  let tab = $state(0)
  // svelte-ignore state_referenced_locally
  let desc = $state(tool.description)
  // svelte-ignore state_referenced_locally
  let enabled = $state(tool.enabled)
  // svelte-ignore state_referenced_locally
  let readOnly = $state(tool.read_only)
  // svelte-ignore state_referenced_locally
  let rawJSON = $state(JSON.stringify(tool, null, 2))
  let busy = $state(false)
  let errMsg = $state('')

  const schema = $derived(JSON.stringify(tool.input_schema ?? {}, null, 2))

  function switchTab(i: number) {
    if (i === 1) rawJSON = JSON.stringify({ ...tool, description: desc, enabled, read_only: readOnly }, null, 2)
  }

  function save() {
    if (busy) return
    errMsg = ''
    let patch: Partial<Tool>
    if (tab === 1) {
      try {
        const p = JSON.parse(rawJSON) as Tool
        patch = { description: p.description, enabled: p.enabled, read_only: p.read_only }
      } catch (e) {
        errMsg = t('services.err.json_invalid', (e as Error).message)
        return
      }
    } else {
      patch = { description: desc.trim(), enabled, read_only: readOnly }
    }
    busy = true
    setTimeout(() => {
      actions.patchTool(v, tool.id, patch)
      busy = false
      open = false
      onclose()
      toast(t('services.toast.tool_saved'))
    }, 450)
  }
</script>

<Modal bind:open width={640} {onclose}>
  <div class="head">
    <div class="titles">
      <span class="name mono">{tool.name}</span>
      <span class="id mono">{tool.id}</span>
    </div>
    <Button size="sm" onclick={() => { open = false; onclose() }}>{t('common.close')}</Button>
  </div>

  <div class="seg"><Segmented options={[t('services.tool.tab_props'), t('services.tool.tab_json')]} bind:value={tab} onchange={switchTab} /></div>

  {#if errMsg}<AlertBox tone="danger" title={t('services.tool.error_title')} detail={errMsg} />{/if}

  <div class="scroll">
    {#if tab === 1}
      <Input mono size={12} height={340} bind:value={rawJSON} />
    {:else}
      <div class="panels">
        <div class="panel">
          <span class="pt">{t('services.tool.open_section')}</span>
          <Toggle bind:checked={enabled} label={t('services.field.open_tools')} />
        </div>
        <div class="panel">
          <span class="pt">{t('services.tool.read_only_section')}</span>
          <Toggle bind:checked={readOnly} label={t('services.tool.read_only_label')} />
        </div>
      </div>

      {#if tool.method && tool.path}
        <KeyValueRow key={t('services.tool.http_endpoint')} value={`${tool.method} ${tool.path}`} mono />
      {/if}

      {#if desc.trim() !== ''}
        <SubtleCard>
          <span class="prev">{t('services.tool.preview')}</span>
          <DescriptionDetail raw={desc} />
        </SubtleCard>
      {/if}

      <div class="field">
        <span class="fl">{t('services.tool.description')}</span>
        <Input height={88} bind:value={desc} />
      </div>

      <CodeBlock title="INPUT SCHEMA" code={schema} onCopied={() => toast(t('services.tool.schema_copied'))} />
    {/if}
  </div>

  <div class="foot">
    <Button disabled={busy} onclick={() => { open = false; onclose() }}>{t('common.cancel')}</Button>
    <Button variant="primary" disabled={busy} onclick={save}>{busy ? t('common.saving') : t('services.tool.save')}</Button>
  </div>
</Modal>

<style>
  .mono { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; }
  .titles { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .name { font-size: 16px; font-weight: 700; color: var(--sail-ink-strong); overflow-wrap: anywhere; }
  .id { font-size: 12px; color: var(--sail-ink-muted); overflow-wrap: anywhere; }
  .seg { display: flex; }
  .scroll { display: flex; flex-direction: column; flex: 1 1 auto; width: 100%; max-height: 460px; gap: 14px; overflow: auto; }
  .panels { display: flex; width: 100%; gap: 14px; }
  .panel { display: flex; align-items: center; justify-content: space-between; flex: 1 1 0; min-width: 160px; padding: 14px 16px; gap: 8px; border-radius: 8px; background: var(--sail-bg-subtle); }
  .pt { font-size: 12.5px; font-weight: 600; color: var(--sail-ink-body); }
  .prev { font-size: 11.5px; font-weight: 600; color: var(--sail-ink-muted); }
  .field { display: flex; flex-direction: column; width: 100%; gap: 5px; }
  .fl { font-size: 12.5px; font-weight: 600; color: var(--sail-ink-body); }
  .foot { display: flex; align-items: center; justify-content: flex-end; width: 100%; padding-top: 8px; gap: 8px; border-top: 1px solid var(--sail-border); }
</style>
