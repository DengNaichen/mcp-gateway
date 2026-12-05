<script lang="ts">
  // Text.TruncateMiddle: ellipsis in the middle, keeping the tail visible.
  let { text, title = '' }: { text: string; title?: string } = $props()
  const split = $derived(text.length > 28 ? text.length - 14 : text.length)
</script>

<span class="mt" title={title || text}>
  <span class="a">{text.slice(0, split)}</span><span class="b">{text.slice(split)}</span>
</span>

<style>
  .mt { display: flex; min-width: 0; max-width: 100%; white-space: nowrap; }
  .a { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .b { flex-shrink: 0; }
</style>
