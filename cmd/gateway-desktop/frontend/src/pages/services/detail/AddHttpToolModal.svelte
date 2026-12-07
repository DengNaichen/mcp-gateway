<script lang="ts">
  // renderAddHTTPToolModal.
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { AlertBox, Button, Checkbox, Modal, Select, TextArea, TextInput } from '@mcp-gateway/ui/sail'
  import type { Tool } from '$data/types'
  import { actions, type View } from './store.svelte'

  let { v, open = $bindable(false) }: { v: View; open?: boolean } = $props()

  const DEFAULT_SCHEMA = '{\n  "type": "object",\n  "properties": {},\n  "required": [],\n  "additionalProperties": false\n}'
  let name = $state('')
  let method = $state('GET')
  let path = $state('')
  let desc = $state('')
  let readOnly = $state(true)
  let schema = $state(DEFAULT_SCHEMA)
  let busy = $state(false)
  let errMsg = $state('')

  // HTTPToolState.open() resets the draft each time the dialog opens.
  let wasOpen = false
  $effect(() => {
    if (open && !wasOpen) {
      name = ''; method = 'GET'; path = ''; desc = ''; readOnly = true; schema = DEFAULT_SCHEMA; busy = false; errMsg = ''
    }
    wasOpen = open
  })

  async function submit() {
    if (busy) return
    errMsg = ''
    const n = name.trim(), p = path.trim(), d = desc.trim()
    if (!n || !p || !d) { errMsg = t('services.err.http_tool_required'); return }
    let parsed: Tool['input_schema']
    try { parsed = JSON.parse(schema) } catch (e) { errMsg = t('services.err.schema_invalid', (e as Error).message); return }
    busy = true
    try {
      await actions.addHttpTool(v, { id: `${v.server.id}.${n}`, server_id: v.server.id, name: n, description: d, method, path: p, read_only: readOnly, input_schema: parsed, tags: [], enabled: true })
      busy = false
      open = false
      toast(t('services.toast.http_tool_created'))
    } catch(error){errMsg=String(error)} finally{busy=false}
  }
</script>

<Modal bind:open width={600}>
  <div class="head">
    <span class="title">{t('services.detail.add_http_tool')}</span>
    <Button size="sm" onclick={() => (open = false)}>{t('common.close')}</Button>
  </div>

  {#if errMsg}<AlertBox tone="danger" title={t('services.http_tool.error_title')} detail={errMsg} />{/if}

  <div class="scroll">
    <div class="two">
      <div class="f g2">
        <span class="fl">{t('services.http_tool.name_required')}</span>
        <TextInput mono placeholder="search_documents" bind:value={name} />
      </div>
      <div class="f g1">
        <span class="fl">{t('services.http_tool.method')}</span>
        <div class="sel"><Select options={['GET', 'POST', 'PUT', 'PATCH', 'DELETE']} bind:value={method} onchange={(m) => (readOnly = m === 'GET')} /></div>
      </div>
    </div>
    <div class="f">
      <span class="fl">{t('services.http_tool.path_required')}</span>
      <TextInput mono placeholder="/documents/search" bind:value={path} />
    </div>
    <div class="f">
      <span class="fl">{t('services.http_tool.description_required')}</span>
      <TextInput bind:value={desc} />
    </div>
    <div class="f">
      <span class="fl">{t('services.http_tool.schema')}</span>
      <TextArea mono minHeight={150} bind:value={schema} />
    </div>
    <Checkbox bind:checked={readOnly} text={t('services.tool.read_only_label')} />
  </div>

  <div class="foot">
    <Button disabled={busy} onclick={() => (open = false)}>{t('common.cancel')}</Button>
    <Button variant="primary" disabled={busy} onclick={submit}>{busy ? t('common.saving') : t('services.http_tool.save')}</Button>
  </div>
</Modal>

<style>
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; }
  .title { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); }
  .scroll { display: flex; flex-direction: column; width: 100%; max-height: 440px; gap: var(--sail-space-3); overflow: auto; }
  .two { display: flex; width: 100%; gap: var(--sail-space-3); }
  .f { display: flex; flex-direction: column; width: 100%; min-width: 0; gap: var(--sail-space-1_5); }
  .g1 { flex: 1 1 0; } .g2 { flex: 2 1 0; }
  .fl { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-body); }
  .sel :global(.wrap) { display: flex; width: 100%; }
  .foot { display: flex; align-items: center; justify-content: flex-end; width: 100%; padding-top: var(--sail-space-3); gap: var(--sail-space-2); border-top: 1px solid var(--sail-divider); }
</style>
