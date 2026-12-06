<script lang="ts">
  let { value = $bindable(''), placeholder = '', type = 'text', disabled = false, oninput }: { value?: string; placeholder?: string; type?: string; disabled?: boolean; oninput?: (e: Event) => void } = $props()
</script>

<input class="input" {type} {placeholder} {disabled} bind:value {oninput} />

<style>
  .input { width: 100%; height: 32px; padding: 0 10px; font-size: 12.5px; border-radius: 6px; background: var(--sail-bg-control); border: 1px solid var(--sail-border); color: var(--sail-ink-body); outline: none; }
  .input::placeholder { color: var(--sail-ink-faint); }
  .input:focus { border-color: var(--sail-accent); box-shadow: 0 0 0 2px var(--sail-accent-soft); }
  .input:disabled { opacity: 0.5; }
</style>
