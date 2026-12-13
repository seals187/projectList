<script lang="ts">
  // Compact layout of the page header (PageHeader.svelte picks it with Settings →
  // Appearance → "Compact page header"; props and helpers in $lib/pageHeader):
  // one row – page icon, title + subtitle … views as icons | search, filter
  // (badge = active filters), sort, expand/collapse, extra actions, display,
  // save view, primary action as a square button. Every icon has a tooltip.
  // The filter panel shows each filter as chips; changes apply with its button.
  import { SvelteMap } from 'svelte/reactivity';
  import { t } from '$lib/i18n.svelte';
  import { filterActive, toggleChip, type HeaderFilter, type HeaderProps } from '$lib/pageHeader';
  import type { FilterId } from './FilterDropdown.svelte';
  import IconCmp from './Icon.svelte';
  import ContextMenu from './ContextMenu.svelte';
  import { prefs } from '$lib/state.svelte';
  import { stepPageZoomOf } from '$lib/zoom';
  import { PAGE_ZOOM_STEPS } from '$lib/pageZoom';

  let {
    icon,
    title,
    subtitle,
    views = [],
    activeView,
    onViewChange,
    primaryAction,
    extraActions = [],
    searchPlaceholder,
    searchValue,
    noSearch = false,
    onSearch,
    filters = [],
    quickFilters = [],
    onQuickFilter,
    onSaveView,
    sortOptions = [],
    activeSort,
    onSortChange,
    collapsed,
    onToggleCollapse,
    collapseDisabled = false,
    displayOptions = [],
    onDisplayChange,
    zoomPage
  }: HeaderProps = $props();

  type At = { x: number; y: number };
  let filterAt = $state<At | null>(null);
  let sortAt = $state<At | null>(null);
  let displayAt = $state<At | null>(null);
  let saveAt = $state<At | null>(null);
  // menus open below their button, right-aligned to it (the buttons sit at the right edge)
  const under = (e: MouseEvent, w: number): At => {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    return { x: r.right - w, y: r.bottom + 6 };
  };

  // ---- search: the icon opens the field; it stays open while there is a search -----------
  let searchOpen = $state(false);
  let searchEl = $state<HTMLInputElement>();
  const showSearch = $derived(searchOpen || !!searchValue);
  function openSearch() {
    searchOpen = true;
    queueMicrotask(() => searchEl?.focus());
  }

  // ---- filter panel: a draft of the filters, applied with its button (quick filter chips apply at once) ----
  const draft = new SvelteMap<string, FilterId[] | null | string>();
  const valueOf = (f: HeaderFilter) => (draft.has(f.key) ? draft.get(f.key) : f.value);
  const draftActive = $derived(filters.filter((f) => filterActive({ ...f, value: valueOf(f) } as HeaderFilter)).length);
  const activeCount = $derived(filters.filter(filterActive).length);
  function openFilters(e: MouseEvent) {
    draft.clear();
    filterAt = filterAt ? null : under(e, 400);
  }
  function resetDraft() {
    for (const f of filters) draft.set(f.key, 'items' in f ? null : (f.defaultValue ?? f.value));
  }
  function apply() {
    for (const f of filters) {
      if (!draft.has(f.key)) continue;
      const v = draft.get(f.key);
      if ('items' in f) f.onchange(v as FilterId[] | null);
      else f.onchange(v as string);
    }
    filterAt = null;
  }

  // ---- save view -------------------------------------------------------------------------
  let viewName = $state('');
  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (!viewName.trim() || !onSaveView) return;
    await onSaveView(viewName.trim());
    viewName = '';
    saveAt = null;
    filterAt = null;
  }

  const btn = 'ph-icon-btn';
  const chip = (on: boolean) => `ph-pick ${on ? 'ph-pick-on' : ''}`;
</script>

<section class="ph-card surface py-3!" aria-label={title} data-testid="page-header" data-compact="true">
  <div class="flex items-center gap-3 whitespace-nowrap">
    <span class="ph-icon"><IconCmp name={icon} size={18} /></span>
    <div class="min-w-0 flex-1">
      <h1 class="ph-title text-[19px]!">{title}</h1>
      {#if subtitle}
        <p class="ph-subtitle">{#if typeof subtitle === 'string'}{subtitle}{:else}{@render subtitle()}{/if}</p>
      {/if}
    </div>

    <div class="flex shrink-0 items-center gap-1.5">
      {#if views.length}
        <div class="ph-seg" role="group" aria-label={t('ph.views')}>
          {#each views as v (v.key)}
            <button
              type="button"
              class="ph-seg-btn px-2! {activeView === v.key ? 'ph-seg-on' : ''}"
              aria-pressed={activeView === v.key}
              title={v.label}
              aria-label={v.label}
              onclick={() => onViewChange?.(v.key)}>
              <IconCmp name={v.icon} size={15} class={activeView === v.key ? 'text-accent-600 dark:text-accent-300' : ''} />
            </button>
          {/each}
        </div>
        <span class="mx-1.5 h-6 w-px bg-zinc-300/70 dark:bg-zinc-700" aria-hidden="true"></span>
      {/if}

      {#if !noSearch}
        {#if showSearch}
          <label class="flex h-8 items-center gap-1.5 rounded-[9px] bg-white px-2 shadow-xs dark:bg-zinc-900">
            <IconCmp name="search" size={14} class="ph-muted-icon" />
            <input
              bind:this={searchEl}
              type="search"
              class="w-44 bg-transparent text-[12.5px] outline-none placeholder:text-zinc-400"
              placeholder={searchPlaceholder}
              aria-label={searchPlaceholder}
              value={searchValue}
              oninput={(e) => onSearch(e.currentTarget.value)}
              onblur={() => (searchOpen = false)}
              onkeydown={(e) => {
                if (e.key === 'Escape') {
                  onSearch('');
                  searchOpen = false;
                }
              }} />
          </label>
        {:else}
          <button type="button" class={btn} onclick={openSearch} title={searchPlaceholder} aria-label={searchPlaceholder} data-testid="ph-search"><IconCmp name="search" size={16} /></button>
        {/if}
      {/if}

      {#if filters.length || quickFilters.length}
        <button
          type="button"
          class="{btn} relative {activeCount || filterAt ? 'ph-icon-btn-on' : ''}"
          aria-haspopup="dialog"
          aria-expanded={!!filterAt}
          onclick={openFilters}
          title={t('ph.filterTitle')}
          aria-label={t('ph.filterTitle')}
          data-testid="ph-filter">
          <IconCmp name="filter" size={16} />
          {#if activeCount}
            <span class="absolute -top-1 -right-1 flex size-4 items-center justify-center rounded-full bg-[var(--accent-primary)] text-[10px] font-semibold text-white tabular-nums">{activeCount}</span>
          {/if}
        </button>
      {/if}

      {#if sortOptions.length && activeSort !== undefined}
        <button type="button" class="{btn} {sortAt ? 'ph-icon-btn-on' : ''}" onclick={(e) => (sortAt = sortAt ? null : under(e, 240))} title={t('ph.sort')} aria-label={t('ph.sort')} aria-haspopup="menu" data-testid="ph-sort">
          <IconCmp name="arrowUpDown" size={16} />
        </button>
      {/if}

      {#if onToggleCollapse}
        <button
          type="button"
          class="{btn} disabled:cursor-default disabled:opacity-40"
          disabled={collapseDisabled}
          onclick={onToggleCollapse}
          aria-pressed={collapsed}
          title={t(collapsed ? 'ph.expandAll' : 'ph.collapseAll')}
          aria-label={t(collapsed ? 'ph.expandAll' : 'ph.collapseAll')}>
          <IconCmp name={collapsed ? 'chevronsUpDown' : 'chevronsDownUp'} size={16} />
        </button>
      {/if}

      {#each extraActions as a (a.label)}
        <button type="button" class={btn} onclick={a.onClick} title={a.label} aria-label={a.label} data-testid={a.testid}><IconCmp name={a.icon} size={16} /></button>
      {/each}

      {#if displayOptions.length || zoomPage}
        <button type="button" class="{btn} {displayAt ? 'ph-icon-btn-on' : ''}" onclick={(e) => (displayAt = displayAt ? null : under(e, 288))} title={t('ph.display')} aria-label={t('ph.display')} aria-haspopup="menu" data-testid="ph-display">
          <IconCmp name="lines" size={16} />
        </button>
      {/if}

      {#if onSaveView}
        <button type="button" class="{btn} {saveAt ? 'ph-icon-btn-on' : ''}" onclick={(e) => (saveAt = saveAt ? null : under(e, 288))} title={t('views.save')} aria-label={t('views.save')} data-testid="ph-save-view">
          <IconCmp name="bookmark" size={16} />
        </button>
      {/if}

      {#if primaryAction}
        <button type="button" class="ph-primary ml-1.5 size-[2.125rem] justify-center px-0!" onclick={primaryAction.onClick} title={primaryAction.label} aria-label={primaryAction.label}>
          <IconCmp name={primaryAction.icon ?? 'plus'} size={17} />
        </button>
      {/if}
    </div>
  </div>
</section>

{#if filterAt}
  <ContextMenu x={filterAt.x} y={filterAt.y} label={t('ph.filterTitle')} onclose={() => (filterAt = null)} wide>
    <div class="flex items-center justify-between px-2 pt-1 pb-2">
      <p class="text-[15px] font-semibold">{t('ph.filterTitle')}</p>
      {#if filters.length}
        <button type="button" class="text-[12.5px] font-medium text-accent-700 hover:underline dark:text-accent-300" onclick={resetDraft}>{t('ph.resetAll')}</button>
      {/if}
    </div>
    <div class="space-y-3 border-t border-zinc-200/80 px-2 pt-3 pb-3 dark:border-zinc-700">
      {#if quickFilters.length}
        <div>
          <p class="mb-1.5 text-[11px] font-semibold tracking-wider text-zinc-500 uppercase">{t('ph.show')}</p>
          <div class="flex flex-wrap gap-1.5">
            {#each quickFilters as c (c.key)}
              {@const on = c.active}
              <button type="button" class={chip(on)} aria-pressed={on} onclick={() => onQuickFilter?.(c.key)} data-testid="ph-quick-{c.key}">
                {#if on}<IconCmp name="check" size={12} />{/if}{#if c.color}<span class="size-2 rounded-sm" style:background-color={c.color}></span>{/if}{c.label}{#if c.count !== undefined}<span class="tabular-nums opacity-60">{c.count}</span>{/if}
              </button>
            {/each}
          </div>
        </div>
      {/if}
      {#each filters as f (f.key)}
        {@const v = valueOf(f)}
        <div>
          <p class="mb-1.5 text-[11px] font-semibold tracking-wider text-zinc-500 uppercase">{f.label}</p>
          <div class="flex flex-wrap gap-1.5">
            {#if 'items' in f}
              {@const sel = v as FilterId[] | null}
              <button type="button" class={chip(sel === null)} aria-pressed={sel === null} onclick={() => draft.set(f.key, null)}>
                {#if sel === null}<IconCmp name="check" size={12} />{/if}{t('filter.all')}
              </button>
              {#each f.items as it (it.id)}
                {@const on = sel !== null && sel.includes(it.id)}
                <button
                  type="button"
                  class={chip(on)}
                  aria-pressed={on}
                  onclick={() =>
                    draft.set(
                      f.key,
                      toggleChip(
                        sel,
                        it.id,
                        f.items.map((x) => x.id)
                      )
                    )}>
                  {#if on}<IconCmp name="check" size={12} />{/if}{#if it.color}<span class="size-2 rounded-full" style:background-color={it.color}></span>{/if}{it.label}
                </button>
              {/each}
            {:else}
              {#each f.options as o (o.value)}
                <button type="button" class={chip(o.value === v)} aria-pressed={o.value === v} onclick={() => draft.set(f.key, o.value)}>
                  {#if o.value === v}<IconCmp name="check" size={12} />{/if}{o.label}
                </button>
              {/each}
            {/if}
          </div>
        </div>
      {/each}
    </div>
    <div class="flex items-center justify-between gap-2 border-t border-zinc-200/80 px-2 pt-2.5 pb-1 dark:border-zinc-700">
      {#if onSaveView}
        <!-- saves the filters as shown in the panel: apply them first -->
        <button
          type="button"
          class="flex items-center gap-1.5 text-[12.5px] text-zinc-600 hover:text-zinc-900 dark:text-zinc-300 dark:hover:text-white"
          onclick={(e) => {
            const at = under(e, 0);
            apply();
            saveAt = at;
          }}>
          <IconCmp name="bookmark" size={14} />{t('ph.saveAsView')}
        </button>
      {:else}
        <span></span>
      {/if}
      <button type="button" class="btn-primary" onclick={apply} data-testid="ph-filter-apply">{draftActive === 1 ? t('ph.applyOne') : draftActive ? t('ph.applyN', { n: draftActive }) : t('ph.apply')}</button>
    </div>
  </ContextMenu>
{/if}

{#if sortAt}
  <ContextMenu x={sortAt.x} y={sortAt.y} label={t('ph.sort')} onclose={() => (sortAt = null)}>
    <p class="px-2 pt-1 pb-1.5 text-[11px] font-semibold tracking-wider text-zinc-400 uppercase">{t('ph.sort')}</p>
    {#each sortOptions as o (o.value)}
      <button
        type="button"
        role="menuitemradio"
        aria-checked={o.value === activeSort}
        class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-[13px] hover:bg-zinc-200/60 dark:hover:bg-zinc-800"
        onclick={() => {
          onSortChange?.(o.value);
          sortAt = null;
        }}>
        <span class="flex size-4 items-center justify-center text-accent-600">{#if o.value === activeSort}<IconCmp name="check" size={13} />{/if}</span>
        {o.label}
      </button>
    {/each}
  </ContextMenu>
{/if}

{#if displayAt}
  <ContextMenu x={displayAt.x} y={displayAt.y} label={t('ph.display')} onclose={() => (displayAt = null)}>
    <p class="px-2 pt-1 pb-1.5 text-[11px] font-semibold tracking-wider text-zinc-400 uppercase">{t('ph.display')}</p>
    {#each displayOptions as o (o.key)}
      <button
        type="button"
        role="switch"
        aria-checked={o.value}
        class="flex w-full items-center gap-2.5 rounded-md px-2 py-1.5 text-left text-[13px] hover:bg-zinc-200/60 dark:hover:bg-zinc-800"
        onclick={() => onDisplayChange?.(o.key, !o.value)}>
        <span class="relative inline-flex h-[18px] w-8 shrink-0 items-center rounded-full transition-colors {o.value ? 'bg-[var(--accent-primary)]' : 'bg-zinc-300 dark:bg-zinc-600'}">
          <span class="absolute size-3.5 rounded-full bg-white shadow-sm transition-[left] {o.value ? 'left-4' : 'left-0.5'}"></span>
        </span>
        <span class="min-w-0 flex-1 truncate">{o.label}</span>
      </button>
    {/each}
    {#if zoomPage}
      {@const z = prefs.pageZoom[zoomPage] ?? 1}
      <!-- content size of this page (70–110 %); a click on the value resets to 100 % -->
      <div class="mt-1 flex items-center justify-between gap-2 border-t border-zinc-200/80 px-2 pt-2 text-[13px] dark:border-zinc-700" data-testid="page-zoom">
        <span>{t('ph.zoom')}</span>
        <span class="flex items-center">
          <button type="button" class="rounded px-1.5 py-1 hover:bg-zinc-200/60 disabled:opacity-35 dark:hover:bg-zinc-700" onclick={() => stepPageZoomOf(zoomPage, -1)} disabled={z <= PAGE_ZOOM_STEPS[0]} title={t('ph.zoomOut')} aria-label={t('ph.zoomOut')}><IconCmp name="minus" size={13} /></button>
          <button type="button" class="min-w-[3.25rem] rounded px-1 py-1 text-center tabular-nums hover:bg-zinc-200/60 dark:hover:bg-zinc-700" onclick={() => stepPageZoomOf(zoomPage, 0)} title={t('ph.zoomReset')} aria-label={t('ph.zoomReset')}>{Math.round(z * 100)} %</button>
          <button type="button" class="rounded px-1.5 py-1 hover:bg-zinc-200/60 disabled:opacity-35 dark:hover:bg-zinc-700" onclick={() => stepPageZoomOf(zoomPage, 1)} disabled={z >= PAGE_ZOOM_STEPS[PAGE_ZOOM_STEPS.length - 1]} title={t('ph.zoomIn')} aria-label={t('ph.zoomIn')}><IconCmp name="plus" size={13} /></button>
        </span>
      </div>
    {/if}
    {#if displayOptions.length}<p class="mt-1.5 border-t border-zinc-200/80 px-2 pt-2 pb-0.5 text-xs text-zinc-400 dark:border-zinc-700">{t('ph.displayHint')}</p>{/if}
  </ContextMenu>
{/if}

{#if saveAt}
  <ContextMenu x={saveAt.x} y={saveAt.y} label={t('views.save')} onclose={() => (saveAt = null)}>
    <form onsubmit={save} class="space-y-2 p-1.5">
      <p class="text-xs text-zinc-500">{t('views.saveHint')}</p>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="input py-1.5! text-sm!" maxlength="60" placeholder={t('views.namePlaceholder')} bind:value={viewName} autofocus aria-label={t('views.name')} />
      <button type="submit" class="btn-primary w-full justify-center" disabled={!viewName.trim()}>{t('common.save')}</button>
    </form>
  </ContextMenu>
{/if}
