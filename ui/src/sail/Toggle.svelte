<script lang="ts">
  let { checked = $bindable(false), disabled = false, label = '', onchange }: { checked?: boolean; disabled?: boolean; label?: string; onchange?: (v: boolean) => void } = $props()
  function flip() {
    if (disabled) return
    const next = !checked
    if (onchange) onchange(next)
    else checked = next
  }
</script>

<button class="toggle" class:on={checked} type="button" role="switch" aria-checked={checked} aria-label={label || undefined} {disabled} onclick={flip}>
  <span class="knob"></span>
</button>

<style>
  .toggle {
    position: relative;
    width: 34px;
    height: 20px;
    padding: 0;
    border: 0;
    border-radius: var(--sail-radius-pill);
    background: var(--sail-bg-muted);
    flex-shrink: 0;
    transition:
      background-color var(--sail-duration-normal) var(--sail-ease),
      box-shadow var(--sail-duration-fast) var(--sail-ease);
  }
  .toggle.on { background: var(--sail-accent); }
  .toggle:disabled { opacity: 0.45; cursor: default; }
  .toggle:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .knob {
    position: absolute;
    top: 2px;
    left: 2px;
    width: 16px;
    height: 16px;
    border-radius: var(--sail-radius-pill);
    background: var(--sail-on-accent);
    box-shadow: var(--sail-control-shadow);
    transition: transform var(--sail-duration-normal) var(--sail-ease);
  }
  .on .knob { transform: translateX(14px); }
</style>
