<script lang="ts">
  // A checklist in its display (see GLOSSARY.md): a list (simple display,
  // SimpleList) or a detailed checklist (BlockEditor). Used as the page
  // /checklists/{id} and, embedded, in the right pane of the "Lists" page.
  // Actions (share, link, display, template, delete): ChecklistMenu.
  import { goto } from '$app/navigation';
  import { tick } from 'svelte';
  import { api, errorText } from '$lib/api';
  import { current } from '$lib/state.svelte';
  import { session } from '$lib/session.svelte';
  import { workspace } from '$lib/workspace.svelte';
  import { toast } from '$lib/toasts.svelte';
  import { fmtDate, locale, t } from '$lib/i18n.svelte';
  import { computeSections, countProgress } from '$lib/sections';
  import { relTime } from '$lib/relTime';
  import type { ChecklistDetail } from '$lib/types';
  import DetailHeader from './DetailHeader.svelte';
  import BlockEditor from './BlockEditor.svelte';
  import SimpleList from './SimpleList.svelte';
  import Editable from './Editable.svelte';
  import EntityIcon from './EntityIcon.svelte';
  import FavoriteStar from './FavoriteStar.svelte';
  import ConfirmButton from './ConfirmButton.svelte';
  import ChecklistMenu from './ChecklistMenu.svelte';
  import { menuTargetOfDetail, sectionCollapsed, sectionKey, simpleSections } from '$lib/listsModel';
  import { sectionOpen, setSectionsOpen } from '$lib/listSectionsPref.svelte';
  import Progress from './Progress.svelte';
  import SaveStatus from './SaveStatus.svelte';
  import AssigneePicker from './AssigneePicker.svelte';
  import Icon from './Icon.svelte';

  let { id, embedded = false, ondeleted }: { id: number; embedded?: boolean; ondeleted?: () => void } = $props();

  let data = $state<ChecklistDetail | null>(null);
  let notFound = $state(false);
  // the checklist menu (ChecklistMenu), or straight its link dialog
  let menu = $state<{ x: number; y: number; start: 'menu' | 'link' } | null>(null);

  $effect(() => {
    load(id);
  });

  async function load(id: number) {
    notFound = false;
    try {
      data = await api.get<ChecklistDetail>(`/checklists/${id}`);
      if (!embedded) {
        await tick();
        if (location.hash) document.querySelector(location.hash)?.scrollIntoView({ block: 'start' });
      }
    } catch {
      data = null;
      notFound = true;
    }
  }

  const editable = $derived(!!data?.can.edit);
  const simple = $derived(data?.checklist.display === 'simple');
  const personal = $derived(!!data && data.checklist.project_id === null);
  const progress = $derived(countProgress(data?.checklist.items ?? []));
  const due = $derived.by(() => {
    let max = '';
    for (const it of data?.checklist.items ?? []) if (it.kind === 'item' && it.due_date && it.due_date > max) max = it.due_date;
    return max;
  });
  const changed = $derived(data ? (relTime(data.checklist.updated_at, new Date(), locale()) ?? t('set.justNow')) : '');

  // H1 sections of a detailed checklist for the sidebar (page only)
  $effect(() => {
    if (embedded) return;
    current.checklistId = data?.checklist.id ?? null;
    current.sections = data && !simple ? computeSections(data.checklist.items) : [];
    return () => {
      current.checklistId = null;
      current.sections = [];
    };
  });

  // entry writes: the workspace's one path (it also reloads the progress elsewhere)
  const ops = $derived(workspace.itemOps(id));

  async function rename(title: string) {
    await workspace.renameChecklist(id, title);
    if (data) data.checklist.title = title;
  }

  async function assign(assigneeId: number | null) {
    if (!data) return;
    const prev = { id: data.checklist.assignee_id, name: data.checklist.assignee_name };
    data.checklist.assignee_id = assigneeId;
    data.checklist.assignee_name = data.assignees.find((a) => a.id === assigneeId)?.name ?? null;
    try {
      await workspace.assignChecklist(id, assigneeId);
    } catch (err) {
      data.checklist.assignee_id = prev.id;
      data.checklist.assignee_name = prev.name;
      toast(errorText(err));
    }
  }

  // the checklist is gone: back to its project or the lists
  function left(projectId = data?.project?.id) {
    if (ondeleted) ondeleted();
    else goto(projectId ? `/projects/${projectId}` : '/lists');
  }

  async function remove() {
    if (!data) return;
    const projectId = data.project?.id;
    try {
      await workspace.deleteChecklist(id);
      left(projectId);
    } catch (e) {
      toast(errorText(e));
    }
  }

  const canDelete = $derived(!!data?.can.delete);
  // shared with me: a personal list of someone else
  const sharedBy = $derived(data && personal && data.owner && data.owner.id !== session.user?.id ? data.owner.name : '');

  // a list: open or close all its sections (and the entries without one) at once,
  // stored like a single section
  const listSections = $derived(simple && data ? simpleSections(data.checklist.items).map((s) => ({ s, id: sectionKey(s, id) })) : []);
  const allClosed = $derived(listSections.length > 0 && listSections.every(({ s, id }) => sectionCollapsed(s, sectionOpen(id))));
</script>

{#snippet sectionsButton()}
  {#if listSections.length}
    <button
      type="button"
      class="btn-outline px-2!"
      onclick={() => setSectionsOpen(listSections.map((h) => h.id), allClosed)}
      title={t(allClosed ? 'ph.expandAll' : 'ph.collapseAll')}
      aria-label={t(allClosed ? 'ph.expandAll' : 'ph.collapseAll')}
      aria-expanded={!allClosed}
      data-testid="list-sections-toggle">
      <Icon name={allClosed ? 'chevronsUpDown' : 'chevronsDownUp'} size={16} />
    </button>
  {/if}
{/snippet}

{#snippet moreButton()}
  <button
    type="button"
    class="btn-outline px-2!"
    onclick={(e) => {
      const r = e.currentTarget.getBoundingClientRect();
      menu = menu ? null : { x: r.right - 260, y: r.bottom + 4, start: 'menu' };
    }}
    title={t('menu.actions')}
    aria-label={t('menu.actions')}
    data-testid="list-menu">
    <Icon name="dots" size={16} />
  </button>
{/snippet}

{#snippet linkButton()}
  {#if data?.can.link}
    <button type="button" class="btn-outline" onclick={() => (menu = { x: 0, y: 0, start: 'link' })} data-testid="list-link">
      <Icon name="link" size={14} />
      <span class="max-w-56 truncate">{data.project ? t('lists.linkedTo', { name: data.project.name }) : t('lists.link')}</span>
    </button>
  {/if}
{/snippet}

{#if notFound}
  <p class="text-zinc-500">{t('common.notFound')}</p>
{:else if data}
  {#if simple}
    <!-- Header of a list: title, star, context; progress and actions on the right -->
    <header class="mb-6 flex flex-wrap items-start justify-between gap-x-4 gap-y-3">
      <div class="min-w-0">
        <div class="flex min-w-0 items-center gap-3">
          {#if !embedded}<EntityIcon type="checklist" size="lg" />{/if}
          <h1 class="min-w-0 text-2xl leading-tight font-bold tracking-tight">
            <Editable value={data.checklist.title} required disabled={!editable} onsave={rename} inputClass="text-2xl! font-bold" />
          </h1>
          <FavoriteStar kind="checklist" id={data.checklist.id} />
        </div>
        <p class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-[13px] text-zinc-500 dark:text-zinc-400">
          {#if data.project}
            <a href="/projects/{data.project.id}" class="inline-flex items-center gap-1 rounded-md bg-blue-50 px-1.5 py-0.5 text-[12px] font-medium text-blue-700 hover:bg-blue-100 dark:bg-blue-950/60 dark:text-blue-300">
              <Icon name="folder" size={12} />{data.project.name}
            </a>
          {:else if sharedBy}
            <span>{t('lists.sharedBy', { name: sharedBy })}</span><span>·</span>
            {#if !editable}<span class="font-medium text-zinc-700 dark:text-zinc-300" data-testid="read-only">{t('lists.access.view')}</span><span>·</span>{/if}
          {:else}
            <span>{data.shares.length ? t('lists.sharedByMe') : t('lists.personal')}</span><span>·</span>
          {/if}
          {#if embedded}
            <span class="inline-flex items-center gap-2" data-testid="list-progress">
              <Progress done={progress.done} total={progress.total} width="w-24" label={false} />{t('lists.doneOf', progress)}
            </span>
            {#if data.project}<span>· {t('lists.alsoInProject')}</span>{/if}
          {:else}
            <span>{t('lists.simple')} · {t('lists.changed', { when: changed })}</span>
          {/if}
        </p>
      </div>
      <div class="flex shrink-0 items-center gap-2">
        {#if !embedded}
          <span class="mr-1 text-[13px] text-zinc-500 tabular-nums">{t('checklist.progress', progress)}</span>
          <span class="mr-2 w-24"><Progress done={progress.done} total={progress.total} label={false} /></span>
        {/if}
        {@render linkButton()}
        {@render sectionsButton()}
        {@render moreButton()}
      </div>
    </header>
  {:else}
    <DetailHeader type="checklist">
      {#snippet actions()}
        <SaveStatus />
        {@render linkButton()}
        {@render sectionsButton()}
        {@render moreButton()}
      {/snippet}
      {#snippet title()}
        <Editable value={data!.checklist.title} required disabled={!editable} onsave={rename} inputClass="font-serif text-2xl! font-bold" />
      {/snippet}
      {#snippet meta()}
        <FavoriteStar kind="checklist" id={data!.checklist.id} />
        <Progress done={progress.done} total={progress.total} label={false} />
        <span class="text-[13px] text-zinc-500 tabular-nums dark:text-zinc-400">
          {t('checklist.progress', progress)}{#if due}{' · '}{t('checklist.due', { date: fmtDate(due) })}{/if}
        </span>
        {#if sharedBy}
          <span class="text-[13px] text-zinc-500 dark:text-zinc-400">
            {t('lists.sharedBy', { name: sharedBy })}{#if !editable}{' · '}<span class="font-medium text-zinc-700 dark:text-zinc-300" data-testid="read-only">{t('lists.access.view')}</span>{/if}
          </span>
        {/if}
        {#if data!.project}
          <span class="ml-1">
            <AssigneePicker assignees={data!.assignees} value={data!.checklist.assignee_id} name={data!.checklist.assignee_name} disabled={!editable} onchange={assign} />
          </span>
        {/if}
      {/snippet}
    </DetailHeader>
  {/if}

  {#key `${data.checklist.id}:${data.checklist.display}`}
    {#if simple}
      <SimpleList bind:items={data.checklist.items} listId={id} {ops} {editable} assignees={data.assignees} onerror={() => load(id)} />
    {:else}
      <BlockEditor bind:items={data.checklist.items} {ops} {editable} collapseKey="checklist:{id}" assignees={data.assignees} onerror={() => load(id)} />
    {/if}
  {/key}

  {#if canDelete && !simple && !embedded}
    <div class="mt-16 border-t border-zinc-100 pt-4 dark:border-zinc-800">
      <ConfirmButton onconfirm={remove} label={t('checklist.delete')} confirmLabel={t('checklist.deleteConfirm')} />
    </div>
  {/if}

  {#if menu}
    <ChecklistMenu target={menuTargetOfDetail(data)} x={menu.x} y={menu.y} start={menu.start} openPage={embedded} openProject={embedded} onclose={() => (menu = null)} onchanged={() => load(id)} ondeleted={() => left()} />
  {/if}
{/if}
