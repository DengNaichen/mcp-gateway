<script lang="ts">
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { Button, CodeBlock, Modal } from '@mcp-gateway/ui/sail'

  let { open = $bindable(false), command, name }: { open?: boolean; command: string; name: string } = $props()
</script>

<Modal bind:open width={600} padded={false}>
  <div class="head">
    <span>{t('ops.gemini-setup-title')}</span>
    <Button size="sm" onclick={() => (open = false)}>{t('ops.close')}</Button>
  </div>
  <div class="body">
    <p>{t('ops.gemini-open-local-mcp')}</p>
    <p>{t('ops.gemini-paste-command', name)}</p>
    <CodeBlock title={t('ops.gemini-command')} code={command} />
    <p>{t('ops.gemini-test-connection', name)}</p>
    <p class="muted">{t('ops.gemini-scope-note')}</p>
  </div>
</Modal>

<style>
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: var(--sail-space-4) var(--sail-space-5);
    border-bottom: 1px solid var(--sail-divider);
    font-size: var(--sail-text-lg);
    font-weight: var(--sail-weight-semibold);
    letter-spacing: var(--sail-tracking-title);
    color: var(--sail-ink-strong);
  }
  .body { display: flex; flex-direction: column; padding: var(--sail-space-5); gap: var(--sail-space-3); overflow: auto; }
  p { margin: 0; font-size: var(--sail-text-sm); line-height: var(--sail-leading-normal); color: var(--sail-ink-strong); }
  .muted { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
</style>
