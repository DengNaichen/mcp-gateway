<script lang="ts">
  // RenderClientCLI (clients_cli.go): bundled CLI status card (non-Windows branch).
  import { t } from '$lib/i18n'
  import type { ClientCli } from '$lib/mock/clients'
  import { Button, FlushCard, ListCardHeader, QuietStatus } from '$lib/sail'
  import { toast } from '$lib/toast.svelte'

  let { cli }: { cli: ClientCli } = $props()
  // LocalBinHint
  const hint = `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc`
  const showHint = $derived(cli.linked && cli.loginPath !== '' && !cli.inPath)

  function copyHint() {
    void navigator.clipboard?.writeText(hint)
    toast(t('theme.copied'))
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
  .hint { display: flex; align-items: center; width: 100%; gap: 8px; padding: 14px 20px; }
  .col { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 4px; }
  .lead { font-size: 12px; color: var(--sail-ink-muted); }
  .code { font-size: 12px; color: var(--sail-ink-body); user-select: text; overflow-wrap: anywhere; }
</style>
