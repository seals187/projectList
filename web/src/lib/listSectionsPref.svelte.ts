// Synced per-user pref "list_sections": the sections of simple lists the user
// opened or closed, the same on every device. See listsModel.ts.
import { parseSectionPref, sectionChoice, setSectionChoice } from './listsModel';
import { syncedPref } from './syncedPref.svelte';

const pref = syncedPref('list_sections', { parse: parseSectionPref, debounce: 400 });

export const sectionOpen = (headingId: number) => sectionChoice(pref.value, headingId);
export const setSectionOpen = (headingId: number, open: boolean) => pref.set((p) => setSectionChoice(p, headingId, open));
