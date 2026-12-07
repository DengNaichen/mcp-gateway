<script lang="ts">
  import { t } from '../core/i18n.js'
  import { inlineSpans, parseStructuredDescription } from '../core/description.js'
  import Icon from '../core/Icon.svelte'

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
  .none { font-size: var(--sail-text-xs); color: var(--sail-ink-faint); }
  .detail { display: flex; flex-direction: column; width: 100%; gap: var(--sail-space-2); }
  .rich { margin: 0; user-select: text; overflow-wrap: anywhere; }
  .rich.lead { font-size: var(--sail-text-sm); line-height: var(--sail-leading-relaxed); color: var(--sail-ink-strong); }
  .rich.para { font-size: var(--sail-text-sm); line-height: var(--sail-leading-relaxed); color: var(--sail-ink-body); }
  .rich.item { font-size: var(--sail-text-xs); line-height: var(--sail-leading-normal); color: var(--sail-ink-body); flex: 1 1 0; min-width: 0; }
  .rich b { font-weight: var(--sail-weight-semibold); color: var(--sail-ink-strong); }
  .rich code { font-size: var(--sail-text-2xs); padding: 1px var(--sail-space-1); border-radius: var(--sail-radius-xs); background: var(--sail-bg-muted); color: var(--sail-ink-strong); }
  .bullets { display: flex; flex-direction: column; width: 100%; gap: var(--sail-space-1_5); padding: 2px 0; }
  .bullet { display: flex; align-items: flex-start; width: 100%; gap: var(--sail-space-2); }
  .b { width: 4px; height: 4px; border-radius: var(--sail-radius-pill); background: var(--sail-ink-faint); margin: 7px 0 0 2px; flex-shrink: 0; }
  .params {
    display: flex;
    flex-direction: column;
    width: 100%;
    padding: var(--sail-space-3);
    gap: var(--sail-space-1_5);
    border-radius: var(--sail-radius-md);
    background: var(--sail-bg-subtle);
    border: 1px solid var(--sail-divider);
  }
  .ptitle { font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); letter-spacing: var(--sail-tracking-eyebrow); color: var(--sail-ink-muted); }
  .param { display: flex; align-items: flex-start; width: 100%; gap: var(--sail-space-2); }
  .pname { flex-shrink: 0; font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .pdesc { flex: 1 1 0; min-width: 0; font-size: var(--sail-text-xs); line-height: var(--sail-leading-normal); color: var(--sail-ink-muted); user-select: text; }
  .toggle {
    display: inline-flex;
    align-items: center;
    align-self: flex-start;
    gap: var(--sail-space-1);
    padding: var(--sail-space-1) var(--sail-space-1_5);
    margin-left: calc(-1 * var(--sail-space-1_5));
    border: 0;
    border-radius: var(--sail-radius-xs);
    background: transparent;
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    color: var(--sail-ink-muted);
    transition: background-color var(--sail-duration-fast) var(--sail-ease), color var(--sail-duration-fast) var(--sail-ease);
  }
  .toggle:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); }
  .chev { display: inline-flex; transition: transform var(--sail-duration-fast) var(--sail-ease); }
  .chev.open { transform: rotate(90deg); }
  .raw {
    width: 100%;
    max-height: 200px;
    overflow: auto;
    padding: var(--sail-space-3);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-subtle);
    border: 1px solid var(--sail-divider);
  }
  pre { margin: 0; font-size: var(--sail-text-xs); line-height: var(--sail-leading-normal); color: var(--sail-ink-body); white-space: pre-wrap; user-select: text; }
</style>
