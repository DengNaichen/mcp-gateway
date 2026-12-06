<script lang="ts">
  // renderAddHTTPToolModal.
  import { toast } from '$lib/toast.svelte'
  import { t } from '$lib/i18n'
  import { AlertBox, Button, Modal, Select } from '$lib/sail'
  import type { Tool } from '$data/types'
  import { actions, type View } from './store.svelte'
  import Input from './Input.svelte'
  import Check from './Check.svelte'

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
        <Input mono placeholder="search_documents" bind:value={name} />
      </div>
      <div class="f g1">
        <span class="fl">{t('services.http_tool.method')}</span>
        <div class="sel"><Select options={['GET', 'POST', 'PUT', 'PATCH', 'DELETE']} bind:value={method} onchange={(m) => (readOnly = m === 'GET')} /></div>
      </div>
    </div>
    <div class="f">
      <span class="fl">{t('services.http_tool.path_required')}</span>
      <Input mono placeholder="/documents/search" bind:value={path} />
    </div>
    <div class="f">
      <span class="fl">{t('services.http_tool.description_required')}</span>
      <Input bind:value={desc} />
    </div>
    <div class="f">
      <span class="fl">{t('services.http_tool.schema')}</span>
      <Input mono size={12} height={150} bind:value={schema} />
    </div>
    <Check bind:checked={readOnly} label={t('services.tool.read_only_label')} />
  </div>

  <div class="foot">
    <Button disabled={busy} onclick={() => (open = false)}>{t('common.cancel')}</Button>
    <Button variant="primary" disabled={busy} onclick={submit}>{busy ? t('common.saving') : t('services.http_tool.save')}</Button>
  </div>
</Modal>

<style>
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; }
  .title { font-size: 17px; font-weight: 700; color: var(--sail-ink-strong); }
  .scroll { display: flex; flex-direction: column; width: 100%; max-height: 440px; gap: 10px; overflow: auto; }
  .two { display: flex; width: 100%; gap: 12px; }
  .f { display: flex; flex-direction: column; width: 100%; min-width: 0; gap: 5px; }
  .g1 { flex: 1 1 0; } .g2 { flex: 2 1 0; }
  .fl { font-size: 12.5px; font-weight: 600; color: var(--sail-ink-body); }
  .sel :global(.wrap) { display: flex; width: 100%; }
  .foot { display: flex; align-items: center; justify-content: flex-end; width: 100%; padding-top: 8px; gap: 8px; border-top: 1px solid var(--sail-border); }
</style>
