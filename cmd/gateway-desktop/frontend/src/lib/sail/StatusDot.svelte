<script lang="ts">
  let { color }: { color: string } = $props()
</script>

<span class="dot" style:background={color}></span>

<style>
  .dot { display: inline-block; width: 6px; height: 6px; border-radius: var(--sail-radius-pill); flex-shrink: 0; }
</style>
