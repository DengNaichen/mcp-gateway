<script lang="ts">
  // renderClientVerifyModal: width 560, clipped surface, own header/footer padding.
  import { t } from '$lib/i18n'
  import { Button, CodeBlock, Modal } from '$lib/sail'
  import { toast } from '$lib/toast.svelte'
  let { open = $bindable(false), clientName, prompt }: { open?: boolean; clientName: string; prompt: string } = $props()

  const copied = () => toast(t('ops.copied-verify-prompt-for', clientName))
  function copyAndClose() {
    void navigator.clipboard?.writeText(prompt)
    copied()
    open = false
  }
</script>

<Modal bind:open width={560} padded={false}>
  <div class="head">
    <span class="title">{t('ops.verify-prompt-title', clientName)}</span>
    <Button size="sm" onclick={() => (open = false)}>{t('ops.close')}</Button>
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
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 16px 20px; border-bottom: 1px solid var(--sail-divider); }
  .title { font-size: 15px; font-weight: 700; color: var(--sail-ink-strong); }
  .body { display: flex; flex-direction: column; width: 100%; padding: 18px 20px; gap: 12px; overflow: auto; }
  .lead { font-size: 12.5px; line-height: 1.5; color: var(--sail-ink-muted); }
  .foot { display: flex; align-items: center; justify-content: flex-end; gap: 8px; width: 100%; }
</style>
