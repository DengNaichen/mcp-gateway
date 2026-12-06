<script lang="ts">
  let { value = $bindable(''), placeholder = '' }: { value?: string; placeholder?: string } = $props()
</script>

<label class="field">
  <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8" /><path d="m21 21-4.3-4.3" /></svg>
  <input type="text" {placeholder} bind:value />
</label>

<style>
  .field { display: flex; align-items: center; width: 100%; height: 32px; padding: 0 10px; gap: 7px; border-radius: 6px; background: var(--sail-bg-control); border: 1px solid var(--sail-border); color: var(--sail-ink-faint); }
  .field:focus-within { border-color: var(--sail-accent); box-shadow: 0 0 0 2px var(--sail-accent-soft); }
  svg { flex-shrink: 0; }
  input { flex: 1 1 0; min-width: 0; height: 100%; padding: 0; border: 0; outline: none; background: transparent; font-size: 12.5px; color: var(--sail-ink-body); }
  input::placeholder { color: var(--sail-ink-faint); }
</style>
