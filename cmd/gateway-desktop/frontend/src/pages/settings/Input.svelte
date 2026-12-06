<script lang="ts">
  // SailTextInput with the optional monospace font / fixed width the profile dialog uses.
  let { value = $bindable(''), placeholder = '', type = 'text', disabled = false, mono = false, width, oninput }: {
    value?: string; placeholder?: string; type?: string; disabled?: boolean; mono?: boolean; width?: number; oninput?: () => void
  } = $props()
</script>

<input class="input" class:mono {type} {placeholder} {disabled} bind:value {oninput} style:width={width ? `${width}px` : undefined} style:flex={width ? 'none' : '1 1 0'} autocomplete="off" spellcheck="false" />

<style>
  .input { min-width: 0; height: 32px; padding: 0 10px; font-size: 12.5px; border-radius: 6px; background: var(--sail-bg-control); border: 1px solid var(--sail-border); color: var(--sail-ink-body); outline: none; }
  .input.mono { font-family: "SF Mono", ui-monospace, Menlo, monospace; }
  .input::placeholder { color: var(--sail-ink-faint); }
  .input:focus { border-color: var(--sail-accent); box-shadow: 0 0 0 2px var(--sail-accent-soft); }
  .input:disabled { opacity: 0.5; }
</style>
