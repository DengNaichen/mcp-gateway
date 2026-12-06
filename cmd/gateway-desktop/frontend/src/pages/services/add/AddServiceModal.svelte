<script lang="ts">
  // RenderAddServiceModal: 680px dialog, tabs, scrolling body (max 460), footer.
  import { t } from '$lib/i18n'
  import { AlertBox, Button, Checkbox, Modal, Segmented, Select, TextArea, TextInput } from '$lib/sail'
  import { scenario } from '$data/scenario.svelte'
  import {
    TAB_CLI, add, applyGHPreset, parsePasteJSON, protoSSE, protoStreamable, resetForm, submit,
  } from './state.svelte'

  const tabs = $derived([
    t('services.add.tab_stdio'), t('services.add.tab_remote'), t('services.add.tab_openapi'), t('services.add.tab_paste'),
  ])
  const protoOptions = $derived([protoStreamable(), protoSSE()])
  const pastePlaceholder = '{\n  "mcpServers": {\n    "github": {\n      "type": "http",\n      "url": "https://api.githubcopilot.com/mcp/"\n    }\n  }\n}'
</script>

{#snippet label(text: string)}
  <span class="lbl">{text}</span>
{/snippet}

{#snippet identity(prefix: string)}
  <div class="row">
    <div class="col">{@render label(t('services.field.name_required'))}<TextInput bind:value={add.name} /></div>
    <div class="col">{@render label(t('services.field.service_id'))}<TextInput mono bind:value={add.id} placeholder={t('services.add.id_placeholder')} /></div>
  </div>
  <div class="col">{@render label(t('services.field.description'))}<TextInput bind:value={add.description} /></div>
{/snippet}

<Modal bind:open={add.show} width={680}>
  <div class="head">
    <span class="title">{t('services.action.add')}</span>
    <Button size="sm" onclick={() => (add.show = false)}>{t('common.close')}</Button>
  </div>

  {#if add.tab === TAB_CLI}
    <div class="head">
      <div class="cli-title">
        <span class="cli-name">{t('services.cli.preset_title')}</span>
        <span class="cli-tag">CLI</span>
      </div>
      <Button size="sm" disabled={add.busy} onclick={() => { add.tab = 0; add.errMsg = '' }}>{t('services.cli.other_methods')}</Button>
    </div>
  {:else}
    <div class="fill-seg"><Segmented options={tabs} bind:value={add.tab} /></div>
  {/if}

  {#if add.errMsg}
    <AlertBox tone="danger" title={t('services.add.error_title')} detail={add.errMsg} />
  {/if}

  <div class="scroll">
    {#if add.tab === 0}
      <div class="preset">
        <span class="preset-hint">{t('services.cli.preset_hint')}</span>
        <Button size="sm" onclick={applyGHPreset}>{t('services.cli.preset_button')}</Button>
      </div>
      {@render identity('stdio')}
      <div class="row">
        <div class="col">{@render label(t('services.field.command_required'))}<TextInput mono bind:value={add.command} placeholder={t('services.add.command_placeholder')} /></div>
        <div class="col">{@render label(t('services.field.workdir'))}<TextInput mono bind:value={add.workDir} /></div>
      </div>
      <div class="col">{@render label(t('services.field.args'))}<TextArea mono minHeight={84} bind:value={add.argsText} placeholder={'["-y", "@modelcontextprotocol/server-filesystem", "/tmp"]'} /></div>
      <div class="col">
        <div class="between">{@render label(t('services.field.env'))}<span class="hint">{t('services.add.env_only')}</span></div>
        <TextArea mono minHeight={84} bind:value={add.envText} placeholder={'{"SERVICE_API_KEY": "${SERVICE_API_KEY}"}'} />
      </div>
    {:else if add.tab === 1}
      {@render identity('remote')}
      <div class="row">
        <div class="col" style:flex="2">{@render label(t('services.field.endpoint_required'))}<TextInput mono bind:value={add.endpoint} placeholder="https://api.example.com/mcp" /></div>
        <div class="col fill-sel">{@render label(t('common.protocol'))}<Select options={protoOptions} bind:value={add.remoteProto} /></div>
      </div>
      <div class="col">
        <div class="between">{@render label(t('services.field.headers'))}<span class="hint">{t('services.add.env_only')}</span></div>
        <TextArea mono minHeight={96} bind:value={add.headersText} placeholder={'{"Authorization": "Bearer ${SERVICE_TOKEN}"}'} />
      </div>
      <div class="check-row">
        <Checkbox bind:checked={add.remoteOAuth} text={t('services.add.remote_oauth')} />
        {#if add.remoteOAuth}<span class="hint">{t('services.add.remote_oauth_hint')}</span>{/if}
      </div>
    {:else if add.tab === 2}
      {@render identity('openapi')}
      <div class="row">
        <div class="col">{@render label('API Base URL *')}<TextInput mono bind:value={add.openAPIBaseURL} placeholder="https://api.internal.example/v1" /></div>
        <div class="col">{@render label(t('services.add.doc_url'))}<TextInput mono bind:value={add.openAPISpecURL} placeholder="https://api.internal.example/openapi.json" /></div>
      </div>
      <div class="col">{@render label('OpenAPI JSON / YAML')}<TextArea mono minHeight={132} bind:value={add.openAPISpecText} placeholder="openapi: 3.0.3 ..." /></div>
      <div class="row">
        <div class="col">{@render label(t('services.add.filter_operations'))}<TextInput mono bind:value={add.openAPIOpsText} placeholder={t('services.add.filter_placeholder')} /></div>
        <div class="col">{@render label(t('services.field.headers'))}<TextInput mono bind:value={add.openAPIHeaders} placeholder={'{"Authorization": "Bearer ${API_TOKEN}"}'} /></div>
      </div>
    {:else if add.tab === TAB_CLI}
      <span class="note">{t('services.cli.preset_note')}</span>
      {@render identity('cli')}
      <div class="row">
        <div class="col">{@render label(t('services.cli.command_label'))}<TextInput mono bind:value={add.cliCommand} placeholder="gh  /  /opt/homebrew/bin/gh" /></div>
        <div class="col">{@render label(t('services.cli.sha_label'))}<TextInput mono bind:value={add.cliSHA} placeholder={t('services.cli.sha_placeholder')} /></div>
      </div>
      <div class="col">
        <div class="between"><span class="lbl mono">GH_TOKEN</span><span class="hint">{t('services.cli.token_hint')}</span></div>
        <TextInput type="password" bind:value={add.cliToken} placeholder={t('services.cli.token_placeholder')} />
      </div>
    {:else}
      <div class="col">
        {@render label(t('services.add.paste_label'))}
        <TextArea mono minHeight={220} bind:value={add.pasteText} placeholder={pastePlaceholder} />
      </div>
    {/if}
  </div>

  <div class="foot">
    <Button disabled={add.busy} onclick={resetForm}>{t('services.add.clear_form')}</Button>
    <div class="acts">
      <Button disabled={add.busy} onclick={() => (add.show = false)}>{t('common.cancel')}</Button>
      {#if add.tab === 0 || add.tab === 1}
        <Button variant="primary" disabled={add.busy} onclick={() => submit(scenario())}>{add.busy ? t('common.connecting') : t('services.add.connect_and_read')}</Button>
      {:else if add.tab === 2}
        <Button variant="primary" disabled={add.busy} onclick={() => submit(scenario())}>{add.busy ? t('common.importing') : t('services.add.import_openapi')}</Button>
      {:else if add.tab === TAB_CLI}
        <Button variant="primary" disabled={add.busy} onclick={() => submit(scenario())}>{add.busy ? t('services.cli.registering') : t('services.cli.register')}</Button>
      {:else}
        <Button variant="primary" disabled={!add.pasteText.trim()} onclick={parsePasteJSON}>{t('services.add.parse_into_form')}</Button>
      {/if}
    </div>
  </div>
</Modal>

<style>
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-3); flex-shrink: 0; }
  .title { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); }
  .cli-title { display: flex; align-items: center; gap: var(--sail-space-2); min-width: 0; }
  .cli-name { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-semibold); color: var(--sail-ink-strong); white-space: nowrap; }
  .cli-tag { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); }
  .fill-seg { flex-shrink: 0; }
  .fill-seg :global(.seg) { display: flex; width: 100%; }
  .fill-seg :global(.opt) { flex: 1 1 0; }
  .scroll { display: flex; flex-direction: column; gap: var(--sail-space-3); flex: 1 1 auto; width: 100%; max-height: 460px; overflow-y: auto; min-height: 0; }
  .row { display: flex; gap: var(--sail-space-3); width: 100%; }
  .col { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: var(--sail-space-1_5); }
  .between { display: flex; align-items: baseline; justify-content: space-between; width: 100%; }
  .lbl { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-body); }
  .lbl.mono { font-size: var(--sail-text-xs); }
  .hint { font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); }
  .note { font-size: var(--sail-text-xs); line-height: var(--sail-leading-normal); color: var(--sail-ink-muted); }
  .fill-sel :global(span.wrap), .fill-sel :global(.wrap) { display: flex; width: 100%; }
  .preset { display: flex; align-items: center; justify-content: space-between; gap: var(--sail-space-2); width: 100%; padding: var(--sail-space-2) var(--sail-space-3); border-radius: var(--sail-radius-md); background: var(--sail-bg-subtle); border: 1px solid var(--sail-divider); }
  .preset-hint { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .check-row { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sail-space-3); width: 100%; }
  .foot { display: flex; align-items: center; justify-content: space-between; width: 100%; padding-top: var(--sail-space-3); border-top: 1px solid var(--sail-divider); flex-shrink: 0; }
  .acts { display: flex; align-items: center; gap: var(--sail-space-2); }
</style>
