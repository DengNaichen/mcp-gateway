<script lang="ts">
  // Core.RenderHookSnippetModal (app/hook_modal.go): manual Hook configuration,
  // shared by Connected clients and Repositories.
  import { untrack } from 'svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { scenario } from '$data/scenario.svelte'
  import { clientAgents } from '$data/clients'
  import { hookSnippet } from '$data/scopes'
  import type { Schemas } from '$data/types'
  import { AlertBox, Button, CodeBlock, KeyValueRow, Modal, Segmented, Spinner, SubtleCard } from '@mcp-gateway/ui/sail'
  import { copyWithToast } from '@mcp-gateway/ui/core/clipboard'
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'

  let { open = $bindable(false), agentIdx = $bindable(1) }: { open?: boolean; agentIdx?: number } = $props()

  let snippets = $state<Record<string, Schemas['ScopeSnippetResponse']>>({})
  let loading = $state('')
  let errMsg = $state('')
  let request = 0

  const agent = $derived(clientAgents[agentIdx] ?? clientAgents[0])
  const snip = $derived(snippets[agent.id])
  const hookBin = $derived(snip?.hook_bin_path ?? '')

  async function ensure(id: string, force: boolean) {
    if (!force && snippets[id]) return
    const version = ++request
    loading = id
    errMsg = ''
    try {
      const result = await hookSnippet(scenario(), id)
      if (version === request) snippets[id] = result
    } catch (error) {
      if (version === request) errMsg = String(error)
    } finally {
      if (version === request) loading = ''
    }
  }
  $effect(() => {
    scenario()
    snippets = {}
    request++
  })
  $effect(() => {
    const id = agent.id
    scenario()
    if (open) untrack(() => ensure(id, false))
  })

  function copy() {
    void copyWithToast(snip?.snippet ?? '', t('ops.copied-hook-config-for', agent.name))
  }
  const code = $derived(snip?.snippet || (snip ? '' : t('ops.no-hook-snippet')))
</script>

<Modal bind:open width={700}>
  <div class="head">
    <span class="title">{t('ops.manual-hook-config')}</span>
    <Button size="sm" onclick={() => (open = false)}>{t('ops.close')}</Button>
  </div>
  <div class="fill">
    <Segmented bind:value={agentIdx} options={clientAgents.map((a) => a.name)} />
  </div>
  {#if errMsg}<AlertBox tone="danger" title={t('ops.hook-config-failed')} detail={errMsg} />{/if}
  <div class="scroll sail-scroll">
    {#if loading === agent.id && !snip}
      <div class="loading">
        <Spinner label={t('ops.loading-snippet')} />
        <span class="loading-text">{t('ops.generating-hook-config')}</span>
      </div>
    {:else}
      <SubtleCard>
        {#if snip?.config_path}
          <div class="meta">
            <div class="grow"><KeyValueRow key={t('ops.config-file')} value={snip.config_path} mono /></div>
            <Button size="sm">{t('ops.reveal')}</Button>
          </div>
        {/if}
        {#if hookBin}<KeyValueRow key={t('ops.hook-program')} value={hookBin} mono />{/if}
        {#if snip?.mcp_url}<KeyValueRow key={t('ops.mcp-endpoint')} value={snip.mcp_url} mono />{/if}
      </SubtleCard>
      {#if snip?.instructions?.trim()}<span class="instr">{snip.instructions.trim()}</span>{/if}
      <CodeBlock title="{agent.id.toUpperCase()} HOOK" {code} onCopied={() => toast(t('ops.copied-hook-config-for', agent.name))} />
    {/if}
  </div>
  <div class="foot">
    <Button disabled={loading !== ''} onclick={() => ensure(agent.id, true)}>{t('ops.refetch')}</Button>
    <Button variant="primary" disabled={!snip?.snippet?.trim()} onclick={copy}>{t('ops.copy-snippet')}</Button>
  </div>
</Modal>

<style>
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; }
  .title { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); }
  .fill { width: 100%; }
  .fill :global(.seg) { display: flex; width: 100%; }
  .fill :global(.opt) { flex: 1 1 0; }
  .scroll { display: flex; flex-direction: column; flex: 1 1 0; min-height: 0; width: 100%; max-height: 460px; gap: var(--sail-space-3); overflow: auto; }
  .loading { display: flex; align-items: center; justify-content: center; width: 100%; padding: var(--sail-space-6); gap: var(--sail-space-2); }
  .loading-text { font-size: var(--sail-text-sm); color: var(--sail-ink-muted); }
  .meta { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-2); }
  .grow { flex: 1 1 0; min-width: 0; }
  .instr { font-size: var(--sail-text-xs); line-height: var(--sail-leading-normal); color: var(--sail-ink-body); user-select: text; }
  .foot { display: flex; align-items: center; justify-content: flex-end; gap: var(--sail-space-2); width: 100%; }
</style>
