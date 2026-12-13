<script lang="ts">
  // The owner shares a personal list with selected users, each with an access
  // (see GLOSSARY.md "Access"): read only, or read and edit (the default).
  import { api, errorText } from '$lib/api';
  import { workspace } from '$lib/workspace.svelte';
  import { session } from '$lib/session.svelte';
  import { toast } from '$lib/toasts.svelte';
  import { t } from '$lib/i18n.svelte';
  import type { Share, ShareAccess } from '$lib/types';
  import Avatar from './Avatar.svelte';
  import Icon from './Icon.svelte';

  type Person = { id: number; name: string };
  let {
    id,
    title,
    shares,
    onclose,
    ondone
  }: {
    id: number;
    title: string;
    shares: Share[];
    onclose: () => void;
    ondone?: (shares: Share[]) => void;
  } = $props();

  // picked users and their access
  // svelte-ignore state_referenced_locally
  let picked = $state(new Map<number, ShareAccess>(shares.map((s) => [s.id, s.access])));
  let users = $state<Person[]>([]);
  let filter = $state('');
  let busy = $state(false);
  let dialog = $state<HTMLDialogElement>();

  $effect(() => {
    dialog?.showModal();
    api
      .get<Person[]>('/users/directory')
      .then((u) => (users = u.filter((x) => x.id !== session.user?.id)))
      .catch((e) => toast(errorText(e)));
  });

  const shown = $derived(users.filter((u) => u.name.toLowerCase().includes(filter.trim().toLowerCase())));

  function flip(uid: number) {
    const m = new Map(picked);
    if (m.has(uid)) m.delete(uid);
    else m.set(uid, 'edit');
    picked = m;
  }

  function setAccess(uid: number, access: ShareAccess) {
    picked = new Map(picked).set(uid, access);
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    try {
      const r = await workspace.shareChecklist(
        id,
        [...picked].map(([user_id, access]) => ({ user_id, access }))
      );
      ondone?.(r);
      dialog?.close();
    } catch (err) {
      toast(errorText(err));
    } finally {
      busy = false;
    }
  }
</script>

<dialog
  bind:this={dialog}
  {onclose}
  onclick={(e) => e.target === dialog && dialog?.close()}
  class="m-auto w-[min(28rem,calc(100vw-2rem))] rounded-xl border border-zinc-200 bg-white p-0 text-zinc-900 shadow-xl backdrop:bg-zinc-950/30 dark:border-zinc-800 dark:bg-zinc-900 dark:text-zinc-100">
  <form onsubmit={save} class="space-y-4 p-5">
    <div class="flex items-center justify-between">
      <h2 class="text-base font-semibold">{t('lists.shareTitle', { name: title })}</h2>
      <button type="button" class="btn-ghost px-1.5!" onclick={() => dialog?.close()} aria-label={t('common.cancel')}><Icon name="x" size={16} /></button>
    </div>
    <p class="text-[13px] text-zinc-500">{t('lists.shareHint')}</p>
    {#if users.length > 8}
      <input class="input" placeholder={t('nav.search')} bind:value={filter} />
    {/if}
    <ul class="max-h-72 space-y-0.5 overflow-y-auto">
      {#each shown as u (u.id)}
        {@const access = picked.get(u.id)}
        <li class="flex items-center gap-2 rounded-md pr-1 hover:bg-zinc-50 dark:hover:bg-zinc-800">
          <label class="flex min-w-0 flex-1 cursor-pointer items-center gap-2.5 px-2 py-1.5">
            <input type="checkbox" checked={!!access} onchange={() => flip(u.id)} />
            <Avatar name={u.name} id={u.id} size={22} />
            <span class="truncate">{u.name}</span>
          </label>
          {#if access}
            <select
              class="input w-auto! py-0.5! text-[12px]!"
              value={access}
              onchange={(e) => setAccess(u.id, e.currentTarget.value as ShareAccess)}
              aria-label={t('lists.access', { name: u.name })}
              data-testid="share-access-{u.id}">
              <option value="edit">{t('lists.access.edit')}</option>
              <option value="view">{t('lists.access.view')}</option>
            </select>
          {/if}
        </li>
      {/each}
    </ul>
    <div class="flex justify-end gap-2 pt-1">
      <button type="button" class="btn-ghost" onclick={() => dialog?.close()}>{t('common.cancel')}</button>
      <button type="submit" class="btn-primary" disabled={busy}>{t('common.save')}</button>
    </div>
  </form>
</dialog>
