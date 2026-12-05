<script lang="ts">
  // RenderAddServiceModal: 680px dialog, tabs, scrolling body (max 460), footer.
  import { t } from '$lib/i18n'
  import { AlertBox, Button, Modal, Segmented, Select, TextInput } from '$lib/sail'
  import { scenario } from '$lib/mock/scenario.svelte'
  import TextArea from './TextArea.svelte'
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
    <div class="col mono-in">{@render label(t('services.field.service_id'))}<TextInput bind:value={add.id} placeholder={t('services.add.id_placeholder')} /></div>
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
        <div class="col mono-in">{@render label(t('services.field.command_required'))}<TextInput bind:value={add.command} placeholder={t('services.add.command_placeholder')} /></div>
        <div class="col mono-in">{@render label(t('services.field.workdir'))}<TextInput bind:value={add.workDir} /></div>
      </div>
      <div class="col">{@render label(t('services.field.args'))}<TextArea bind:value={add.argsText} height={84} placeholder={'["-y", "@modelcontextprotocol/server-filesystem", "/tmp"]'} /></div>
      <div class="col">
        <div class="between">{@render label(t('services.field.env'))}<span class="hint">{t('services.add.env_only')}</span></div>
        <TextArea bind:value={add.envText} height={84} placeholder={'{"SERVICE_API_KEY": "${SERVICE_API_KEY}"}'} />
      </div>
    {:else if add.tab === 1}
      {@render identity('remote')}
      <div class="row">
        <div class="col mono-in" style:flex="2">{@render label(t('services.field.endpoint_required'))}<TextInput bind:value={add.endpoint} placeholder="https://api.example.com/mcp" /></div>
        <div class="col fill-sel">{@render label(t('common.protocol'))}<Select options={protoOptions} bind:value={add.remoteProto} /></div>
      </div>
      <div class="col">
        <div class="between">{@render label(t('services.field.headers'))}<span class="hint">{t('services.add.env_only')}</span></div>
        <TextArea bind:value={add.headersText} height={96} placeholder={'{"Authorization": "Bearer ${SERVICE_TOKEN}"}'} />
      </div>
      <div class="check-row">
        <label class="check"><input type="checkbox" bind:checked={add.remoteOAuth} /><span>{t('services.add.remote_oauth')}</span></label>
        {#if add.remoteOAuth}<span class="hint">{t('services.add.remote_oauth_hint')}</span>{/if}
      </div>
    {:else if add.tab === 2}
      {@render identity('openapi')}
      <div class="row">
        <div class="col mono-in">{@render label('API Base URL *')}<TextInput bind:value={add.openAPIBaseURL} placeholder="https://api.internal.example/v1" /></div>
        <div class="col mono-in">{@render label(t('services.add.doc_url'))}<TextInput bind:value={add.openAPISpecURL} placeholder="https://api.internal.example/openapi.json" /></div>
      </div>
      <div class="col">{@render label('OpenAPI JSON / YAML')}<TextArea bind:value={add.openAPISpecText} height={132} placeholder="openapi: 3.0.3 ..." /></div>
      <div class="row">
        <div class="col mono-in">{@render label(t('services.add.filter_operations'))}<TextInput bind:value={add.openAPIOpsText} placeholder={t('services.add.filter_placeholder')} /></div>
        <div class="col mono-in">{@render label(t('services.field.headers'))}<TextInput bind:value={add.openAPIHeaders} placeholder={'{"Authorization": "Bearer ${API_TOKEN}"}'} /></div>
      </div>
    {:else if add.tab === TAB_CLI}
      <span class="note">{t('services.cli.preset_note')}</span>
      {@render identity('cli')}
      <div class="row">
        <div class="col mono-in">{@render label(t('services.cli.command_label'))}<TextInput bind:value={add.cliCommand} placeholder="gh  /  /opt/homebrew/bin/gh" /></div>
        <div class="col mono-in">{@render label(t('services.cli.sha_label'))}<TextInput bind:value={add.cliSHA} placeholder={t('services.cli.sha_placeholder')} /></div>
      </div>
      <div class="col">
        <div class="between"><span class="lbl mono">GH_TOKEN</span><span class="hint">{t('services.cli.token_hint')}</span></div>
        <TextInput type="password" bind:value={add.cliToken} placeholder={t('services.cli.token_placeholder')} />
      </div>
    {:else}
      <div class="col">
        {@render label(t('services.add.paste_label'))}
        <TextArea bind:value={add.pasteText} height={220} placeholder={pastePlaceholder} />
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
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 10px; flex-shrink: 0; }
  .title { font-size: 17px; font-weight: 700; color: var(--sail-ink-strong); }
  .cli-title { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .cli-name { font-size: 13.5px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; }
  .cli-tag { font-size: 11.5px; color: var(--sail-ink-faint); }
  .fill-seg { flex-shrink: 0; }
  .fill-seg :global(.seg) { display: flex; width: 100%; }
  .fill-seg :global(.opt) { flex: 1 1 0; }
  .scroll { display: flex; flex-direction: column; gap: 12px; flex: 1 1 auto; width: 100%; max-height: 460px; overflow-y: auto; min-height: 0; }
  .row { display: flex; gap: 12px; width: 100%; }
  .col { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 5px; }
  .between { display: flex; align-items: baseline; justify-content: space-between; width: 100%; }
  .lbl { font-size: 12.5px; font-weight: 600; color: var(--sail-ink-body); }
  .lbl.mono { font-size: 12.5px; }
  .hint { font-size: 11.5px; color: var(--sail-ink-muted); }
  .note { font-size: 12px; line-height: 1.45; color: var(--sail-ink-muted); }
  .mono-in :global(input) { font-family: "SF Mono", ui-monospace, Menlo, monospace; }
  .fill-sel :global(span.wrap), .fill-sel :global(.wrap) { display: flex; width: 100%; }
  .preset { display: flex; align-items: center; justify-content: space-between; gap: 8px; width: 100%; padding: 8px 12px; border-radius: 7px; background: var(--sail-bg-subtle); }
  .preset-hint { font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .check-row { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; width: 100%; }
  .check { display: inline-flex; align-items: center; gap: 8px; font-size: 12.5px; color: var(--sail-ink-body); cursor: pointer; }
  .check input { accent-color: var(--sail-accent); margin: 0; }
  .foot { display: flex; align-items: center; justify-content: space-between; width: 100%; padding-top: 8px; border-top: 1px solid var(--sail-border); flex-shrink: 0; }
  .acts { display: flex; align-items: center; gap: 8px; }
</style>
