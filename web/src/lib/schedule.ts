// Schedule views of the overview (Calendar, Timeline): the pure model behind
// both components. Colors per customer, groups of the timeline, the visible
// range of the timeline zoom and the bars of a calendar week packed into lanes.
// Day numbers come from dates.ts; a project's period from projectQuery.
import { addMonths, mondayOf, monthStart } from './dates';
import { CARD_HEX, parseCardColor, type CardColor } from './cardColors';
import { calendarSpan, NO_OWNER, timelineRange, BOARD_STATUSES, type OvCustomer, type OvProject } from './projectQuery';
import type { ProjectStatus, SidebarCustomer } from './types';

// ---- Colors ------------------------------------------------------------------------------

// fallback colors for customers without their own: neighbours (by id) get clearly different hues
const FALLBACK: readonly CardColor[] = ['blue', 'orange', 'green', 'violet', 'red', 'teal', 'pink', 'amber', 'indigo', 'lime', 'cyan', 'yellow'];

/** Color of a customer in the schedule views (#rrggbb): its shared customer color, otherwise one picked by id. */
export function customerHex(c: Pick<SidebarCustomer, 'id' | 'color'>): string {
  const own = c.color ? parseCardColor(c.color) : null;
  return CARD_HEX[own ? own.base : FALLBACK[Math.abs(c.id) % FALLBACK.length]];
}

/** The color with an alpha (0–1) as #rrggbbaa. */
export const tint = (hex: string, alpha: number) =>
  hex +
  Math.round(Math.min(1, Math.max(0, alpha)) * 255)
    .toString(16)
    .padStart(2, '0');

/** Customers with dated projects in the given list, in order, with their color (calendar legend). */
export function legend(projects: OvProject[]): { id: number; name: string; color: string }[] {
  const seen = new Map<number, { id: number; name: string; color: string }>();
  for (const p of projects) if (p.due_date && !seen.has(p.customer.id)) seen.set(p.customer.id, { id: p.customer.id, name: p.customer.name, color: customerHex(p.customer) });
  return [...seen.values()];
}

// ---- Timeline: zoom and range --------------------------------------------------------------

export type TimelineZoom = 'week' | 'month' | 'quarter';
export const TIMELINE_ZOOMS: readonly TimelineZoom[] = ['week', 'month', 'quarter'];

/** Older stored zoom values (14 / 30 / 60 days, months) map to the nearest current one. */
export function parseZoom(v: unknown): TimelineZoom {
  if (TIMELINE_ZOOMS.includes(v as TimelineZoom)) return v as TimelineZoom;
  if (v === '60d' || v === 'months') return 'quarter';
  return 'month';
}

/** Anchor of a zoom for a day: its Monday (week) or the first of its month (month, quarter). */
export const zoomAnchor = (z: TimelineZoom, day: number) => (z === 'week' ? mondayOf(day) : monthStart(day));

/** Shown days [from, to) of a zoom at an anchor (see zoomAnchor): whole weeks Monday to Sunday. */
export function zoomRange(z: TimelineZoom, anchor: number): [number, number] {
  if (z === 'week') return [anchor, anchor + 7];
  const from = mondayOf(anchor);
  const last = addMonths(anchor, z === 'month' ? 1 : 3) - 1; // last day of the month / quarter
  return [from, mondayOf(last) + 7];
}

/** The anchor one step back or forward: a week, a month or three months. */
export const zoomShift = (z: TimelineZoom, anchor: number, dir: -1 | 1) => (z === 'week' ? anchor + dir * 7 : addMonths(anchor, dir * (z === 'month' ? 1 : 3)));

// ---- Timeline: groups ------------------------------------------------------------------------

export type TimelineGroupBy = 'customer' | 'status' | 'owner' | 'none';
export const TIMELINE_GROUPS: readonly TimelineGroupBy[] = ['customer', 'status', 'owner', 'none'];

export interface TimelineGroup {
  key: string;
  label: string;
  color: string; // dot color ("" = none; status groups use the status dot)
  status: ProjectStatus | null; // grouped by status
  customer: SidebarCustomer | null; // the header links to it when grouped by customer
  projects: OvProject[];
}

const byStart = (a: OvProject, b: OvProject) => timelineRange(a)[0] - timelineRange(b)[0] || a.name.localeCompare(b.name);

/** Timeline rows grouped by customer (overview order), status (board order), person responsible
 *  (by name, nobody last) or not at all; projects by start, then name; empty groups are left out. */
export function timelineGroups(
  groups: OvCustomer[],
  by: TimelineGroupBy,
  labels: { status: (s: ProjectStatus) => string; noOwner: string; all: string }
): TimelineGroup[] {
  const all = groups.flatMap((g) => g.projects);
  let out: TimelineGroup[];
  if (by === 'customer') out = groups.map((g) => ({ key: `c${g.customer.id}`, label: g.customer.name, color: customerHex(g.customer), status: null, customer: g.customer, projects: g.projects }));
  else if (by === 'status')
    out = BOARD_STATUSES.map((s) => ({ key: `s${s}`, label: labels.status(s), color: '', status: s, customer: null, projects: all.filter((p) => p.status === s) }));
  else if (by === 'owner') {
    const owners = new Map<number, string>();
    for (const p of all) owners.set(p.owner_id ?? NO_OWNER, p.owner_id ? p.owner_name : labels.noOwner);
    out = [...owners]
      .sort(([a, an], [b, bn]) => Number(a === NO_OWNER) - Number(b === NO_OWNER) || an.localeCompare(bn))
      .map(([id, name]) => ({ key: `o${id}`, label: name, color: '', status: null, customer: null, projects: all.filter((p) => (p.owner_id ?? NO_OWNER) === id) }));
  } else out = [{ key: 'all', label: labels.all, color: '', status: null, customer: null, projects: all }];
  return out.filter((g) => g.projects.length).map((g) => ({ ...g, projects: [...g.projects].sort(byStart) }));
}

// ---- Calendar: bars of a week in lanes ---------------------------------------------------------

export interface WeekBar {
  project: OvProject;
  start: number; // first column 0–6 (Monday = 0)
  end: number; // last column 0–6
  fromBefore: boolean; // the period started in an earlier week
  toAfter: boolean; // the period goes on in a later week
  lane: number;
}

/** Bars of the projects whose period (projectQuery.calendarSpan) touches the week starting at
 *  `monday`: earlier starts and longer bars first, each in the first lane where it fits. */
export function weekBars(projects: OvProject[], monday: number): WeekBar[] {
  const sunday = monday + 6;
  const bars: Omit<WeekBar, 'lane'>[] = [];
  for (const p of projects) {
    const days = calendarSpan(p);
    if (!days.length) continue;
    const s = days[0],
      e = days[days.length - 1];
    if (e < monday || s > sunday) continue;
    bars.push({ project: p, start: Math.max(s, monday) - monday, end: Math.min(e, sunday) - monday, fromBefore: s < monday, toAfter: e > sunday });
  }
  bars.sort((a, b) => a.start - b.start || b.end - b.start - (a.end - a.start) || a.project.name.localeCompare(b.project.name));
  const laneEnds: number[] = []; // last used column per lane
  return bars.map((b) => {
    let lane = laneEnds.findIndex((end) => end < b.start);
    if (lane < 0) lane = laneEnds.push(b.end) - 1;
    else laneEnds[lane] = b.end;
    return { ...b, lane };
  });
}
