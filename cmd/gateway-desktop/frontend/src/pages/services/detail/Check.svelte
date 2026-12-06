<script lang="ts">
  // ui.Checkbox stand-in.
  let { checked = $bindable(false), label }: { checked?: boolean; label: string } = $props()
</script>

<label class="c">
  <input type="checkbox" bind:checked />
  <span>{label}</span>
</label>

<style>
  .c { display: inline-flex; align-items: center; gap: 7px; font-size: 12.5px; color: var(--sail-ink-body); cursor: pointer; }
  input { width: 15px; height: 15px; margin: 0; accent-color: var(--sail-accent); }
</style>
