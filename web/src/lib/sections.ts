// Progress of a checklist and its sections (see GLOSSARY.md "Section"): the
// one place for what counts (entries, not headings or other blocks), when a
// checklist is complete or has open entries, and how headings group the
// blocks below them. The displays read different views of one model:
// - simple display: every heading is a section with the entries directly
//   below it (simpleSections in listsModel);
// - detailed display: a heading's section reaches to the next heading of the
//   same or a higher level, sub-sections included (headingStats);
// - page sidebar: the H1 sections (computeSections).
import { headingLevel } from './blocks';
import type { Kind, Row } from './types';

export type Progress = {
  done: number;
  total: number;
};

/** Complete: it has entries and all are checked off (an empty checklist is not). Same rule as service.ChecklistComplete. */
export const isComplete = (p: Progress) => p.total > 0 && p.done === p.total;

/** Has entries still to check off (an empty checklist has none). */
export const hasOpenEntries = (p: Progress) => p.done < p.total;

type Counted = Row & { done_at?: string | null };

/** Progress of blocks: only entries (kind 'item') count. */
export function countProgress(items: readonly Counted[]): Progress {
  let done = 0,
    total = 0;
  for (const it of items) {
    if (it.kind !== 'item') continue;
    total++;
    if (it.done_at) done++;
  }
  return { done, total };
}

export interface Section<T extends Counted = Counted> {
  heading: T | null; // null: the blocks before the first heading
  level: number; // 1–4, 0 for the leading part
  entries: T[]; // entries directly below the heading (up to the next heading of any level)
  own: Progress; // of `entries`
  all: Progress; // of the whole section, sub-sections included
  blocks: number; // blocks in the whole section, sub-sections included
}

/** The sections of a checklist in order; the first one is the part before the first heading. */
export function sectionsOf<T extends Counted>(rows: readonly T[]): Section<T>[] {
  const lead: Section<T> = { heading: null, level: 0, entries: [], own: { done: 0, total: 0 }, all: { done: 0, total: 0 }, blocks: 0 };
  const out: Section<T>[] = [lead];
  const open: Section<T>[] = []; // headings whose section the current block is in
  let cur = lead;
  for (const r of rows) {
    const lvl = headingLevel(r.kind as Kind);
    if (lvl) while (open.length && open[open.length - 1].level >= lvl) open.pop();
    for (const o of open) o.blocks++;
    if (lvl) {
      cur = { heading: r, level: lvl, entries: [], own: { done: 0, total: 0 }, all: { done: 0, total: 0 }, blocks: 0 };
      out.push(cur);
      open.push(cur);
      continue;
    }
    if (r.kind !== 'item') continue;
    cur.entries.push(r);
    count(cur.own, r);
    if (cur === lead) count(lead.all, r);
    for (const o of open) count(o.all, r);
  }
  return out;
}

function count(p: Progress, r: Counted) {
  p.total++;
  if (r.done_at) p.done++;
}

export interface HeadingStat extends Progress {
  blocks: number; // blocks in the section (up to the next heading of the same or higher level)
}

/** Detailed display: progress and size per heading id, sub-sections included. */
export function headingStats(rows: readonly Counted[]): Map<number, HeadingStat> {
  const out = new Map<number, HeadingStat>();
  for (const s of sectionsOf(rows)) if (s.heading) out.set(s.heading.id, { blocks: s.blocks, ...s.all });
  return out;
}

export interface SectionStat extends Progress {
  id: number;
  title: string;
}

/** Page sidebar: the H1 sections with the progress of everything up to the next H1. */
export function computeSections(items: readonly Counted[], idOf: (r: Row) => number = (r) => r.id): SectionStat[] {
  return sectionsOf(items)
    .filter((s) => s.level === 1)
    .map((s) => ({ id: idOf(s.heading!), title: s.heading!.title, ...s.all }));
}
