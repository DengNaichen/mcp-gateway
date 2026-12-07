<script lang="ts">
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { Button } from '@mcp-gateway/ui/sail'
  import { ServiceRow } from '@mcp-gateway/ui/views/services'
  import { scenario } from '$data/scenario.svelte'
  import { rowAction } from '../readiness'
  import { cliDigestShort, isCli, serverTargetText } from './format'
  import { ls, runRowAction, type ListRow } from './model.svelte'
  import RegistryIcon from '$lib/RegistryIcon.svelte'

  let { row, noDivider }: { row: ListRow; noDivider: boolean } = $props()
  const s = $derived(row.server)
  const r = $derived(row.readiness)
  const eff = $derived(row.eff)
  const counts = $derived.by(() => {
    const enabled = eff.tools.filter((x) => x.enabled)
    const readOnly = enabled.filter((x) => x.read_only).length
    return { total: eff.tools.length, enabled: enabled.length, writable: enabled.length - readOnly }
  })
  const act = $derived(rowAction(r))
  const rowBusy = $derived(ls.busyKey === `row:${s.id}`)
  const target = $derived(serverTargetText(s))
  function open() {
    route.go(`/app/services/${s.id}`)
  }
  function fix(e: MouseEvent) {
    e.stopPropagation()
    runRowAction(scenario(), row, act.action, () => route.go(`/app/services/${s.id}/config`))
  }
</script>

<ServiceRow row={{ name: s.name, enabled: s.enabled, description: s.description, target, showTarget: isCli(s), counts,
  readiness: { kind: r.kind, missingVars: r.missingVars, supportsOAuth: !!r.oauthUpgrade, badgeTone: r.badgeTone, badgeLabel: r.badgeLabel, rowSummary: r.rowSummary } }} {noDivider} onopen={open}>
  {#snippet icon()}
    <RegistryIcon id={s.id} name={s.name} glyph={s.id === 'billing-api' ? 'server' : undefined}
      dotColor={r.dotColor} disabled={!s.enabled} />
  {/snippet}
  {#snippet identity()}
    {#if isCli(s) && s.command_sha256}
      <span class="sha mono" title={s.command_sha256.toLowerCase()}>sha256:{cliDigestShort(s.command_sha256)}</span>
    {/if}
  {/snippet}
  {#snippet actions()}
    {#if act.action !== 'none'}
      <Button size="sm" loading={rowBusy} onclick={fix}>{act.label}</Button>
    {/if}
  {/snippet}
</ServiceRow>

<style>
  .sha { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); white-space: nowrap; flex-shrink: 0; }
</style>
