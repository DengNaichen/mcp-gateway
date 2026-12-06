<script lang="ts">
  // ui.TextArea with Font("monospace").FontSize(12).Height(h).FillWidth().
  let { value = $bindable(''), placeholder = '', height = 84, mono = true }: { value?: string; placeholder?: string; height?: number; mono?: boolean } = $props()
</script>

<textarea class:mono bind:value {placeholder} style:height="{height}px"></textarea>

<style>
  textarea { width: 100%; padding: 8px 10px; resize: none; font-size: 12px; line-height: 1.45; border-radius: 6px; background: var(--sail-bg-control); border: 1px solid var(--sail-border); color: var(--sail-ink-body); outline: none; }
  textarea::placeholder { color: var(--sail-ink-faint); }
  textarea:focus { border-color: var(--sail-accent); box-shadow: 0 0 0 2px var(--sail-accent-soft); }
</style>
