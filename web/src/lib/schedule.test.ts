import { describe, expect, it } from 'vitest';
import { customerHex, legend, parseZoom, timelineGroups, tint, weekBars, zoomAnchor, zoomRange, zoomShift } from './schedule';
import { buildOverview } from './projectQuery';
import { CARD_HEX } from './cardColors';
import { fromDay, toDay } from './dates';
import type { SidebarCustomer, SidebarProject } from './types';

function proj(id: number, over: Partial<SidebarProject> = {}): SidebarProject {
  return {
    id,
    name: `P${id}`,
    status: 'active',
    start_date: null,
    due_date: null,
    created_at: '2026-11-01',
    include_in_customer_progress: true,
    tag_ids: [],
    owner_id: null,
    owner_name: '',
    board_position: 0,
    background: '',
    total: 4,
    done: 1,
    checklists: [],
    tables: [],
    ...over
  };
}
const cust = (id: number, name: string, projects: SidebarProject[], color = ''): SidebarCustomer => ({ id, name, location: '', background: '', color, color_everywhere: false, projects });
const projects = (customers: SidebarCustomer[]) => buildOverview(customers, {}).flatMap((g) => g.projects);
const labels = { status: (s: string) => s.toUpperCase(), noOwner: 'Nobody', all: 'All' };

describe('schedule colors', () => {
  it('customer color: its own (also "-strong"), otherwise a stable pick by id', () => {
    expect(customerHex({ id: 1, color: 'teal' })).toBe(CARD_HEX.teal);
    expect(customerHex({ id: 1, color: 'blue-strong' })).toBe(CARD_HEX.blue);
    expect(customerHex({ id: 7, color: '' })).toBe(customerHex({ id: 7, color: 'nonsense' }));
    expect(customerHex({ id: 7, color: '' })).not.toBe(CARD_HEX.gray);
    expect(customerHex({ id: 1, color: '' })).not.toBe(customerHex({ id: 2, color: '' }));
    expect(tint('#ff0000', 0.25)).toBe('#ff000040');
  });

  it('legend: customers with dated projects, once each, in order', () => {
    const ps = projects([cust(2, 'B', [proj(1, { due_date: '2026-12-01' }), proj(2, { due_date: '2026-12-02' })]), cust(3, 'C', [proj(3)])]);
    expect(legend(ps).map((l) => l.name)).toEqual(['B']);
  });
});

describe('timeline zoom', () => {
  const day = toDay('2026-12-13'); // Sunday
  it('week: Monday to Sunday of the week; month: whole weeks around the month', () => {
    expect(zoomRange('week', zoomAnchor('week', day)).map(fromDay)).toEqual(['2026-12-07', '2026-12-14']);
    expect(zoomRange('month', zoomAnchor('month', day)).map(fromDay)).toEqual(['2026-11-30', '2027-01-04']);
  });
  it('quarter: three months from the shown month, steps of three months', () => {
    const a = zoomAnchor('quarter', day);
    expect(zoomRange('quarter', a).map(fromDay)).toEqual(['2026-11-30', '2027-03-01']);
    expect(fromDay(zoomShift('quarter', a, 1))).toBe('2027-03-01');
    expect(fromDay(zoomShift('week', zoomAnchor('week', day), -1))).toBe('2026-11-30');
  });
  it('old stored zoom values map to the nearest one', () => {
    expect(parseZoom('30d')).toBe('month');
    expect(parseZoom('14d')).toBe('month');
    expect(parseZoom('months')).toBe('quarter');
    expect(parseZoom('week')).toBe('week');
    expect(parseZoom(null)).toBe('month');
  });
});

describe('timeline groups', () => {
  const customers = [
    cust(1, 'Alpha', [proj(1, { name: 'late', start_date: '2026-12-10', owner_id: 5, owner_name: 'Zoe' }), proj(2, { name: 'early', start_date: '2026-12-01', status: 'blocked' })]),
    cust(2, 'Beta', [proj(3, { owner_id: 4, owner_name: 'Anna', status: 'blocked' })]),
    cust(3, 'Empty', [])
  ];
  const groups = buildOverview(customers, {});
  const shape = (by: Parameters<typeof timelineGroups>[1]) => timelineGroups(groups, by, labels).map((g) => `${g.label}:${g.projects.map((p) => p.id).join(',')}`);

  it('by customer: overview order, projects by start, empty customers left out', () => {
    expect(shape('customer')).toEqual(['Alpha:2,1', 'Beta:3']);
  });
  it('by status: board order with only used statuses', () => {
    expect(shape('status')).toEqual(['ACTIVE:1', 'BLOCKED:3,2']);
  });
  it('by person responsible: by name, nobody last; or no groups at all', () => {
    expect(shape('owner')).toEqual(['Anna:3', 'Zoe:1', 'Nobody:2']);
    expect(shape('none')).toEqual(['All:3,2,1']);
  });
});

describe('calendar week bars', () => {
  const monday = toDay('2026-12-14');
  it('a period across weeks is cut at the week edges and marked', () => {
    const ps = projects([cust(1, 'A', [proj(1, { start_date: '2026-12-10', due_date: '2026-12-15' }), proj(2, { start_date: '2026-12-20', due_date: '2026-12-22' })])]);
    const bars = weekBars(ps, monday);
    expect(bars.map((b) => [b.project.id, b.start, b.end, b.fromBefore, b.toAfter])).toEqual([
      [1, 0, 1, true, false],
      [2, 6, 6, false, true]
    ]);
  });
  it('bars share a lane when they do not overlap', () => {
    const ps = projects([
      cust(1, 'A', [
        proj(1, { start_date: '2026-12-14', due_date: '2026-12-15' }),
        proj(2, { start_date: '2026-12-15', due_date: '2026-12-17' }),
        proj(3, { due_date: '2026-12-18' }),
        proj(4) // no due date: not in the grid
      ])
    ]);
    expect(weekBars(ps, monday).map((b) => [b.project.id, b.lane])).toEqual([
      [1, 0],
      [2, 1],
      [3, 0]
    ]);
  });
});
