<script lang="ts">
  let { color }: { color: string } = $props()
</script>

<span class="dot" style:background={color}></span>

<style>
  .dot { display: inline-block; width: 6.5px; height: 6.5px; border-radius: 999px; flex-shrink: 0; }
</style>
