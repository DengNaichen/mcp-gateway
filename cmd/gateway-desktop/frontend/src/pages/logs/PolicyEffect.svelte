<script lang="ts">
  // theme.PolicyEffectBadge: deny danger badge, approve warning badge, allow quiet status.
  import { Badge, QuietStatus } from '@mcp-gateway/ui/sail'
  let { effect }: { effect: string } = $props()
</script>

{#if effect === 'deny'}
  <Badge tone="danger" label="deny" />
{:else if effect === 'approve'}
  <Badge tone="warning" label="approve" />
{:else if effect === 'allow'}
  <QuietStatus label="allow" dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-strong)" />
{:else if effect}
  <Badge tone="neutral" label={effect} />
{/if}
