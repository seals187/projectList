// Calendar and timeline overviews: a project's period spans its days in the
// calendar, the timeline shows its progress at the start of the bar, a red
// "today" line, and groups rows.
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { login } from './helpers';

const day = (offset: number) => new Date(Date.now() + offset * 86_400_000).toISOString().slice(0, 10);

/** A customer with two projects: one from yesterday to tomorrow with 1 of 4 steps done (blocked), one due in 2 days. */
async function seed(request: APIRequestContext, csrf: string, tag: string) {
  const headers = { 'X-CSRF-Token': csrf };
  const post = async (url: string, data: unknown) => {
    const r = await request.post(url, { headers, data });
    expect(r.ok(), url).toBeTruthy();
    return (await r.json()) as { id: number };
  };
  const c = await post('/api/customers', { name: `E2E ${tag} customer` });
  const a = await post(`/api/customers/${c.id}/projects`, { name: `E2E ${tag} span` });
  const b = await post(`/api/customers/${c.id}/projects`, { name: `E2E ${tag} single` });
  expect((await request.patch(`/api/projects/${a.id}`, { headers, data: { start_date: day(-1), due_date: day(1), status: 'blocked' } })).ok()).toBeTruthy();
  expect((await request.patch(`/api/projects/${b.id}`, { headers, data: { due_date: day(2) } })).ok()).toBeTruthy();
  const cl = await post(`/api/projects/${a.id}/checklists`, { title: 'Steps' });
  const items = [];
  for (const title of ['one', 'two', 'three', 'four']) items.push(await post(`/api/checklists/${cl.id}/items`, { kind: 'item', title }));
  expect((await request.post(`/api/items/${items[0].id}/done`, { headers, data: { done: true } })).ok()).toBeTruthy();
  return { customer: `E2E ${tag} customer`, span: `E2E ${tag} span`, single: `E2E ${tag} single` };
}

async function openView(page: Page, view: 'calendar' | 'timeline') {
  await page.addInitScript((v) => {
    sessionStorage.setItem('overview-view', v);
    localStorage.setItem('timeline-zoom', 'month');
  }, view);
  await page.setViewportSize({ width: 1500, height: 950 });
  await page.goto('/');
}

test('calendar: a project spans the days of its period', async ({ page }) => {
  const csrf = await login(page.request);
  const s = await seed(page.request, csrf, 'cal');
  await openView(page, 'calendar');

  const span = page.getByTestId('calendar-bar').filter({ hasText: s.span });
  await expect(span.first()).toBeVisible();
  await expect(span.first()).toContainText(/blocked/i);
  // three days in one week: one bar three columns wide; across a week edge: two bars
  const widths = await span.evaluateAll((els) => els.map((el) => el.getBoundingClientRect().width));
  const single = await page.getByTestId('calendar-bar').filter({ hasText: s.single }).first().evaluate((el) => el.getBoundingClientRect().width);
  expect(widths.reduce((a, b) => a + b, 0)).toBeGreaterThan(single * 2.5);
  await expect(page.getByTestId('calendar-legend')).toContainText(s.customer);
  await page.screenshot({ path: 'e2e/.results/calendar.png' });
});

test('timeline: progress at the bar start, red today line, grouping', async ({ page }) => {
  const csrf = await login(page.request);
  const s = await seed(page.request, csrf, 'tl');
  await openView(page, 'timeline');

  const row = page.locator('div.flex.h-9').filter({ hasText: s.span });
  await expect(row.getByTestId('timeline-progress')).toHaveText(/^25% · blocked$/i);
  await expect(page.getByTestId('timeline-today')).toHaveCSS('background-color', 'oklch(0.577 0.245 27.325)'); // red-600
  await expect(page.getByTestId('timeline-today-label')).toBeVisible();
  await page.screenshot({ path: 'e2e/.results/timeline.png' });

  // a bar that starts before the shown range: its label sits on the light part, so it is dark
  const headers = { 'X-CSRF-Token': csrf };
  const c = await (await page.request.post('/api/customers', { headers, data: { name: 'E2E tl early customer' } })).json();
  const early = await (await page.request.post(`/api/customers/${c.id}/projects`, { headers, data: { name: 'E2E tl early' } })).json();
  await page.request.patch(`/api/projects/${early.id}`, { headers, data: { start_date: day(-90), due_date: day(5) } });
  await page.reload();
  const earlyLabel = page.locator('div.flex.h-9').filter({ hasText: 'E2E tl early' }).getByTestId('timeline-progress');
  await expect(earlyLabel).toHaveText('0%');
  expect(await earlyLabel.evaluate((el) => getComputedStyle(el).color)).not.toBe('rgb(255, 255, 255)');

  // grouped by customer (default): the customer is a group header; by status: "Blocked" is one
  await expect(page.getByRole('button', { name: s.customer })).toBeVisible();
  await page.getByTestId('timeline-group').selectOption('status');
  await expect(page.getByRole('button', { name: /^blocked$/i })).toBeVisible();
  // a group collapses
  await page.getByRole('button', { name: /^blocked$/i }).click();
  await expect(page.locator('div.flex.h-9').filter({ hasText: s.span })).toHaveCount(0);
});
