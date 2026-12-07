<script lang="ts">
  // renderClientVerifyModal: width 560, clipped surface, own header/footer padding.
  import { copyWithToast } from '@mcp-gateway/ui/core/clipboard'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { Button, CodeBlock, Modal } from '@mcp-gateway/ui/sail'
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  let { open = $bindable(false), clientName, prompt }: { open?: boolean; clientName: string; prompt: string } = $props()

  const copied = () => toast(t('ops.copied-verify-prompt-for', clientName))
  async function copyAndClose() {
    if (await copyWithToast(prompt, t('ops.copied-verify-prompt-for', clientName))) {
      open = false
    }
  }
</script>

<Modal bind:open width={560} padded={false}>
  <div class="head">
    <span class="title">{t('ops.verify-prompt-title', clientName)}</span>
  </div>
  <div class="body">
    <span class="lead">{t('ops.verify-prompt-body')}</span>
    <CodeBlock title="VERIFICATION PROMPT" code={prompt} onCopied={copied} />
    <div class="foot">
      <Button onclick={() => (open = false)}>{t('ops.close')}</Button>
      <Button variant="primary" onclick={copyAndClose}>{t('ops.copy-and-close')}</Button>
    </div>
  </div>
</Modal>

<style>
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: var(--sail-space-4) var(--sail-space-5); border-bottom: 1px solid var(--sail-divider); }
  .title { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); }
  .body { display: flex; flex-direction: column; width: 100%; padding: var(--sail-space-5); gap: var(--sail-space-3); overflow: auto; }
  .lead { font-size: var(--sail-text-sm); line-height: var(--sail-leading-normal); color: var(--sail-ink-muted); }
  .foot { display: flex; align-items: center; justify-content: flex-end; gap: var(--sail-space-2); width: 100%; }
</style>
