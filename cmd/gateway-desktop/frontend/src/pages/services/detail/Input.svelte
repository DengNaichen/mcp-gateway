<script lang="ts">
  // ui.TextInput / ui.TextArea stand-in (SailTextInput look); mono = Font("monospace").
  let {
    value = $bindable(''), placeholder = '', label = '', type = 'text', disabled = false, mono = false,
    rows = 0, height = 0, size = 12.5,
  }: { value?: string; placeholder?: string; label?: string; type?: string; disabled?: boolean; mono?: boolean; rows?: number; height?: number; size?: number } = $props()
</script>

{#if height > 0 || rows > 0}
  <textarea class="f" class:mono style:font-size="{size}px" style:height="{height}px" {placeholder} aria-label={label || undefined} {disabled} bind:value spellcheck="false"></textarea>
{:else}
  <input class="f in" class:mono style:font-size="{size}px" {type} {placeholder} aria-label={label || undefined} {disabled} bind:value spellcheck="false" />
{/if}

<style>
  .f { width: 100%; padding: 0 10px; border-radius: 6px; background: var(--sail-bg-control); border: 1px solid var(--sail-border); color: var(--sail-ink-body); outline: none; resize: none; }
  .in { height: 32px; }
  textarea.f { padding: 8px 10px; line-height: 1.45; }
  .mono { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
  .f::placeholder { color: var(--sail-ink-faint); }
  .f:focus { border-color: var(--sail-accent); box-shadow: 0 0 0 2px var(--sail-accent-soft); }
  .f:disabled { opacity: 0.5; }
</style>
