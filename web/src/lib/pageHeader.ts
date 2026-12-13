// The page header of the main pages (PageHeader.svelte): its props and pure
// helpers. Two layouts render the same props: the full header (title row plus a
// toolbar strip, PageHeaderFull.svelte) and the compact one (one row of icons,
// PageHeaderCompact.svelte; Settings → Appearance → "Compact page header").
import type { ComponentProps, Snippet } from 'svelte';
import type Icon from './components/Icon.svelte';
import type { FilterId, FilterItem } from './components/FilterDropdown.svelte';

export type IconName = ComponentProps<typeof Icon>['name'];
export interface HeaderView {
  key: string;
  label: string;
  icon: IconName;
  count?: number;
}
/** Multi-select filter (checkable entries) or single choice (e.g. "Group by"). */
export type HeaderFilter =
  | { key: string; label: string; items: FilterItem[]; value: FilterId[] | null; onchange: (v: FilterId[] | null) => void; none?: boolean }
  | { key: string; label: string; options: { value: string; label: string }[]; value: string; defaultValue?: string; onchange: (v: string) => void };
export interface QuickFilter {
  key: string;
  label: string;
  count?: number;
  active: boolean;
  color?: string; // colored square before the label (e.g. template categories)
}
export interface HeaderProps {
  icon: IconName;
  title: string;
  subtitle?: string | Snippet;
  views?: HeaderView[];
  activeView?: string;
  onViewChange?: (key: string) => void;
  primaryAction?: { label: string; onClick: (e: MouseEvent) => void; icon?: IconName }; // icon: default "plus"
  extraActions?: { label: string; icon: IconName; onClick: (e: MouseEvent) => void; testid?: string }[]; // buttons left of sorting
  reservePrimary?: boolean; // views with and without primary action: keep its space (stable layout)
  searchPlaceholder: string;
  searchValue: string;
  noSearch?: boolean; // page without free-text search (e.g. reporting)
  onSearch: (q: string) => void;
  filters?: HeaderFilter[];
  quickFilters?: QuickFilter[];
  onQuickFilter?: (key: string) => void;
  onSaveView?: (name: string) => unknown;
  sortOptions?: { value: string; label: string }[];
  activeSort?: string;
  onSortChange?: (v: string) => void;
  collapsed?: boolean;
  onToggleCollapse?: () => void; // without it there is no expand/collapse button
  collapseDisabled?: boolean;
  displayOptions?: { key: string; label: string; value: boolean }[]; // "Display" popover (per page)
  onDisplayChange?: (key: string, value: boolean) => void;
  zoomPage?: import('$lib/pageZoom').ZoomPage; // "− 100 % +": content size of this page
}

/** "Freitag, 06.11.2026": weekday in the UI language, date always dd.mm.yyyy. */
export function headerDate(d: Date, loc: string): string {
  const wd = d.toLocaleDateString(loc, { weekday: 'long' });
  const dd = String(d.getDate()).padStart(2, '0');
  const mm = String(d.getMonth() + 1).padStart(2, '0');
  return `${wd.charAt(0).toUpperCase()}${wd.slice(1)}, ${dd}.${mm}.${d.getFullYear()}`;
}

/** Is a filter active (differs from "all" / its default)? */
export const filterActive = (f: HeaderFilter) => ('items' in f ? f.value !== null : f.defaultValue !== undefined && f.value !== f.defaultValue);

/** Chip filter of the compact header: null = "All". A chip picked while "All" is on
 *  selects only it; otherwise it toggles; no chip or every chip left = "All" again. */
export function toggleChip(value: FilterId[] | null, id: FilterId, all: readonly FilterId[]): FilterId[] | null {
  if (value === null) return all.length === 1 ? null : [id];
  const next = value.includes(id) ? value.filter((x) => x !== id) : [...value, id];
  return next.length === 0 || all.every((x) => next.includes(x)) ? null : next;
}
