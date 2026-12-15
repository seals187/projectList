<script lang="ts">
  // Simple display of a checklist (a "List", see GLOSSARY.md): sections with
  // progress, entries with a done checkbox, a note, a due date and a person.
  // Other blocks of the checklist (text, code, …) stay hidden and keep their
  // place. Done entries stay in place (struck through). A section stays open or
  // closed as the user left it (synced pref "list_sections"); without a choice,
  // and when its last entry gets done, it is collapsed once all entries are
  // done. Entries without a section can be closed too (button in the list's
  // header). Sections, order and progress: listsModel.ts.
  import { tick } from 'svelte';
  import { fmtDate, t } from '$lib/i18n.svelte';
  import { escapeHtml, htmlToText } from '$lib/rich';
  import { sortable } from '$lib/sortable';
  import { mergeOrder, parseQuickAdd, sectionCollapsed, sectionKey, simpleSections, type SimpleSection } from '$lib/listsModel';
  import { sectionOpen, setSectionOpen } from '$lib/listSectionsPref.svelte';
  import type { Assignee, Item, Ops } from '$lib/types';
  import Avatar from './Avatar.svelte';
  import ContextMenu from './ContextMenu.svelte';
  import DateOverlay from './DateOverlay.svelte';
  import Icon from './Icon.svelte';
  import { isComplete } from '$lib/sections';

  let {
    items = $bindable(),
    listId,
    ops,
    editable,
    assignees,
    onchange,
    onerror
  }: {
    items: Item[];
    listId: number; // key of the entries without a section (sectionKey)
    ops: Ops<Item>;
    editable: boolean;
    assignees: Assignee[];
    onchange?: () => void; // something was saved (progress elsewhere)
    onerror?: (e: unknown) => void; // a save failed: the caller reloads
  } = $props();

  const sections = $derived(simpleSections(items));
  const isCollapsed = (s: SimpleSection) => sectionCollapsed(s, sectionOpen(sectionKey(s, listId)));

  const today = new Date().toISOString().slice(0, 10);
  const soon = new Date(Date.now() + 3 * 86400_000).toISOString().slice(0, 10);

  // ---- saving ---------------------------------------------------------------------------
  async function save<R>(run: () => Promise<R>) {
    try {
      const r = await run();
      onchange?.();
      return r;
    } catch (e) {
      onerror?.(e);
    }
  }

  function replace(it: Item) {
    const i = items.findIndex((x) => x.id === it.id);
    if (i >= 0) items[i] = it;
  }

  async function patch(it: Item, body: Partial<Item>) {
    Object.assign(it, body);
    const r = await save(() => ops.patch(it.id, body as Record<string, unknown>));
    if (r) replace(r);
  }

  function assign(it: Item, id: number | null) {
    it.assignee_name = assignees.find((a) => a.id === id)?.name ?? null;
    patch(it, { assignee_id: id });
  }

  async function toggle(it: Item) {
    if (!editable || !ops.toggle) return;
    const done = !it.done_at;
    it.done_at = done ? new Date().toISOString() : null;
    // the last open entry of a section done: the section closes
    const sec = sections.find((s) => s.items.includes(it));
    if (done && sec?.heading && isComplete(sec) && sectionOpen(sec.heading.id) !== false) setSectionOpen(sec.heading.id, false);
    const r = await save(() => ops.toggle!(it.id, done));
    if (r) replace(r);
  }

  async function remove(it: Item) {
    items = items.filter((x) => x.id !== it.id);
    await save(() => ops.remove(it.id));
  }

  async function sort(visibleIds: number[]) {
    const visible = new Set(visibleIds);
    const order = mergeOrder(
      items.map((i) => i.id),
      visible,
      visibleIds
    );
    const byId = new Map(items.map((i) => [i.id, i]));
    items = order.map((id) => byId.get(id)!).filter(Boolean);
    await save(() => ops.reorder(order));
  }

  // ---- title editing --------------------------------------------------------------------
  let editing = $state<number | null>(null);
  let editText = $state('');
  function startEdit(it: Item) {
    if (!editable) return;
    editing = it.id;
    editText = htmlToText(it.title);
  }
  function finishEdit(it: Item) {
    if (editing !== it.id) return;
    editing = null;
    const text = editText.trim();
    if (text && text !== htmlToText(it.title)) patch(it, { title: escapeHtml(text) });
  }
  function indent(it: Item, delta: number) {
    const next = Math.max(0, Math.min(4, it.indent + delta));
    if (next !== it.indent) patch(it, { indent: next });
  }
  function editKey(e: KeyboardEvent, it: Item) {
    if (e.key === 'Enter') {
      e.preventDefault();
      finishEdit(it);
    } else if (e.key === 'Escape') editing = null;
    else if (e.key === 'Tab') {
      e.preventDefault();
      indent(it, e.shiftKey ? -1 : 1);
    }
  }

  // ---- notes ----------------------------------------------------------------------------
  let openNotes = $state(new Set<number>());
  let noteText = $state('');
  let noteEditing = $state<number | null>(null);
  function toggleNote(it: Item) {
    const s = new Set(openNotes);
    if (s.has(it.id)) s.delete(it.id);
    else s.add(it.id);
    openNotes = s;
  }
  async function editNote(it: Item) {
    if (!editable) return;
    openNotes = new Set([...openNotes, it.id]);
    noteEditing = it.id;
    noteText = htmlToText(it.description);
    await tick();
    (document.getElementById(`note-${it.id}`) as HTMLTextAreaElement | null)?.focus();
  }
  function finishNote(it: Item) {
    if (noteEditing !== it.id) return;
    noteEditing = null;
    const text = noteText.trim();
    if (text !== htmlToText(it.description)) patch(it, { description: text ? escapeHtml(text).replace(/\n/g, '<br>') : '' });
  }

  // ---- quick add ------------------------------------------------------------------------
  let addText = $state('');
  let addIndent = $state(0);
  let adding = false;
  async function add() {
    const q = parseQuickAdd(addText);
    if (!q || adding) return;
    adding = true;
    try {
      const body: Record<string, unknown> = { kind: q.kind, title: escapeHtml(q.title) };
      if (q.kind === 'item' && addIndent) body.indent = addIndent;
      const r = await save(() => ops.create(body));
      if (r) {
        items = [...items, r];
        addText = '';
      }
    } finally {
      adding = false;
    }
  }
  function addKey(e: KeyboardEvent) {
    if (e.key === 'Enter') {
      e.preventDefault();
      add();
    } else if (e.key === 'Tab' && addText) {
      e.preventDefault();
      addIndent = Math.max(0, Math.min(4, addIndent + (e.shiftKey ? -1 : 1)));
    }
  }

  // ---- row menu -------------------------------------------------------------------------
  let menu = $state<{ x: number; y: number; it: Item } | null>(null);
  const menuItemCls = 'flex w-full items-center gap-2.5 rounded-md px-2 py-1.5 text-left hover:bg-zinc-100 dark:hover:bg-zinc-800';

  function dueCls(d: string, done: boolean) {
    if (done) return 'bg-zinc-100 text-zinc-400 dark:bg-zinc-800';
    if (d < today) return 'bg-red-50 text-red-700 dark:bg-red-950/50 dark:text-red-300';
    if (d <= soon) return 'bg-amber-50 text-amber-700 dark:bg-amber-950/50 dark:text-amber-300';
    return 'bg-zinc-100 text-zinc-500 dark:bg-zinc-800 dark:text-zinc-400';
  }
  const dueLabel = (d: string) => new Date(`${d}T00:00:00`).toLocaleDateString(undefined, { weekday: 'short', day: '2-digit', month: '2-digit' });

  function toggleSection(s: SimpleSection) {
    setSectionOpen(sectionKey(s, listId), isCollapsed(s));
  }
</script>

<div class="simple-list text-[15px]">
  <ul use:sortable={{ onsort: sort, disabled: !editable }} class="space-y-0.5">
    {#each sections as sec (sec.heading?.id ?? 'lead')}
      {@const closed = isCollapsed(sec)}
      {#if sec.heading}
        {@const h = sec.heading}
        <li data-id={h.id} class="group/row flex items-center gap-1 pt-4 pb-1 first:pt-0">
          {#if editable}
            <button type="button" data-handle class="cursor-grab touch-none p-1 text-zinc-300 opacity-0 group-hover/row:opacity-100 hover:text-zinc-600" aria-label={t('checklist.drag')}>
              <Icon name="grip" size={13} />
            </button>
          {/if}
          <button type="button" class="flex items-center gap-1.5 text-[12px] font-semibold tracking-wider text-zinc-500 uppercase hover:text-zinc-800 dark:text-zinc-400 dark:hover:text-zinc-200" onclick={() => toggleSection(sec)} aria-expanded={!closed}>
            <Icon name="chevronDown" size={13} class="transition-transform {closed ? '-rotate-90' : ''}" />
            {#if editing === h.id}
              <!-- svelte-ignore a11y_autofocus -->
              <input class="input py-0.5! text-[12px]! uppercase" bind:value={editText} autofocus onclick={(e) => e.stopPropagation()} onkeydown={(e) => editKey(e, h)} onblur={() => finishEdit(h)} />
            {:else}
              <span ondblclick={() => startEdit(h)} role="presentation">{htmlToText(h.title)}</span>
            {/if}
            <span class="font-normal text-zinc-400 tabular-nums">{sec.done}/{sec.total}</span>
          </button>
          {#if editable}
            <span class="ml-auto flex opacity-0 group-hover/row:opacity-100 focus-within:opacity-100">
              <button type="button" class="rounded p-1 text-zinc-400 hover:text-zinc-700" onclick={() => startEdit(h)} title={t('fav.rename')} aria-label={t('fav.rename')}><Icon name="pencil" size={13} /></button>
              <button type="button" class="rounded p-1 text-zinc-400 hover:text-red-600" onclick={() => remove(h)} title={t('lists.deleteItem')} aria-label={t('lists.deleteItem')}><Icon name="trash" size={13} /></button>
            </span>
          {/if}
        </li>
      {/if}
      {#if !closed}
        {#each sec.items as it (it.id)}
          {@const done = !!it.done_at}
          {@const noteOpen = openNotes.has(it.id) || noteEditing === it.id}
          <li data-id={it.id} class="group/row rounded-lg transition-colors hover:bg-white hover:shadow-sm dark:hover:bg-zinc-800/70" style:margin-left="{it.indent * 24}px">
            <div class="flex items-center gap-2 px-1 py-1.5">
              {#if editable}
                <button type="button" data-handle class="cursor-grab touch-none p-0.5 text-zinc-300 opacity-0 group-hover/row:opacity-100 hover:text-zinc-600" aria-label={t('checklist.drag')}>
                  <Icon name="grip" size={13} />
                </button>
              {/if}
              <button
                type="button"
                class="flex size-[18px] shrink-0 items-center justify-center rounded-full border-[1.5px] transition-colors {done ? 'border-accent-600 bg-accent-600 text-white' : 'border-zinc-300 hover:border-accent-500 dark:border-zinc-600'}"
                disabled={!editable}
                onclick={() => toggle(it)}
                role="checkbox"
                aria-checked={done}
                aria-label={htmlToText(it.title)}>
                {#if done}<Icon name="check" size={12} />{/if}
              </button>
              <div class="min-w-0 flex-1">
                {#if editing === it.id}
                  <!-- svelte-ignore a11y_autofocus -->
                  <input class="input py-0.5!" bind:value={editText} autofocus onkeydown={(e) => editKey(e, it)} onblur={() => finishEdit(it)} />
                {:else}
                  <!-- svelte-ignore a11y_click_events_have_key_events -->
                  <span role="button" tabindex="-1" class="block truncate {done ? 'text-zinc-400 line-through' : ''} {editable ? 'cursor-text' : ''}" onclick={() => startEdit(it)}>{@html it.title}</span>
                {/if}
              </div>
              {#if it.description && !noteOpen}
                <button type="button" class="flex items-center gap-1 rounded-md bg-zinc-100 px-1.5 py-0.5 text-[11px] text-zinc-500 hover:text-zinc-800 dark:bg-zinc-800 dark:text-zinc-400" onclick={() => toggleNote(it)} title={t('lists.hasNote')} aria-label={t('lists.hasNote')}>
                  <Icon name="fileText" size={12} />
                </button>
              {/if}
              {#if it.due_date}
                <label class="relative flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[11px] font-medium tabular-nums {dueCls(it.due_date, done)}" title={fmtDate(it.due_date)}>
                  <Icon name="calendar" size={12} />{dueLabel(it.due_date)}
                  {#if editable}
                    <DateOverlay value={it.due_date} onchange={(d) => patch(it, { due_date: d })} label={t('lists.setDue')} />
                  {/if}
                </label>
              {/if}
              {#if it.assignee_id && it.assignee_name}
                <label class="relative flex cursor-pointer" title={it.assignee_name}>
                  <Avatar name={it.assignee_name} id={it.assignee_id} size={22} />
                  {#if editable}
                    <select class="absolute inset-0 cursor-pointer opacity-0" value={it.assignee_id} onchange={(e) => assign(it, Number(e.currentTarget.value) || null)} aria-label={t('lists.assign')}>
                      <option value="">—</option>
                      {#each assignees as a (a.id)}<option value={a.id}>{a.name}</option>{/each}
                    </select>
                  {/if}
                </label>
              {/if}
              {#if editable}
                <button
                  type="button"
                  class="rounded p-1 text-zinc-400 opacity-0 group-hover/row:opacity-100 hover:text-zinc-800 focus:opacity-100 dark:hover:text-zinc-100"
                  onclick={(e) => {
                    const r = e.currentTarget.getBoundingClientRect();
                    menu = { x: r.right - 220, y: r.bottom + 4, it };
                  }}
                  title={t('menu.actions')}
                  aria-label={t('menu.actions')}>
                  <Icon name="dots" size={15} />
                </button>
              {/if}
            </div>
            {#if noteOpen}
              <div class="pb-1.5 pl-[52px] pr-2">
                {#if noteEditing === it.id}
                  <textarea id="note-{it.id}" class="input min-h-16 text-[13px]!" placeholder={t('lists.notePlaceholder')} bind:value={noteText} onblur={() => finishNote(it)} onkeydown={(e) => e.key === 'Escape' && (noteEditing = null)}></textarea>
                {:else}
                  <!-- svelte-ignore a11y_click_events_have_key_events -->
                  <div role="button" tabindex="-1" class="text-[13px] text-zinc-500 dark:text-zinc-400 {editable ? 'cursor-text' : ''}" onclick={() => editNote(it)}>{@html it.description}</div>
                  <button type="button" class="mt-0.5 text-[11px] text-zinc-400 hover:text-zinc-600" onclick={() => toggleNote(it)}>{t('common.close')}</button>
                {/if}
              </div>
            {/if}
          </li>
        {/each}
      {:else if !sec.heading}
        <!-- entries without a section, closed: one row to open them again -->
        <li>
          <button type="button" class="flex items-center gap-1.5 px-1 py-1.5 text-[13px] text-zinc-500 hover:text-zinc-800 dark:text-zinc-400 dark:hover:text-zinc-200" onclick={() => toggleSection(sec)} aria-expanded="false" data-testid="list-hidden-entries">
            <Icon name="chevronDown" size={13} class="-rotate-90" />{t('lists.hiddenEntries', { done: sec.done, total: sec.total })}
          </button>
        </li>
      {/if}
    {/each}
  </ul>

  {#if editable}
    <div class="mt-2 flex items-center gap-2 rounded-lg border border-dashed border-zinc-300 px-3 py-2 focus-within:border-accent-400 dark:border-zinc-700" style:margin-left="{addIndent * 24}px">
      <Icon name="plus" size={15} class="text-zinc-400" />
      <input class="min-w-0 flex-1 bg-transparent outline-none placeholder:text-zinc-400" placeholder={t('lists.addItem')} bind:value={addText} onkeydown={addKey} data-testid="list-add" />
      <span class="hidden text-[11px] text-zinc-400 sm:inline">{t('lists.addHint')}</span>
    </div>
  {/if}
</div>

{#if menu}
  {@const it = menu.it}
  <ContextMenu x={menu.x} y={menu.y} label={htmlToText(it.title)} onclose={() => (menu = null)}>
    <button type="button" class={menuItemCls} role="menuitem" onclick={() => (editNote(it), (menu = null))}>
      <Icon name="fileText" size={15} class="text-zinc-400" />{it.description ? t('lists.hasNote') : t('lists.addNote')}
    </button>
    <label class="{menuItemCls} relative cursor-pointer">
      <Icon name="calendar" size={15} class="text-zinc-400" />{t('lists.setDue')}
      <DateOverlay value={it.due_date} onchange={(d) => (patch(it, { due_date: d }), (menu = null))} />
    </label>
    {#if it.due_date}
      <button type="button" class={menuItemCls} role="menuitem" onclick={() => (patch(it, { due_date: null }), (menu = null))}>
        <Icon name="x" size={15} class="text-zinc-400" />{t('lists.clearDue')}
      </button>
    {/if}
    <label class="{menuItemCls} relative cursor-pointer">
      <Icon name="user" size={15} class="text-zinc-400" />{it.assignee_name ?? t('lists.assign')}
      <select class="absolute inset-0 cursor-pointer opacity-0" value={it.assignee_id ?? ''} onchange={(e) => (assign(it, Number(e.currentTarget.value) || null), (menu = null))}>
        <option value="">—</option>
        {#each assignees as a (a.id)}<option value={a.id}>{a.name}</option>{/each}
      </select>
    </label>
    <button type="button" class={menuItemCls} role="menuitem" onclick={() => (indent(it, 1), (menu = null))} disabled={it.indent >= 4}>
      <Icon name="arrowRight" size={15} class="text-zinc-400" />{t('lists.indent')}
    </button>
    {#if it.indent > 0}
      <button type="button" class={menuItemCls} role="menuitem" onclick={() => (indent(it, -1), (menu = null))}>
        <Icon name="arrowRight" size={15} class="rotate-180 text-zinc-400" />{t('lists.outdent')}
      </button>
    {/if}
    <button type="button" class="{menuItemCls} text-red-600 dark:text-red-400" role="menuitem" onclick={() => (remove(it), (menu = null))}>
      <Icon name="trash" size={15} />{t('lists.deleteItem')}
    </button>
  </ContextMenu>
{/if}
