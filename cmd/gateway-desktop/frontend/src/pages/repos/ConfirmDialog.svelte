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
  .title { font-size: 16px; font-weight: 700; color: var(--sail-ink-strong); overflow-wrap: anywhere; }
  .body { font-size: 13px; line-height: 1.5; color: var(--sail-ink-body); overflow-wrap: anywhere; }
  .foot { display: flex; justify-content: flex-end; gap: 8px; }
</style>
