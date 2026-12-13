<script lang="ts">
  // "Lists": the user's own personal lists, lists shared with them and the
  // checklists of projects assigned to them (see GLOSSARY.md). Page header with
  // search and filter chips; left the lists, right the selected list (?id=). Right click
  // on a list: the same checklist menu as its "…" button (ChecklistMenu).
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { errorText } from '$lib/api';
  import { session } from '$lib/session.svelte';
  import { sidebar, workspace } from '$lib/workspace.svelte';
  import { toast } from '$lib/toasts.svelte';
  import { t } from '$lib/i18n.svelte';
  import { filterLists, LIST_FILTERS, listCategory, menuTargetOfList, type ListFilter } from '$lib/listsModel';
  import type { ChecklistMenuTarget, ListEntry } from '$lib/types';
  import ChecklistView from '$lib/components/ChecklistView.svelte';
  import ChecklistMenu from '$lib/components/ChecklistMenu.svelte';
  import TemplatePicker from '$lib/components/TemplatePicker.svelte';
  import Icon from '$lib/components/Icon.svelte';
  import PageHeader from '$lib/components/PageHeader.svelte';

  let query = $state('');
  let filter = $state<ListFilter>('all');
  let fromTemplate = $state(false);
  let busy = $state(false);

  const me = $derived(session.user?.id ?? 0);
  const shown = $derived(filterLists(sidebar.lists, filter, query, me));
  const selected = $derived(Number(page.url.searchParams.get('id')) || null);

  // without a selection: the first list (desktop)
  $effect(() => {
    if (!selected && shown.length && matchMedia('(min-width: 1024px)').matches) open(shown[0].id, true);
  });

  function open(id: number, replace = false) {
    goto(`/lists?id=${id}`, { replaceState: replace, keepFocus: true, noScroll: true });
  }

  async function create() {
    busy = true;
    try {
      const c = await workspace.createList({ title: t('lists.newTitle'), display: 'simple' });
      filter = 'all';
      query = '';
      open(c.id);
    } catch (e) {
      toast(errorText(e));
    } finally {
      busy = false;
    }
  }

  function created(c: { id: number }) {
    fromTemplate = false;
    workspace.invalidate();
    open(c.id);
  }

  function subtitle(l: ListEntry) {
    const cat = listCategory(l, me);
    if (cat === 'project') return l.project_name;
    if (cat === 'shared' && l.owner_id === me) return t('lists.sharedByMe');
    if (cat === 'shared') return t('lists.sharedBy', { name: l.owner_name }) + (l.can.edit ? '' : ` · ${t('lists.access.view')}`);
    return t('lists.personal');
  }

  // right click: the checklist menu of the list
  let menu = $state<{ target: ChecklistMenuTarget; x: number; y: number } | null>(null);
  let rev = $state(0); // bumped after a menu action: the shown list reloads
  function contextMenu(e: MouseEvent, l: ListEntry) {
    e.preventDefault();
    menu = { target: menuTargetOfList(l), x: e.clientX, y: e.clientY };
  }
  function menuChanged() {
    workspace.invalidate();
    rev++;
  }
  function menuDeleted(id: number) {
    if (id === selected) goto('/lists', { replaceState: true });
  }
</script>

<svelte:head><title>{t('lists.title')} · ProjectList</title></svelte:head>

<!-- the page header of the main pages: search, list filters as chips, new list, from template -->
<PageHeader
  icon="listChecks"
  title={t('lists.title')}
  searchPlaceholder={t('lists.search')}
  searchValue={query}
  onSearch={(q) => (query = q)}
  quickFilters={LIST_FILTERS.map((f) => ({ key: f, label: t(`lists.filter.${f}`), active: filter === f }))}
  onQuickFilter={(k) => (filter = k as ListFilter)}
  extraActions={[{ label: t('lists.fromTemplate'), icon: 'template', onClick: () => (fromTemplate = !fromTemplate), testid: 'lists-from-template' }]}
  primaryAction={{ label: t('lists.new'), onClick: () => !busy && create() }} />

<div class="grid gap-5 lg:grid-cols-[19rem_minmax(0,1fr)]">
  <!-- left: lists (a template picker above them while creating from a template) -->
  <aside class="min-w-0 {selected ? 'hidden lg:block' : ''}">
    {#if fromTemplate}
      <div class="surface mb-3 rounded-xl border border-zinc-200 p-3 dark:border-zinc-800">
        <TemplatePicker projectId={null} oncreated={created} oncancel={() => (fromTemplate = false)} />
      </div>
    {/if}

    <div class="surface overflow-hidden rounded-xl border border-zinc-200 dark:border-zinc-800">
      {#if !sidebar.lists.length}
        <p class="px-4 py-6 text-sm text-zinc-500">{t('lists.empty')}</p>
      {:else if !shown.length}
        <p class="px-4 py-6 text-sm text-zinc-500">{t('lists.noMatch')}</p>
      {:else}
        <ul class="space-y-0.5 p-1.5" data-testid="lists">
          {#each shown as l (l.id)}
            {@const on = l.id === selected}
            <li>
              <a
                href="/lists?id={l.id}"
                class="flex items-center gap-3 rounded-lg px-2.5 py-2 {on ? 'bg-white shadow-sm ring-1 ring-zinc-200 dark:bg-zinc-800 dark:ring-zinc-700' : 'hover:bg-zinc-100/80 dark:hover:bg-zinc-800/60'}"
                aria-current={on ? 'page' : undefined}
                oncontextmenu={(e) => contextMenu(e, l)}
                onclick={(e) => {
                  e.preventDefault();
                  open(l.id);
                }}>
                <span class="flex size-8 shrink-0 items-center justify-center rounded-lg {l.display === 'simple' ? 'bg-violet-100 text-violet-600 dark:bg-violet-950 dark:text-violet-300' : 'bg-teal-100 text-teal-600 dark:bg-teal-950 dark:text-teal-300'}">
                  <Icon name={l.display === 'simple' ? 'listChecks' : 'rows'} size={15} />
                </span>
                <span class="min-w-0 flex-1">
                  <span class="block truncate text-[14px] font-semibold">{l.title}</span>
                  <span class="flex items-center gap-1 truncate text-[12px] text-zinc-500">
                    {#if l.project_id}<Icon name="folder" size={11} />{/if}{subtitle(l)}
                  </span>
                </span>
                <span class="text-[12px] text-zinc-500 tabular-nums">{l.done}/{l.total}</span>
              </a>
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  </aside>

  <!-- right: the selected list -->
  <section class="min-w-0 {selected ? '' : 'hidden lg:block'}">
    {#if selected}
      <div class="surface rounded-xl border border-zinc-200 p-5 sm:p-6 dark:border-zinc-800">
        <a href="/lists" class="mb-3 inline-flex items-center gap-1 text-[13px] text-zinc-500 lg:hidden"><Icon name="chevron" size={13} class="rotate-180" />{t('lists.title')}</a>
        {#key `${selected}:${rev}`}
          <ChecklistView id={selected} embedded ondeleted={() => goto('/lists', { replaceState: true })} />
        {/key}
      </div>
    {:else}
      <p class="px-2 py-10 text-sm text-zinc-500">{t('lists.select')}</p>
    {/if}
  </section>
</div>

{#if menu}
  <ChecklistMenu target={menu.target} x={menu.x} y={menu.y} openPage openProject onclose={() => (menu = null)} onchanged={menuChanged} ondeleted={menuDeleted} />
{/if}
