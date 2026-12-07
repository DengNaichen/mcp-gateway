<script lang="ts">
  import { copyText } from '../core/clipboard.js'
  import { t } from '../core/i18n.js'
  import { toast as showToast } from '../core/toast.svelte.js'
  let { title = '', code, onCopied }: { title?: string; code: string; onCopied?: () => void } = $props()
  let copied = $state(false)

  async function copy() {
    const ok = await copyText(code)
    if (!ok) {
      showToast(t('common.copy_failed'), 'danger')
      return
    }
    if (onCopied) onCopied()
    else {
      copied = true
      setTimeout(() => (copied = false), 1600)
    }
  }
</script>

<div class="code">
  <div class="head">
    <span class="title mono">{title || 'JSON'}</span>
    <button class="copy" type="button" onclick={copy}>{copied ? t('theme.copied') : t('common.copy')}</button>
  </div>
  <div class="scroll"><pre>{code}</pre></div>
</div>

<style>
  .code {
    display: flex;
    flex-direction: column;
    width: 100%;
    border-radius: var(--sail-radius-md);
    background: var(--sail-navy-bg);
    border: 1px solid var(--sail-navy-border);
    overflow: hidden;
  }
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: var(--sail-space-2) var(--sail-space-3);
    background: var(--sail-navy-header);
    border-bottom: 1px solid var(--sail-navy-border);
  }
  .title {
    font-size: var(--sail-text-2xs);
    font-weight: var(--sail-weight-medium);
    letter-spacing: var(--sail-tracking-eyebrow);
    color: var(--sail-navy-muted);
  }
  .copy {
    padding: var(--sail-space-1) var(--sail-space-2);
    border-radius: var(--sail-radius-xs);
    background: var(--sail-navy-control);
    border: 1px solid var(--sail-navy-border);
    font-size: var(--sail-text-2xs);
    font-weight: var(--sail-weight-medium);
    line-height: var(--sail-leading-none);
    color: var(--sail-navy-text);
    white-space: nowrap;
    transition: background-color var(--sail-duration-fast) var(--sail-ease);
  }
  .copy:hover { background: var(--sail-navy-control-hover); }
  .scroll { max-height: 300px; overflow: auto; padding: var(--sail-space-3) var(--sail-space-4); }
  .scroll::-webkit-scrollbar-thumb { background-color: color-mix(in srgb, var(--sail-navy-muted) 26%, transparent); }
  .scroll:hover::-webkit-scrollbar-thumb { background-color: color-mix(in srgb, var(--sail-navy-muted) 42%, transparent); }
  .scroll::-webkit-scrollbar-thumb:hover { background-color: color-mix(in srgb, var(--sail-navy-muted) 58%, transparent); }
  .scroll::-webkit-scrollbar-thumb:active { background-color: color-mix(in srgb, var(--sail-navy-muted) 74%, transparent); }
  pre {
    margin: 0;
    font-size: var(--sail-text-xs);
    line-height: var(--sail-leading-relaxed);
    color: var(--sail-navy-text);
    user-select: text;
    white-space: pre;
  }
</style>
