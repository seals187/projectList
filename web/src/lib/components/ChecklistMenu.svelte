<script lang="ts">
  // The one menu of a checklist, wherever it is opened: the "…" button of
  // ChecklistView, a right click on a list of the "Lists" page or on a
  // checklist of "My tasks". What it offers follows `target.can`, which the
  // server decides (see ChecklistRights). Share, link and "save as template"
  // continue in a dialog or inside the menu; the entries are loaded only when
  // a step needs them (shares, the warning before the simple display).
  // The caller reloads its view on `onchanged` and leaves it on `ondeleted`.
  import { goto } from '$app/navigation';
  import { api, errorText } from '$lib/api';
  import { workspace } from '$lib/workspace.svelte';
  import { toast } from '$lib/toasts.svelte';
  import { t, type Key } from '$lib/i18n.svelte';
  import { isFavorite, toggleFavorite } from '$lib/navMemory.svelte';
  import { hiddenInSimple } from '$lib/listsModel';
  import type { ChecklistDetail, ChecklistMenuTarget, Display, Share, Template } from '$lib/types';
  import ContextMenu from './ContextMenu.svelte';
  import LinkListDialog from './LinkListDialog.svelte';
  import ShareListDialog from './ShareListDialog.svelte';
  import EntityIcon from './EntityIcon.svelte';
  import Icon from './Icon.svelte';

  let {
    target,
    x,
    y,
    openPage = false,
    openProject = false,
    start = 'menu',
    onclose,
    onchanged = () => {},
    ondeleted = () => {}
  }: {
    target: ChecklistMenuTarget;
    x: number;
    y: number;
    openPage?: boolean; // offer "Open as page" (the checklist is shown embedded or in a list)
    openProject?: boolean; // offer "Open project" (linked or project checklists)
    start?: 'menu' | 'link'; // 'link': straight to the link dialog (the "Link" button)
    onclose: () => void;
    onchanged?: () => void;
    ondeleted?: (id: number) => void;
  } = $props();

  const c = $derived(target);
  const personal = $derived(c.project === null);
  const fav = $derived(isFavorite('checklist', c.id));

  // what is open: the menu, a step inside it, or a dialog
  // svelte-ignore state_referenced_locally
  let mode = $state<'menu' | 'rename' | 'toSimple' | 'template' | 'delete' | 'link' | 'share'>(start);
  let name = $state('');
  let busy = $state(false);
  let hidden = $state(0); // blocks the simple display does not show (toSimple)
  let shares = $state<Share[]>([]);

  const detail = () => api.get<ChecklistDetail>(`/checklists/${c.id}`);

  // Closes the menu before a write. The caller may unmount this component on
  // close, and its props are getters into the caller's state: read the id and
  // the follow-up callback first.
  function closing(then: (id: number) => void) {
    const id = c.id;
    onclose();
    return { id, done: () => then(id) };
  }

  function open(href: string) {
    onclose();
    goto(href);
  }

  async function setDisplay(display: Display) {
    if (display === 'simple' && mode !== 'toSimple') {
      try {
        hidden = hiddenInSimple((await detail()).checklist.items);
      } catch (err) {
        toast(errorText(err));
        return;
      }
      if (hidden > 0) {
        mode = 'toSimple'; // warn first: blocks the simple list does not show
        return;
      }
    }
    const { id, done } = closing(onchanged);
    try {
      await workspace.setChecklistDisplay(id, display);
      done();
    } catch (err) {
      toast(errorText(err));
    }
  }

  async function share() {
    try {
      shares = (await detail()).shares;
      mode = 'share';
    } catch (err) {
      toast(errorText(err));
    }
  }

  async function rename(e: SubmitEvent) {
    e.preventDefault();
    const title = name.trim();
    if (!title || title === c.title) return;
    const { id, done } = closing(onchanged);
    try {
      await workspace.renameChecklist(id, title);
      done();
    } catch (err) {
      toast(errorText(err));
    }
  }

  async function saveAsTemplate(e: SubmitEvent) {
    e.preventDefault();
    if (!name.trim()) return;
    try {
      const tpl = await api.post<Template>(`/checklists/${c.id}/save-as-template`, { name: name.trim() });
      toast(t('checklist.templateSaved', { name: tpl.name }), 'info');
      onclose();
    } catch (err) {
      toast(errorText(err));
    }
  }

  const count = (n: number, one: Key, many: Key) => (n === 1 ? t(one) : t(many, { n }));
  async function remove() {
    busy = true;
    const title = c.title;
    const { id, done } = closing(ondeleted);
    try {
      await workspace.deleteChecklist(id);
      toast(t('checklist.deleted', { name: title }), 'info');
      done();
    } catch (err) {
      toast(errorText(err));
    }
  }

  const itemCls = 'flex w-full items-center gap-2.5 rounded-md px-2 py-1.5 text-left hover:bg-zinc-100 dark:hover:bg-zinc-800';
  const subCls = 'mx-1 mb-1.5 rounded-lg bg-zinc-50 p-1.5 dark:bg-zinc-800/50';
</script>

{#if mode === 'link'}
  <LinkListDialog id={c.id} title={c.title} projectId={c.project?.id ?? null} {onclose} ondone={onchanged} />
{:else if mode === 'share'}
  <ShareListDialog id={c.id} title={c.title} {shares} {onclose} ondone={onchanged} />
{:else}
  <ContextMenu {x} {y} label={c.title} {onclose}>
    <div class="mb-1 flex items-start gap-2.5 border-b border-zinc-100 px-2 pt-1 pb-2.5 dark:border-zinc-800">
      <EntityIcon type="checklist" size="sm" class="mt-0.5" />
      <div class="min-w-0 flex-1">
        <p class="truncate font-semibold">{c.title}</p>
        <p class="truncate text-xs text-zinc-500">{c.project ? c.project.name : t('lists.personal')}</p>
      </div>
      <span class="shrink-0 text-xs text-zinc-400 tabular-nums">{c.done}/{c.total}</span>
    </div>

    {#if mode === 'toSimple'}
      <div class="space-y-2 px-2 py-1.5 text-[13px]" role="alert">
        <p class="flex gap-2 text-amber-800 dark:text-amber-200"><Icon name="alert" size={16} class="shrink-0" />{t('lists.toSimpleWarn', { n: hidden })}</p>
        <div class="flex justify-end gap-2">
          <button type="button" class="btn-ghost" onclick={() => (mode = 'menu')}>{t('common.cancel')}</button>
          <button type="button" class="btn-primary" onclick={() => setDisplay('simple')} data-testid="confirm-simple">{t('lists.toSimple')}</button>
        </div>
      </div>
    {:else if mode === 'delete'}
      <div class="mx-1 mb-1 rounded-lg border border-red-200 bg-red-50 p-2.5 text-[13px] dark:border-red-500/30 dark:bg-red-500/10" role="alertdialog" aria-label={t('checklist.delete')} data-testid="checklist-delete-confirm">
        <p class="font-semibold text-red-700 dark:text-red-300">{t('checklist.deleteAsk', { name: c.title })}</p>
        {#if c.total}
          <p class="mt-1.5 flex gap-1.5 text-red-700 dark:text-red-300">
            <Icon name="alert" size={14} class="mt-0.5 shrink-0" />
            <span>{t('checklist.deleteWarn', { items: count(c.total, 'project.del.it1', 'project.del.itn') })}</span>
          </p>
        {/if}
        <p class="mt-1.5 text-zinc-500 dark:text-zinc-400">{t('common.irreversible')}</p>
        <div class="mt-2.5 flex justify-end gap-1.5">
          <button type="button" class="btn-outline py-1!" onclick={() => (mode = 'menu')}>{t('common.cancel')}</button>
          <!-- svelte-ignore a11y_autofocus -->
          <button type="button" class="btn bg-red-600 py-1! text-white hover:bg-red-700" onclick={remove} disabled={busy} autofocus data-testid="confirm-delete">{t('common.delete')}</button>
        </div>
      </div>
    {:else}
      {#if openPage}
        <button type="button" class={itemCls} role="menuitem" onclick={() => open(`/checklists/${c.id}`)}>
          <Icon name="external" size={15} class="text-zinc-400" />{t('lists.openPage')}
        </button>
      {/if}
      {#if openProject && c.project}
        <button type="button" class={itemCls} role="menuitem" onclick={() => open(`/projects/${c.project!.id}`)}>
          <Icon name="folder" size={15} class="text-zinc-400" />{t('menu.openProject')}
        </button>
      {/if}
      <button type="button" class={itemCls} role="menuitem" onclick={() => (toggleFavorite('checklist', c.id), onclose())}>
        <Icon name="star" size={15} class={fav ? 'fill-amber-400 text-amber-500' : 'text-zinc-400'} />{t(fav ? 'nav.removeFavorite' : 'nav.addFavorite')}
      </button>
      {#if c.can.edit}
        <button type="button" class={itemCls} role="menuitem" aria-expanded={mode === 'rename'} onclick={() => ((name = c.title), (mode = mode === 'rename' ? 'menu' : 'rename'))}>
          <Icon name="pencil" size={15} class="text-zinc-400" />{t('menu.rename')}
        </button>
        {#if mode === 'rename'}
          <form onsubmit={rename} class="{subCls} flex gap-1.5">
            <!-- svelte-ignore a11y_autofocus -->
            <input class="input py-1! text-[13px]!" bind:value={name} maxlength="200" autofocus aria-label={t('menu.rename')} />
            <button type="submit" class="btn-primary px-2! py-1!" disabled={!name.trim()} aria-label={t('common.save')}><Icon name="check" size={14} /></button>
          </form>
        {/if}
      {/if}
      {#if c.can.share}
        <button type="button" class={itemCls} role="menuitem" onclick={share} data-testid="list-share">
          <Icon name="users" size={15} class="text-zinc-400" />{t('lists.share')}
        </button>
      {/if}
      {#if c.can.link}
        <button type="button" class={itemCls} role="menuitem" onclick={() => (mode = 'link')} data-testid="menu-link">
          <Icon name="link" size={15} class="text-zinc-400" /><span class="truncate">{c.project ? t('lists.linkedTo', { name: c.project.name }) : t('lists.link')}</span>
        </button>
      {/if}
      {#if c.can.edit}
        {#if c.display === 'simple'}
          <button type="button" class={itemCls} role="menuitem" onclick={() => setDisplay('detailed')} data-testid="to-detailed">
            <Icon name="rows" size={15} class="text-zinc-400" />{t('lists.toDetailed')}
          </button>
        {:else}
          <button type="button" class={itemCls} role="menuitem" onclick={() => setDisplay('simple')} data-testid="to-simple">
            <Icon name="listChecks" size={15} class="text-zinc-400" />{t('lists.toSimple')}
          </button>
        {/if}
      {/if}
      {#if c.can.template}
        <button type="button" class={itemCls} role="menuitem" aria-expanded={mode === 'template'} onclick={() => ((name = c.title), (mode = mode === 'template' ? 'menu' : 'template'))}>
          <Icon name="template" size={15} class="text-zinc-400" />{t('checklist.saveAsTemplate')}
        </button>
        {#if mode === 'template'}
          <form onsubmit={saveAsTemplate} class="{subCls} flex gap-1.5">
            <!-- svelte-ignore a11y_autofocus -->
            <input class="input py-1! text-[13px]!" bind:value={name} maxlength="200" autofocus aria-label={t('checklist.saveAsTemplate')} />
            <button type="submit" class="btn-primary px-2! py-1!" disabled={!name.trim()} aria-label={t('common.save')}><Icon name="check" size={14} /></button>
          </form>
        {/if}
      {/if}
      {#if c.can.delete}
        <div class="my-1 border-t border-zinc-100 dark:border-zinc-800"></div>
        <button type="button" class="{itemCls} text-red-600 dark:text-red-400" role="menuitem" onclick={() => (mode = 'delete')} data-testid="menu-delete">
          <Icon name="trash" size={15} class="shrink-0" />{personal ? t('lists.delete') : t('checklist.delete')}
        </button>
      {/if}
    {/if}
  </ContextMenu>
{/if}
