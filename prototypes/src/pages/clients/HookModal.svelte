<script lang="ts">
  // Core.RenderHookSnippetModal (app/hook_modal.go): manual Hook configuration.
  import { t } from '$lib/i18n'
  import { scenario } from '$lib/mock/scenario.svelte'
  import { clientAgents, clientHookSnippet } from '$lib/mock/clients'
  import type { Schemas } from '$lib/mock/types'
  import { AlertBox, Button, CodeBlock, KeyValueRow, Modal, Segmented, SubtleCard } from '$lib/sail'
  import { notify } from './toast.svelte'

  let { open = $bindable(false), agentIdx = $bindable(1) }: { open?: boolean; agentIdx?: number } = $props()

  let snippets = $state<Record<string, Schemas['ScopeSnippetResponse']>>({})
  let loading = $state('')
  let errMsg = $state('')
  let failedOnce = $state(false)

  const agent = $derived(clientAgents[agentIdx] ?? clientAgents[0])
  const snip = $derived(snippets[agent.id])
  const hookBin = $derived(snip?.hook_bin_path || clientHookSnippet(scenario(), agent.id).hook_bin_path)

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
      snippets[id] = clientHookSnippet(scenario(), id)
    }, 450)
  }

  // Opening (or switching tab) loads the snippet for the active agent.
  $effect(() => {
    if (open) ensure(agent.id, false)
  })

  function copy() {
    void navigator.clipboard?.writeText(snip?.snippet ?? '')
    notify(t('ops.copied-hook-config-for', agent.name))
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
        <span class="spin" aria-label={t('ops.loading-snippet')}></span>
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
      <CodeBlock title="{agent.id.toUpperCase()} HOOK" {code} onCopied={() => notify(t('ops.copied-hook-config-for', agent.name))} />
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
  .spin { width: 16px; height: 16px; border-radius: 999px; border: 2px solid var(--sail-border); border-top-color: var(--sail-accent); animation: spin 0.8s linear infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }
  .meta { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 8px; }
  .grow { flex: 1 1 0; min-width: 0; }
  .instr { font-size: 12.5px; line-height: 1.5; color: var(--sail-ink-body); user-select: text; }
  .foot { display: flex; align-items: center; justify-content: flex-end; gap: 8px; width: 100%; }
</style>
