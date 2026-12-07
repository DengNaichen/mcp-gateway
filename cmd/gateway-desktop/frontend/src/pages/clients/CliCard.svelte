<script lang="ts">
  // RenderClientCLI (clients_cli.go): bundled CLI status card (non-Windows branch).
  import { t } from '@mcp-gateway/ui/core/i18n'
  import type { ClientCli } from '$data/clients'
  import { copyWithToast } from '@mcp-gateway/ui/core/clipboard'
  import { Button, FlushCard, ListCardHeader, QuietStatus } from '@mcp-gateway/ui/sail'

  let { cli }: { cli: ClientCli } = $props()
  // LocalBinHint
  const hint = `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc`
  const showHint = $derived(cli.linked && cli.loginPath !== '' && !cli.inPath)

  function copyHint() {
    void copyWithToast(hint, t('theme.copied'))
  }
</script>

<FlushCard>
  <ListCardHeader title={cli.name} note={`~/${cli.relPath}`}>
    {#snippet right()}
      {#if cli.linked}
        <QuietStatus label={t('ops.cli-linked')} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-muted)" />
      {:else if cli.installed}
        <QuietStatus label={t('ops.cli-link-missing')} dotColor="var(--sail-warning-ink)" textColor="var(--sail-ink-muted)" />
      {:else}
        <QuietStatus label={t('ops.cli-missing')} dotColor="var(--sail-warning-ink)" textColor="var(--sail-ink-muted)" />
      {/if}
    {/snippet}
  </ListCardHeader>
  {#if showHint}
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
