<script lang="ts">
  import { t } from '$lib/i18n'
  import { Button, CodeBlock, Modal } from '$lib/sail'

  let { open = $bindable(false), endpoint, name }: { open?: boolean; endpoint: string; name: string } = $props()
  const command = $derived(`/usr/bin/env 'PATH=/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin' npx --yes mcp-remote@0.17.2 '${endpoint}?agent=gemini' --transport http-only`)
</script>

<Modal bind:open width={600} padded={false}>
  <div class="head">
    <span>{t('ops.gemini-setup-title')}</span>
    <Button size="sm" onclick={() => (open = false)}>{t('ops.close')}</Button>
  </div>
  <div class="body">
    <p class="muted">{t('ops.gemini-node-required')}</p>
    <p>{t('ops.gemini-open-local-mcp')}</p>
    <p>{t('ops.gemini-paste-command', name)}</p>
    <CodeBlock title={t('ops.gemini-command')} code={command} />
    <p>{t('ops.gemini-test-connection', name)}</p>
    <p class="muted">{t('ops.gemini-scope-note')}</p>
  </div>
</Modal>

<style>
  .head { display: flex; align-items: center; justify-content: space-between; padding: 16px 20px; border-bottom: 1px solid var(--sail-divider); font-size: 15px; font-weight: 700; color: var(--sail-ink-strong); }
  .body { display: flex; flex-direction: column; padding: 18px 20px; gap: 12px; overflow: auto; }
  p { margin: 0; font-size: 13px; line-height: 1.5; color: var(--sail-ink-strong); }
  .muted { font-size: 12.5px; color: var(--sail-ink-muted); }
</style>
