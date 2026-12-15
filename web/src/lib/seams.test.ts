// Guards the workspace seam: writes that change the sidebar data go through a
// named workspace operation (optimistic update, rollback, reload). A full
// refreshSidebar() is only for loading a page or a new session. Also: invisible
// date inputs go through DateOverlay; browser tests use the test of e2e/helpers.ts.
import { describe, expect, it } from 'vitest';

const sources = import.meta.glob('/src/**/*.{ts,svelte}', { query: '?raw', import: 'default', eager: true }) as Record<string, string>;

/** Files allowed to call refreshSidebar(): session start and pages that reload on open. */
const ALLOWED = new Set([
  '/src/lib/workspace.svelte.ts',
  '/src/routes/+layout.svelte',
  '/src/routes/+page.svelte',
  '/src/routes/customers/+page.svelte',
  '/src/routes/invite/+page.svelte',
  '/src/routes/login/+page.svelte',
  '/src/routes/tasks/+page.svelte'
]);

describe('workspace seam', () => {
  it('refreshSidebar() is called only on page open and session start', () => {
    const offenders = Object.entries(sources)
      .filter(([path, src]) => !path.endsWith('.test.ts') && !ALLOWED.has(path) && /\brefreshSidebar\(/.test(src))
      .map(([path]) => path);
    expect(offenders, 'use a workspace.* operation instead (web/src/lib/workspace.svelte.ts)').toEqual([]);
  });
});

describe('entry writes seam', () => {
  it('entries of a checklist are written only through workspace.itemOps / setItemDone', () => {
    const entryWrite = /\bapi\.(post|patch|put|del)\b[^;]*['`]\/(items\/|checklists\/\$\{[^}]+\}\/items)/;
    const offenders = Object.entries(sources)
      .filter(([path, src]) => !path.endsWith('.test.ts') && path !== '/src/lib/workspace.svelte.ts' && entryWrite.test(src))
      .map(([path]) => path);
    expect(offenders, 'use workspace.itemOps(checklistId) (web/src/lib/workspace.svelte.ts)').toEqual([]);
  });
});

describe('date overlay seam', () => {
  it('an invisible date input is DateOverlay (Chromium opens the picker only via showPicker())', () => {
    const invisibleDate = /<input\b(?=[^>]*\btype="date")(?=[^>]*\bopacity-0\b)[^>]*>/;
    const offenders = Object.entries(sources)
      .filter(([path, src]) => path !== '/src/lib/components/DateOverlay.svelte' && invisibleDate.test(src))
      .map(([path]) => path);
    expect(offenders, 'use <DateOverlay> (web/src/lib/components/DateOverlay.svelte)').toEqual([]);
  });
});

describe('browser test seam', () => {
  it('specs take test and expect from e2e/helpers.ts (every test an admin of its own)', () => {
    const specs = import.meta.glob('/e2e/*.spec.ts', { query: '?raw', import: 'default', eager: true }) as Record<string, string>;
    expect(Object.keys(specs).length).toBeGreaterThan(0);
    const offenders = Object.entries(specs)
      .filter(([, src]) => /import\s*\{[^}]*\b(test|expect)\b[^}]*\}\s*from\s*'@playwright\/test'/.test(src.replace(/\btype \w+/g, '')))
      .map(([path]) => path);
    expect(offenders, "import { expect, test } from './helpers' (synced prefs of parallel tests must not mix)").toEqual([]);
  });
});
