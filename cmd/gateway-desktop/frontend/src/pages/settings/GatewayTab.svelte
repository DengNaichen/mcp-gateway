<script lang="ts">
  // settings.go renderGateway: MCP URL, listen address, data dir, CLI.
  import { copyWithToast } from '$lib/clipboard'
  import { toast } from '$lib/toast.svelte'
  import { Button } from '$lib/sail'
  import { t } from '$lib/i18n'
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
