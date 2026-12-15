import { describe, expect, it } from 'vitest';
import { filterLists, hiddenInSimple, listCategory, myLists, openListCount, parseQuickAdd, parseSectionPref, sectionChoice, sectionCollapsed, sectionKey, setSectionChoice, simpleSections } from './listsModel';
import type { Item, Kind, ListEntry } from './types';

const ME = 1;

function entry(id: number, over: Partial<ListEntry> = {}): ListEntry {
  return {
    id, title: `List ${id}`, display: 'simple', project_id: null, project_name: '', customer_id: 0,
    owner_id: ME, owner_name: 'Me', shared: false, can: { edit: true, share: true, link: true, delete: true, template: true }, updated_at: `2026-12-${String(id).padStart(2, '0')}T10:00:00Z`, total: 2, done: 1, ...over
  };
}

let nextId = 1;
function item(kind: Kind, title: string, done = false): Item {
  return {
    id: nextId++, checklist_id: 9, kind, title, description: '', note_color: '', indent: 0, lang: '', position: nextId,
    assignee_id: null, assignee_name: null, due_date: null, done_at: done ? '2026-12-01T00:00:00Z' : null, done_by: null, done_by_name: null, status: ''
  };
}

describe('lists page', () => {
  const lists = [
    entry(1, { title: 'Heute erledigen' }),
    entry(2, { title: 'Go-Live', project_id: 7, project_name: 'test-project', customer_id: 3 }),
    entry(3, { title: 'Onboarding', shared: true }),
    entry(4, { title: 'Von Anna', owner_id: 2, owner_name: 'Anna' }),
    entry(5, { title: 'Erledigt', total: 3, done: 3 })
  ];

  it('categorizes lists: project, shared by me or with me, personal', () => {
    expect(lists.map((l) => listCategory(l, ME))).toEqual(['personal', 'project', 'shared', 'shared', 'personal']);
  });

  it('filters by chip and title', () => {
    expect(filterLists(lists, 'all', '', ME).map((l) => l.id)).toEqual([1, 2, 3, 4, 5]);
    expect(filterLists(lists, 'shared', '', ME).map((l) => l.id)).toEqual([3, 4]);
    expect(filterLists(lists, 'project', '', ME).map((l) => l.id)).toEqual([2]);
    expect(filterLists(lists, 'all', '  go-l ', ME).map((l) => l.id)).toEqual([2]);
  });

  it('my lists: own personal lists, newest change first, limited', () => {
    expect(myLists(lists, ME).map((l) => l.id)).toEqual([5, 3, 1]);
    expect(myLists(lists, ME, 2).map((l) => l.id)).toEqual([5, 3]);
  });

  it('counts lists with open entries the user may edit', () => {
    expect(openListCount(lists)).toBe(4);
    expect(openListCount([...lists, entry(6, { owner_id: 2, can: { edit: false, share: false, link: false, delete: false, template: false } })])).toBe(4); // shared read-only
  });
});

describe('simple display', () => {
  it('groups entries into sections and hides other blocks', () => {
    const items = [
      item('item', 'vorab'),
      item('h1', 'Vorbereitung'),
      item('item', 'a', true),
      item('code', 'echo'),
      item('item', 'b'),
      item('h3', 'Go-Live'),
      item('text', 'Hinweis'),
      item('item', 'c', true)
    ];
    const sections = simpleSections(items);
    expect(sections.map((s) => [s.heading?.title ?? null, s.items.map((i) => i.title), s.done, s.total])).toEqual([
      [null, ['vorab'], 0, 1],
      ['Vorbereitung', ['a', 'b'], 1, 2],
      ['Go-Live', ['c'], 1, 1]
    ]);
    expect(hiddenInSimple(items)).toBe(2);
  });

  it('drops an empty leading section', () => {
    const sections = simpleSections([item('h2', 'A'), item('item', 'x')]);
    expect(sections.map((s) => s.heading?.title)).toEqual(['A']);
  });

  it('collapses a section once all its entries are done, unless opened', () => {
    const [lead, partly, finished, empty] = simpleSections([
      item('item', 'vorab', true),
      item('h2', 'A'),
      item('item', 'a', true),
      item('item', 'b'),
      item('h2', 'B'),
      item('item', 'c', true),
      item('h2', 'C')
    ]);
    expect(sectionCollapsed(lead, undefined)).toBe(false);
    expect(sectionCollapsed(partly, undefined)).toBe(false);
    expect(sectionCollapsed(finished, undefined)).toBe(true);
    expect(sectionCollapsed(empty, undefined)).toBe(false);
    expect(sectionCollapsed(finished, true)).toBe(false);
    expect(sectionCollapsed(partly, false)).toBe(true);
    // entries without a section: open unless closed by hand (key: minus the list id)
    expect(sectionCollapsed(lead, false)).toBe(true);
    expect(sectionCollapsed(lead, true)).toBe(false);
    expect(sectionKey(lead, 16)).toBe(-16);
    expect(sectionKey(partly, 16)).toBe(partly.heading!.id);
  });

  it('remembers the sections opened or closed by hand', () => {
    expect(parseSectionPref(null)).toEqual({ open: [], closed: [] });
    expect(parseSectionPref({ open: [1, 'x', 2.5], closed: [3] })).toEqual({ open: [1], closed: [3] });
    let p = setSectionChoice({ open: [], closed: [] }, 7, true);
    expect(sectionChoice(p, 7)).toBe(true);
    p = setSectionChoice(p, 7, false);
    expect(p).toEqual({ open: [], closed: [7] });
    expect(sectionChoice(p, 7)).toBe(false);
    expect(sectionChoice(p, 8)).toBeUndefined();
  });

  it('parses the quick entry', () => {
    expect(parseQuickAdd('  Milch ')).toEqual({ kind: 'item', title: 'Milch' });
    expect(parseQuickAdd('# Go-Live')).toEqual({ kind: 'h2', title: 'Go-Live' });
    expect(parseQuickAdd('##Abschnitt')).toEqual({ kind: 'h2', title: 'Abschnitt' });
    expect(parseQuickAdd('#')).toBeNull();
    expect(parseQuickAdd('   ')).toBeNull();
  });
});

describe('mergeOrder', () => {
  it('keeps hidden blocks behind the row they followed', async () => {
    const { mergeOrder } = await import('./listsModel');
    // 1 hidden, 2 visible, 3 hidden, 4 visible, 5 hidden
    expect(mergeOrder([1, 2, 3, 4, 5], new Set([2, 4]), [4, 2])).toEqual([1, 4, 5, 2, 3]);
    expect(mergeOrder([2, 4], new Set([2, 4]), [4, 2])).toEqual([4, 2]);
  });
});
