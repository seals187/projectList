<script lang="ts">
  import { page } from '$app/state';
  import { sidebar } from '$lib/workspace.svelte';
  import ChecklistView from '$lib/components/ChecklistView.svelte';

  const id = $derived(Number(page.params.id));
  const title = $derived(
    sidebar.lists.find((l) => l.id === id)?.title ??
      sidebar.customers.flatMap((c) => c.projects).flatMap((p) => p.checklists).find((c) => c.id === id)?.title ??
      ''
  );
</script>

<svelte:head><title>{title ? `${title} · ` : ''}ProjectList</title></svelte:head>

{#key id}
  <ChecklistView {id} />
{/key}
