<script lang="ts">
  // app/hook_modal.go: manual Hook configuration dialog (700 wide, agent tabs, snippet).
  import { t } from '$lib/i18n'
  import { Button, CodeBlock, KeyValueRow, Modal, SubtleCard } from '$lib/sail'
  import { hookSnippet } from '$lib/mock/scopes'
  import type { ScenarioId } from '$lib/mock/scenario.svelte'
  import SmallSegmented from './SmallSegmented.svelte'

  let { open = $bindable(false), s, hookBinPath, agent = 'claude', onnotify }: { open?: boolean; s: ScenarioId; hookBinPath: string; agent?: string; onnotify: (msg: string) => void } = $props()

  const agents = [
    { id: 'codex', name: 'Codex CLI' }, { id: 'claude', name: 'Claude Code' }, { id: 'cursor', name: 'Cursor' },
    { id: 'opencode', name: 'OpenCode v2' }, { id: 'pi', name: 'Pi' }, { id: 'antigravity', name: 'Antigravity' },
  ]
  let idx = $state(1)
  let loading = $state('')
  let loaded = $state<Record<string, boolean>>({})
  const active = $derived(agents[idx])
  const snip = $derived(loaded[active.id] ? hookSnippet(s, active.id) : null)
  const bin = $derived(snip?.hook_bin_path || hookBinPath)

  function load(id: string, force = false) {
    if (!force && loaded[id]) return
    loading = id
    setTimeout(() => { loaded[id] = true; if (loading === id) loading = '' }, 450)
  }

  // OpenHookSnippetModal: pre-select the agent and fetch its snippet on open.
  $effect(() => {
    if (open) {
      idx = Math.max(0, agents.findIndex((a) => a.id === agent))
      load(agents[idx].id)
    }
  })
</script>

<Modal bind:open width={700}>
  <div class="head">
    <span class="title">{t('ops.manual-hook-config')}</span>
    <Button size="sm" onclick={() => (open = false)}>{t('ops.close')}</Button>
  </div>

  <SmallSegmented options={agents.map((a) => a.name)} fill bind:value={idx} onchange={(i) => load(agents[i].id)} />

  <div class="body">
    {#if loading === active.id && !snip}
      <div class="loading"><span class="spin" aria-label={t('ops.loading-snippet')}></span><span>{t('ops.generating-hook-config')}</span></div>
    {:else}
      <SubtleCard>
        {#if snip?.config_path}
          <div class="cfg">
            <div class="cfgkv"><KeyValueRow key={t('ops.config-file')} value={snip.config_path} mono /></div>
            <Button size="sm">{t('ops.reveal')}</Button>
          </div>
        {/if}
        {#if bin}<KeyValueRow key={t('ops.hook-program')} value={bin} mono />{/if}
        {#if snip?.mcp_url}<KeyValueRow key={t('ops.mcp-endpoint')} value={snip.mcp_url} mono />{/if}
      </SubtleCard>
      {#if snip?.instructions.trim()}<p class="instr">{snip.instructions.trim()}</p>{/if}
      <CodeBlock
        title="{active.id.toUpperCase()} HOOK"
        code={snip?.snippet || t('ops.no-hook-snippet')}
        onCopied={() => onnotify(t('ops.copied-hook-config-for', active.name))}
      />
    {/if}
  </div>

  <div class="foot">
    <Button disabled={loading !== ''} onclick={() => load(active.id, true)}>{t('ops.refetch')}</Button>
    <Button variant="primary" disabled={!snip?.snippet.trim()} onclick={() => { void navigator.clipboard?.writeText(snip!.snippet); onnotify(t('ops.copied-hook-config-for', active.name)) }}>{t('ops.copy-snippet')}</Button>
  </div>
</Modal>

<style>
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; }
  .title { font-size: 17px; font-weight: 700; color: var(--sail-ink-strong); }
  .body { display: flex; flex-direction: column; width: 100%; gap: 12px; max-height: 460px; overflow-y: auto; flex: 1 1 auto; min-height: 0; }
  .loading { display: flex; align-items: center; justify-content: center; width: 100%; padding: 24px; gap: 8px; font-size: 13px; color: var(--sail-ink-muted); }
  .spin { width: 14px; height: 14px; border-radius: 999px; border: 2px solid var(--sail-bg-muted); border-top-color: var(--sail-accent); animation: spin 0.8s linear infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }
  .cfg { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 8px; }
  .cfgkv { flex: 1 1 0; min-width: 0; }
  .instr { margin: 0; font-size: 12.5px; line-height: 1.5; color: var(--sail-ink-body); user-select: text; }
  .foot { display: flex; align-items: center; justify-content: flex-end; width: 100%; gap: 8px; }
</style>
