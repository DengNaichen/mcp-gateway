<script lang="ts">
  // ui.AlertDialog: title, body, cancel + destructive confirm.
  import { Button, Modal } from '$lib/sail'
  let { open = $bindable(false), title, body, cancelLabel, confirmLabel, onconfirm }: { open?: boolean; title: string; body: string; cancelLabel: string; confirmLabel: string; onconfirm: () => void } = $props()
</script>

<Modal bind:open width={440}>
  <span class="title">{title}</span>
  <span class="body">{body}</span>
  <div class="foot">
    <Button onclick={() => (open = false)}>{cancelLabel}</Button>
    <Button variant="danger" size="md" onclick={() => { open = false; onconfirm() }}>{confirmLabel}</Button>
  </div>
</Modal>

<style>
  .title { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); overflow-wrap: anywhere; }
  .body { font-size: var(--sail-text-sm); line-height: var(--sail-leading-normal); color: var(--sail-ink-body); overflow-wrap: anywhere; }
  .foot { display: flex; justify-content: flex-end; gap: var(--sail-space-2); }
</style>
