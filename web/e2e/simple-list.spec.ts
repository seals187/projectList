// Simple display of a list: due date picker and sections that remember being
// open or closed per user, on every device.
import { expect, test, login, newSimpleList, serverPrefs } from './helpers';

test('the row menu opens the date picker and saves the due date', async ({ page }) => {
  // count showPicker() calls: headless Chromium shows no picker to look at
  await page.addInitScript(() => {
    const w = window as unknown as { pickers: number };
    w.pickers = 0;
    HTMLInputElement.prototype.showPicker = function () {
      w.pickers++;
    };
  });
  const csrf = await login(page.request);
  const { id, ids } = await newSimpleList(page.request, csrf, 'E2E due date', [{ kind: 'item', title: 'Milch' }]);

  await page.goto(`/checklists/${id}`);
  const row = page.locator(`li[data-id="${ids['Milch']}"]`);
  await row.hover();
  await row.getByRole('button').last().click(); // the row's "…" menu
  const date = page.getByRole('menu').locator('input[type="date"]');
  await date.click();
  expect(await page.evaluate(() => (window as unknown as { pickers: number }).pickers)).toBe(1);

  await date.fill('2027-01-15');
  await expect
    .poll(async () => (await (await page.request.get(`/api/checklists/${id}`)).json()).checklist.items[0].due_date)
    .toBe('2027-01-15');
  await expect(row.locator('input[type="date"]')).toHaveValue('2027-01-15'); // chip in the row
});

test('a section collapses when done and stays as the user left it, on another device too', async ({ page, browser }) => {
  const csrf = await login(page.request);
  const { id, ids } = await newSimpleList(page.request, csrf, 'E2E sections', [
    { kind: 'h2', title: 'Packen' },
    { kind: 'item', title: 'Zelt' },
    { kind: 'item', title: 'Kocher' },
    { kind: 'h2', title: 'Fahren' },
    { kind: 'item', title: 'Tanken' }
  ]);
  const heading = ids['Packen'];
  const toggle = (p: typeof page) => p.locator(`li[data-id="${heading}"] button[aria-expanded]`);

  await page.goto(`/checklists/${id}`);
  await page.getByRole('checkbox', { name: 'Zelt' }).click();
  await expect(toggle(page)).toHaveAttribute('aria-expanded', 'true'); // one entry still open
  await page.getByRole('checkbox', { name: 'Kocher' }).click();
  await expect(toggle(page)).toHaveAttribute('aria-expanded', 'false');
  await expect(page.getByRole('checkbox', { name: 'Zelt' })).toHaveCount(0);
  await expect.poll(async () => (await serverPrefs(page.request)).list_sections).toMatchObject({ closed: [heading] });

  // a second device: fresh browser context, same user
  const other = await browser.newContext();
  const page2 = await other.newPage();
  await login(page2.request);
  await page2.goto(`/checklists/${id}`);
  await expect(toggle(page2)).toHaveAttribute('aria-expanded', 'false');
  await toggle(page2).click(); // open it: the done entries show
  await expect(page2.getByRole('checkbox', { name: 'Zelt' })).toBeVisible();
  await expect(page2.getByRole('checkbox', { name: 'Zelt' })).toHaveAttribute('aria-checked', 'true');
  await expect.poll(async () => (await serverPrefs(page2.request)).list_sections).toMatchObject({ open: [heading] });
  await other.close();

  // the first device follows after a reload
  await page.reload();
  await expect(toggle(page)).toHaveAttribute('aria-expanded', 'true');
  await expect(page.getByRole('checkbox', { name: 'Kocher' })).toBeVisible();
});

test('the button next to "…" closes and opens all sections of a list', async ({ page }) => {
  const csrf = await login(page.request);
  const { id } = await newSimpleList(page.request, csrf, 'E2E all sections', [
    { kind: 'h1', title: 'Obst' },
    { kind: 'item', title: 'Apfel' },
    { kind: 'h1', title: 'Gemüse' },
    { kind: 'item', title: 'Karotte' }
  ]);

  await page.goto(`/lists?id=${id}`);
  const toggle = page.getByTestId('list-sections-toggle');
  await expect(page.getByText('Apfel')).toBeVisible();
  await expect(toggle).toHaveAttribute('title', 'Collapse all');
  await toggle.click();
  await expect(page.getByText('Apfel')).toHaveCount(0);
  await expect(page.getByText('Karotte')).toHaveCount(0);
  await expect(toggle).toHaveAttribute('title', 'Expand all');
  await toggle.click();
  await expect(page.getByText('Apfel')).toBeVisible();
  await expect(page.getByText('Karotte')).toBeVisible();
});

test('a list without sections can be closed and opened too', async ({ page }) => {
  const csrf = await login(page.request);
  const { id } = await newSimpleList(page.request, csrf, 'E2E no sections', [
    { kind: 'item', title: 'Brot' },
    { kind: 'item', title: 'Butter' }
  ]);

  await page.goto(`/lists?id=${id}`);
  await expect(page.getByText('Butter')).toBeVisible();
  await page.getByTestId('list-sections-toggle').click();
  await expect(page.getByText('Butter')).toHaveCount(0);
  await expect(page.getByTestId('list-hidden-entries')).toHaveText('2 entries hidden (0 done)');
  // stays closed after a reload (synced pref)
  await page.waitForTimeout(600);
  await page.reload();
  await expect(page.getByTestId('list-hidden-entries')).toBeVisible();
  await page.getByTestId('list-hidden-entries').click();
  await expect(page.getByText('Butter')).toBeVisible();
  await expect(page.getByTestId('list-sections-toggle')).toHaveAttribute('title', 'Collapse all');
});
