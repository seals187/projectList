<script lang="ts" module>
  // Re-exported so the pages keep importing everything from the component.
  export { headerDate, filterActive, type HeaderFilter, type HeaderProps, type HeaderView, type QuickFilter, type IconName } from '$lib/pageHeader';
</script>

<script lang="ts">
  // The one header of the main pages (overview, my tasks, lists, customers,
  // templates, archive, reporting): the full layout (title row and toolbar strip)
  // or, with Settings → Appearance → "Compact page header", one row of icons.
  import type { HeaderProps } from '$lib/pageHeader';
  import { prefs } from '$lib/state.svelte';
  import PageHeaderFull from './PageHeaderFull.svelte';
  import PageHeaderCompact from './PageHeaderCompact.svelte';

  let props: HeaderProps = $props();
</script>

{#if prefs.compactHeader}
  <PageHeaderCompact {...props} />
{:else}
  <PageHeaderFull {...props} />
{/if}
