// Own order and folders of sidebar sections (pref "views_layout": the saved
// views), synced per user; saved immediately, errors as a toast. The favorites
// keep their folders in the DB (favorite groups, FavoritesSection).
import { parseLayout, type FavLayout } from './favLayout';
import { syncedPref, type SyncedPref } from './syncedPref.svelte';

export type LayoutPrefKey = 'views_layout';

export const layoutPrefs: Record<LayoutPrefKey, SyncedPref<FavLayout>> = {
  views_layout: syncedPref('views_layout', { parse: parseLayout, debounce: 0 })
};
