<script lang="ts">
  import { t } from '@mcp-gateway/ui/core/i18n'
  import type { ClientCli } from '$data/clients'
  import { copyWithToast } from '@mcp-gateway/ui/core/clipboard'
  import { Button, FlushCard, ListCardHeader, QuietStatus } from '@mcp-gateway/ui/sail'

  let { cli, windows, loaded }: { cli: ClientCli; windows: boolean; loaded: boolean } = $props()
  // LocalBinHint
  const hint = `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc`
  const showHint = $derived(cli.linked && cli.loginPath !== '' && !cli.inPath)

  function copyHint() {
    void copyWithToast(hint, t('theme.copied'))
  }
</script>

<FlushCard>
  <ListCardHeader title={cli.name} note={windows ? (cli.installPath || cli.resolvedPath || undefined) : `~/${cli.relPath}`}>
    {#snippet right()}
      {#if loaded && windows}
        {#if cli.inPath || (!cli.installed && cli.resolvedPath)}
          <QuietStatus label={t('ops.cli-windows-ready')} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-muted)" />
        {:else}
          <QuietStatus label={t(cli.installed ? 'ops.cli-windows-not-on-path' : 'ops.cli-missing')} dotColor="var(--sail-warning-ink)" textColor="var(--sail-ink-muted)" />
        {/if}
      {:else if loaded && cli.linked}
        <QuietStatus label={t('ops.cli-linked')} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-muted)" />
      {:else if loaded && cli.installed}
        <QuietStatus label={t('ops.cli-link-missing')} dotColor="var(--sail-warning-ink)" textColor="var(--sail-ink-muted)" />
      {:else if loaded}
        <QuietStatus label={t('ops.cli-missing')} dotColor="var(--sail-warning-ink)" textColor="var(--sail-ink-muted)" />
      {/if}
    {/snippet}
  </ListCardHeader>
  {#if windows && loaded && cli.installed && !cli.inPath}
    <div class="hint">
      <div class="col">
        <span class="lead">{t(cli.resolvedPath ? 'ops.cli-windows-shadowed' : 'ops.cli-windows-path-hint')}</span>
        {#if cli.resolvedPath}<span class="code mono">{cli.resolvedPath}</span>{/if}
      </div>
    </div>
  {:else if !windows && showHint}
    <div class="hint">
      <div class="col">
        <span class="lead">{t('ops.cli-path-missing')}</span>
        <span class="code mono">{hint}</span>
      </div>
      <Button size="sm" onclick={copyHint}>{t('ops.cli-copy-zsh')}</Button>
    </div>
  {/if}
</FlushCard>

<style>
  .hint { display: flex; align-items: center; width: 100%; gap: var(--sail-space-2); padding: var(--sail-space-4) var(--sail-space-5); }
  .col { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: var(--sail-space-1); }
  .lead { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .code { font-size: var(--sail-text-xs); color: var(--sail-ink-body); user-select: text; overflow-wrap: anywhere; }
</style>
