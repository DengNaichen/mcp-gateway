<script lang="ts">
  // ui.AlertDialog: title, body, cancel + destructive confirm.
  import { Button, Modal } from '@mcp-gateway/ui/sail'
  let {
    open = $bindable(false),
    title,
    body,
    cancelLabel,
    confirmLabel,
    onconfirm,
    oncancel,
  }: {
    open?: boolean
    title: string
    body: string
    cancelLabel: string
    confirmLabel: string
    onconfirm: () => void | Promise<void>
    oncancel?: () => void
  } = $props()

  let confirming = $state(false)

  function cancel() {
    if (confirming) return
    open = false
    oncancel?.()
  }

  async function confirm() {
    if (confirming) return
    confirming = true
    try {
      await onconfirm()
      open = false
    } finally {
      confirming = false
    }
  }
</script>

<Modal bind:open width={440} onclose={oncancel}>
  <span class="title">{title}</span>
  <span class="body">{body}</span>
  <div class="foot">
    <Button disabled={confirming} onclick={cancel}>{cancelLabel}</Button>
    <Button variant="danger" size="md" disabled={confirming} onclick={confirm}>{confirmLabel}</Button>
  </div>
</Modal>

<style>
  .title { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); overflow-wrap: anywhere; }
  .body { font-size: var(--sail-text-sm); line-height: var(--sail-leading-normal); color: var(--sail-ink-body); overflow-wrap: anywhere; }
  .foot { display: flex; justify-content: flex-end; gap: var(--sail-space-2); }
</style>
