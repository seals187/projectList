<script lang="ts">
  // The owner links a list to a project (everyone with access to the customer
  // then sees it) or removes the link (personal list again).
  import { errorText } from '$lib/api';
  import { workspace, sidebar } from '$lib/workspace.svelte';
  import { toast } from '$lib/toasts.svelte';
  import { t } from '$lib/i18n.svelte';
  import Icon from './Icon.svelte';

  let {
    id,
    title,
    projectId,
    onclose,
    ondone
  }: {
    id: number;
    title: string;
    projectId: number | null;
    onclose: () => void;
    ondone?: (projectId: number | null) => void;
  } = $props();

  // svelte-ignore state_referenced_locally
  let selected = $state<number | ''>(projectId ?? '');
  let busy = $state(false);
  let dialog = $state<HTMLDialogElement>();

  $effect(() => {
    dialog?.showModal();
  });

  // not archived projects, grouped by customer
  const groups = $derived(
    sidebar.customers
      .map((c) => ({ name: c.name, projects: c.projects.filter((p) => p.status !== 'archived') }))
      .filter((g) => g.projects.length)
  );

  async function link(target: number | null) {
    busy = true;
    try {
      await workspace.linkChecklist(id, target);
      ondone?.(target);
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
  <form
    class="space-y-4 p-5"
    onsubmit={(e) => {
      e.preventDefault();
      if (selected !== '') link(selected);
    }}>
    <div class="flex items-center justify-between">
      <h2 class="text-base font-semibold">{t('lists.linkTitle', { name: title })}</h2>
      <button type="button" class="btn-ghost px-1.5!" onclick={() => dialog?.close()} aria-label={t('common.cancel')}><Icon name="x" size={16} /></button>
    </div>
    <select class="input" bind:value={selected} data-testid="link-project">
      <option value="" disabled>{t('lists.chooseProject')}</option>
      {#each groups as g (g.name)}
        <optgroup label={g.name}>
          {#each g.projects as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
        </optgroup>
      {/each}
    </select>
    <p class="text-[13px] text-zinc-500">{t('lists.linkHint')}</p>
    <div class="flex flex-wrap justify-end gap-2 pt-1">
      {#if projectId}
        <button type="button" class="btn-ghost mr-auto" disabled={busy} onclick={() => link(null)}>{t('lists.unlink')}</button>
      {/if}
      <button type="button" class="btn-ghost" onclick={() => dialog?.close()}>{t('common.cancel')}</button>
      <button type="submit" class="btn-primary" disabled={busy || selected === '' || selected === projectId}>{t('common.save')}</button>
    </div>
  </form>
</dialog>
