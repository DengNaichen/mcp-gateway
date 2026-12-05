<script lang="ts">
  // Core.RenderHookSnippetModal (app/hook_modal.go): manual Hook configuration,
  // shared by Connected clients and Repositories.
  import { t } from '$lib/i18n'
  import { scenario } from '$lib/mock/scenario.svelte'
  import { clientAgents } from '$lib/mock/clients'
  import { hookSnippet } from '$lib/mock/scopes'
  import type { Schemas } from '$lib/mock/types'
  import { AlertBox, Button, CodeBlock, KeyValueRow, Modal, Segmented, Spinner, SubtleCard } from '$lib/sail'
  import { toast } from '$lib/toast.svelte'

  let { open = $bindable(false), agentIdx = $bindable(1) }: { open?: boolean; agentIdx?: number } = $props()

  let snippets = $state<Record<string, Schemas['ScopeSnippetResponse']>>({})
  let loading = $state('')
  let errMsg = $state('')
  let failedOnce = $state(false)

  const agent = $derived(clientAgents[agentIdx] ?? clientAgents[0])
  const snip = $derived(snippets[agent.id])
  const hookBin = $derived(snip?.hook_bin_path || hookSnippet(scenario(), agent.id).hook_bin_path)

  // Reset the cache when the scenario changes.
  $effect(() => {
    scenario()
    snippets = {}
    failedOnce = false
  })

  function ensure(id: string, force: boolean) {
    if (!force && snippets[id]) return
    if (loading === id) return
    loading = id
    errMsg = ''
    setTimeout(() => {
      if (loading === id) loading = ''
      // attention: the first fetch for Pi fails once so the error box is visible.
      if (scenario() === 'attention' && id === 'pi' && !failedOnce) {
        failedOnce = true
        errMsg = 'GET /api/scopes/snippet?agent=pi: 503 gateway not ready'
        return
      }
      snippets[id] = hookSnippet(scenario(), id)
    }, 450)
  }

  // Opening (or switching tab) loads the snippet for the active agent.
  $effect(() => {
    if (open) ensure(agent.id, false)
  })

  function copy() {
    void navigator.clipboard?.writeText(snip?.snippet ?? '')
    toast(t('ops.copied-hook-config-for', agent.name))
  }
  const code = $derived(snip?.snippet || (snip ? '' : t('ops.no-hook-snippet')))
</script>

<Modal bind:open width={700}>
  <div class="head">
    <span class="title">{t('ops.manual-hook-config')}</span>
    <Button size="sm" onclick={() => (open = false)}>{t('ops.close')}</Button>
  </div>
  <div class="fill">
    <Segmented bind:value={agentIdx} options={clientAgents.map((a) => a.name)} onchange={(i) => { errMsg = ''; ensure(clientAgents[i].id, false) }} />
  </div>
  {#if errMsg}<AlertBox tone="danger" title={t('ops.hook-config-failed')} detail={errMsg} />{/if}
  <div class="scroll">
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
  .title { font-size: 17px; font-weight: 700; color: var(--sail-ink-strong); }
  .fill { width: 100%; }
  .fill :global(.seg) { display: flex; width: 100%; }
  .fill :global(.opt) { flex: 1 1 0; }
  .scroll { display: flex; flex-direction: column; flex: 1 1 0; min-height: 0; width: 100%; max-height: 460px; gap: 12px; overflow: auto; }
  .loading { display: flex; align-items: center; justify-content: center; width: 100%; padding: 24px; gap: 8px; }
  .loading-text { font-size: 13px; color: var(--sail-ink-muted); }
  .meta { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 8px; }
  .grow { flex: 1 1 0; min-width: 0; }
  .instr { font-size: 12.5px; line-height: 1.5; color: var(--sail-ink-body); user-select: text; }
  .foot { display: flex; align-items: center; justify-content: flex-end; gap: 8px; width: 100%; }
</style>
