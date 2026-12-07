<script lang="ts">
  let { size = 14, label = '' }: { size?: number; label?: string } = $props()
</script>

<span class="spin" style:width="{size}px" style:height="{size}px" role={label ? 'status' : undefined} aria-label={label || undefined}></span>

<style>
  .spin {
    display: inline-block;
    border-radius: var(--sail-radius-pill);
    border: 2px solid var(--sail-border);
    border-top-color: var(--sail-accent);
    animation: spin 0.8s linear infinite;
    flex-shrink: 0;
  }
  @keyframes spin { to { transform: rotate(360deg); } }
</style>
