<script lang="ts">
  import { t } from '$lib/i18n'
  import { inlineSpans, parseStructuredDescription, type Span } from '$lib/description'
  import Icon from '$lib/Icon.svelte'

  let { raw }: { raw: string } = $props()
  const trimmed = $derived(raw.trim())
  const parsed = $derived(parseStructuredDescription(trimmed))
  let rawOpen = $state(false)
</script>

{#snippet rich(text: string, cls: string)}
  <p class="rich {cls}">{#each inlineSpans(text) as s, i (i)}{#if s.kind === 'code'}<code>{s.text}</code>{:else if s.kind === 'bold'}<b>{s.text}</b>{:else}{s.text}{/if}{/each}</p>
{/snippet}

{#if trimmed === ''}
  <span class="none">{t('theme.no_description')}</span>
{:else}
  <div class="detail">
    {#if parsed.lead}{@render rich(parsed.lead, 'lead')}{/if}
    {#each parsed.paragraphs.slice(0, 2) as p, i (i)}{@render rich(p, 'para')}{/each}

    {#if parsed.bullets.length > 0}
      <div class="bullets">
        {#each parsed.bullets.slice(0, 6) as b, i (i)}
          <div class="bullet"><span class="b"></span>{@render rich(b, 'item')}</div>
        {/each}
      </div>
    {/if}

    {#if parsed.params.length > 0}
      <div class="params">
        <span class="ptitle">{t('theme.parameters')}</span>
        {#each parsed.params.slice(0, 6) as p (p.name)}
          <div class="param">
            <span class="pname mono">{p.name}{p.type ? ` (${p.type})` : ''}</span>
            <span class="pdesc">{p.desc}</span>
          </div>
        {/each}
      </div>
    {/if}

    {#if parsed.hasMoreRaw}
      <button class="toggle" type="button" onclick={() => (rawOpen = !rawOpen)}>
        <span class="chev" class:open={rawOpen}><Icon name="chevronRight" size={12} /></span>
        <span>{rawOpen ? t('theme.collapse_raw') : t('theme.expand_raw')}</span>
      </button>
      {#if rawOpen}<div class="raw"><pre>{trimmed}</pre></div>{/if}
    {/if}
  </div>
{/if}

<style>
  .none { font-size: 12.5px; color: var(--sail-ink-faint); }
  .detail { display: flex; flex-direction: column; width: 100%; gap: 10px; }
  .rich { margin: 0; user-select: text; overflow-wrap: anywhere; }
  .rich.lead { font-size: 13px; line-height: 1.55; color: var(--sail-ink-strong); }
  .rich.para { font-size: 12.5px; line-height: 1.55; color: var(--sail-ink-body); }
  .rich.item { font-size: 12.5px; line-height: 1.5; color: var(--sail-ink-body); flex: 1 1 0; min-width: 0; }
  .rich b { font-weight: 600; color: var(--sail-ink-strong); }
  .rich code { font-size: 11.5px; padding: 1px 4px; border-radius: 4px; background: var(--sail-bg-muted); color: var(--sail-ink-strong); }
  .bullets { display: flex; flex-direction: column; width: 100%; gap: 6px; padding: 2px 0; }
  .bullet { display: flex; align-items: flex-start; width: 100%; gap: 8px; }
  .b { width: 4.5px; height: 4.5px; border-radius: 999px; background: var(--sail-ink-faint); margin: 7px 0 0 2px; flex-shrink: 0; }
  .params { display: flex; flex-direction: column; width: 100%; padding: 10px 12px; gap: 6px; border-radius: 8px; background: var(--sail-bg-subtle); }
  .ptitle { font-size: 11.5px; font-weight: 600; color: var(--sail-ink-muted); }
  .param { display: flex; align-items: flex-start; width: 100%; gap: 8px; }
  .pname { flex-shrink: 0; font-size: 11.5px; font-weight: 600; color: var(--sail-ink-strong); }
  .pdesc { flex: 1 1 0; min-width: 0; font-size: 12px; line-height: 1.45; color: var(--sail-ink-muted); user-select: text; }
  .toggle { display: inline-flex; align-items: center; align-self: flex-start; gap: 5px; padding: 3px 6px; margin-left: -6px; border: 0; border-radius: 5px; background: transparent; font-size: 12px; font-weight: 500; color: var(--sail-ink-muted); }
  .toggle:hover { background: var(--sail-bg-hover); }
  .chev { display: inline-flex; transition: transform 0.12s; }
  .chev.open { transform: rotate(90deg); }
  .raw { width: 100%; max-height: 200px; overflow: auto; padding: 10px 12px; border-radius: 6px; background: var(--sail-bg-subtle); border: 1px solid var(--sail-divider); }
  pre { margin: 0; font-size: 11.5px; line-height: 1.5; color: var(--sail-ink-body); white-space: pre-wrap; user-select: text; }
</style>
