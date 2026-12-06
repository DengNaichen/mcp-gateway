<script lang="ts">
  let { checked = $bindable(false), disabled = false, label = '', onchange }: { checked?: boolean; disabled?: boolean; label?: string; onchange?: (v: boolean) => void } = $props()
  function flip() {
    checked = !checked
    onchange?.(checked)
  }
</script>

<button class="toggle" class:on={checked} type="button" role="switch" aria-checked={checked} aria-label={label || undefined} {disabled} onclick={flip}>
  <span class="knob"></span>
</button>

<style>
  .toggle { position: relative; width: 34px; height: 20px; padding: 0; border: 0; border-radius: 999px; background: var(--sail-bg-muted); flex-shrink: 0; transition: background 0.15s; }
  .toggle.on { background: var(--sail-accent); }
  .toggle:disabled { opacity: 0.5; cursor: default; }
  .toggle:focus-visible { outline: 2px solid var(--sail-accent); outline-offset: 2px; }
  .knob { position: absolute; top: 2px; left: 2px; width: 16px; height: 16px; border-radius: 999px; background: var(--sail-on-accent); box-shadow: var(--sail-control-shadow); transition: transform 0.15s; }
  .on .knob { transform: translateX(14px); }
</style>
