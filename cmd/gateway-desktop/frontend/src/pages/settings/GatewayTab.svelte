<script lang="ts">
  // settings.go renderGateway: MCP URL, listen address, data dir, CLI.
  import { copyWithToast } from '@mcp-gateway/ui/core/clipboard'
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import { Button } from '@mcp-gateway/ui/sail'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { setPreference, type DesktopInfo } from '$data/settings'
  import Group from './Group.svelte'
  import Row from './Row.svelte'
  import MonoValue from './MonoValue.svelte'

  let { info }: { info: DesktopInfo } = $props()

  function copyMcp() {
    void copyWithToast(info.mcpUrl, t('app.toast.mcp_endpoint_copied'))
  }
</script>

<Group title={t('settings.gateway.section')}>
  <Row first label={t('settings.gateway.mcp_url')}>
    {#snippet right()}
      <MonoValue value={info.mcpUrl} />
      <Button size="sm" onclick={copyMcp}>{t('settings.gateway.copy')}</Button>
    {/snippet}
  </Row>
  {#if info.listenAddr}
    <Row label={t('settings.gateway.listen')} hint={t('settings.gateway.listen_hint')}>
      {#snippet right()}<MonoValue value={info.listenAddr} />{/snippet}
    </Row>
  {/if}
  {#if info.dataDir}
    <Row label={t('settings.gateway.data_dir')} hint={t('settings.gateway.data_dir_hint')}>
      {#snippet right()}
        <MonoValue value={info.dataDir} />
        <Button size="sm" onclick={() => setPreference('reveal','').catch(e => toast(String(e),'danger'))}>{t('settings.gateway.reveal')}</Button>
      {/snippet}
    </Row>
  {/if}
  <Row label={t('settings.gateway.cli')}>
    {#snippet right()}<MonoValue value={info.cli} />{/snippet}
  </Row>
</Group>
