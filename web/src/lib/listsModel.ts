// Lists (see GLOSSARY.md): the "Lists" page, the sidebar section "My lists"
// and the simple display of a checklist. Pure functions; the components render.
import { isHeading } from './blocks';
import { countProgress, hasOpenEntries, isComplete, sectionsOf } from './sections';
import type { ChecklistDetail, ChecklistMenuTarget, Item, Kind, ListEntry, SidebarChecklist } from './types';

// ---- Lists page and sidebar ------------------------------------------------------------

/** Filter chips of the "Lists" page. */
export type ListFilter = 'all' | 'personal' | 'project' | 'shared';
export const LIST_FILTERS: ListFilter[] = ['all', 'personal', 'project', 'shared'];

/** Where a list belongs: linked to a project, shared (by me or with me), or only mine. */
export function listCategory(l: ListEntry, me: number): Exclude<ListFilter, 'all'> {
  if (l.project_id !== null) return 'project';
  if (l.shared || l.owner_id !== me) return 'shared';
  return 'personal';
}

/** Lists of a filter chip whose title contains the query (case-insensitive); order kept. */
export function filterLists(lists: readonly ListEntry[], filter: ListFilter, query: string, me: number): ListEntry[] {
  const q = query.trim().toLowerCase();
  return lists.filter((l) => (filter === 'all' || listCategory(l, me) === filter) && (!q || l.title.toLowerCase().includes(q)));
}

/** Sidebar "My lists": the user's own personal lists, most recently changed first (max entries). */
export function myLists(lists: readonly ListEntry[], me: number, max = 5): ListEntry[] {
  return lists
    .filter((l) => l.project_id === null && l.owner_id === me)
    .sort((a, b) => b.updated_at.localeCompare(a.updated_at))
    .slice(0, max);
}

/** Badge of the "Lists" entry: lists the user can work on (may edit) with open entries. */
export const openListCount = (lists: readonly ListEntry[]) => lists.filter((l) => l.can.edit && hasOpenEntries(l)).length;

// ---- Checklist menu ----------------------------------------------------------------------

/** The checklist menu's view of a list of the "Lists". */
export const menuTargetOfList = (l: ListEntry): ChecklistMenuTarget => ({
  id: l.id,
  title: l.title,
  display: l.display,
  project: l.project_id === null ? null : { id: l.project_id, name: l.project_name },
  can: l.can,
  total: l.total,
  done: l.done
});

/** The checklist menu's view of a loaded checklist. */
export const menuTargetOfDetail = (d: ChecklistDetail): ChecklistMenuTarget => ({
  id: d.checklist.id,
  title: d.checklist.title,
  display: d.checklist.display,
  project: d.project,
  can: d.can,
  ...countProgress(d.checklist.items)
});

/** The checklist menu's view of a checklist of a project (sidebar data). */
export const menuTargetOfSidebar = (c: SidebarChecklist, project: { id: number; name: string }): ChecklistMenuTarget => ({
  id: c.id,
  title: c.title,
  display: c.display,
  project: { id: project.id, name: project.name },
  can: c.can,
  total: c.total,
  done: c.done
});

// ---- Simple display -------------------------------------------------------------------

/** Kinds the simple display shows: entries and headings (every level is a section). */
export const shownInSimple = (k: Kind) => k === 'item' || isHeading(k);

/** Number of blocks the simple display does not show (warning before switching to it). */
export const hiddenInSimple = (items: readonly Pick<Item, 'kind'>[]) => items.filter((i) => !shownInSimple(i.kind)).length;

export interface SimpleSection {
  heading: Item | null; // null: entries before the first heading
  items: Item[]; // all entries, done ones included
  done: number;
  total: number;
}

/**
 * Sections of the simple display (sectionsOf, own entries): every heading
 * starts one; blocks of other kinds are skipped. A leading section without
 * entries is dropped.
 */
export function simpleSections(items: readonly Item[]): SimpleSection[] {
  const sections = sectionsOf(items).map((s) => ({ heading: s.heading, items: s.entries, ...s.own }));
  if (sections[0].total === 0) sections.shift();
  return sections;
}

/**
 * Whether a section is collapsed: what the user chose (open), else collapsed
 * exactly when it is complete (isComplete). Entries without a section stay
 * open unless the user closed them.
 */
export function sectionCollapsed(s: SimpleSection, open: boolean | undefined): boolean {
  if (!s.heading) return open === false;
  return open === undefined ? isComplete(s) : !open;
}

/** Key of a section in the pref: its heading id; entries without a section: minus the list id. */
export const sectionKey = (s: SimpleSection, listId: number): number => (s.heading ? s.heading.id : -listId);

/**
 * Sections the user opened or closed by hand (synced pref "list_sections",
 * sectionKey). A section in neither list follows sectionCollapsed's default.
 */
export interface SectionPref {
  open: number[];
  closed: number[];
}

const MAX_SECTIONS = 300; // per state (open / closed); the oldest choices drop out

export function parseSectionPref(raw: unknown): SectionPref {
  const ids = (v: unknown) => (Array.isArray(v) ? v.filter((x): x is number => Number.isInteger(x)) : []);
  const r = raw as { open?: unknown; closed?: unknown } | null;
  return { open: ids(r?.open), closed: ids(r?.closed) };
}

/** The choice stored for a section: true open, false closed, undefined none. */
export function sectionChoice(p: SectionPref, id: number): boolean | undefined {
  if (p.open.includes(id)) return true;
  if (p.closed.includes(id)) return false;
  return undefined;
}

/** Stores a section as opened or closed (newest last). */
export function setSectionChoice(p: SectionPref, id: number, open: boolean): SectionPref {
  const open_ = p.open.filter((x) => x !== id);
  const closed = p.closed.filter((x) => x !== id);
  (open ? open_ : closed).push(id);
  return { open: open_.slice(-MAX_SECTIONS), closed: closed.slice(-MAX_SECTIONS) };
}

/** Quick entry: "# Title" adds a section, everything else an entry. */
export function parseQuickAdd(text: string): { kind: Kind; title: string } | null {
  const t = text.trim();
  if (!t) return null;
  const m = t.match(/^#+\s*(.*)$/);
  if (m) return m[1].trim() ? { kind: 'h2', title: m[1].trim() } : null;
  return { kind: 'item', title: t };
}

/**
 * Full order after a drag in the simple display: only the visible rows were
 * moved; every hidden block (entries of collapsed sections, text, code, …) stays right after
 * the visible row it followed (blocks before the first visible row stay first).
 */
export function mergeOrder(all: readonly number[], visible: ReadonlySet<number>, newVisible: readonly number[]): number[] {
  const lead: number[] = [];
  const follow = new Map<number, number[]>();
  let cur: number | null = null;
  for (const id of all) {
    if (visible.has(id)) {
      cur = id;
      follow.set(id, []);
    } else if (cur === null) lead.push(id);
    else follow.get(cur)!.push(id);
  }
  return [...lead, ...newVisible.flatMap((id) => [id, ...(follow.get(id) ?? [])])];
}
