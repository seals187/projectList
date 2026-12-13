// Page header: the compact layout (Settings → Appearance) and the overview view
// in the history (going back to "Cards" shows Cards, not the view shown last).
import { expect, test } from '@playwright/test';
import { login, newUser } from './helpers';

test('going back in the history to the cards view shows the cards view', async ({ page }) => {
  await login(page.request);
  await page.goto('/');
  const views = page.getByRole('group', { name: /^(View|Ansicht|Vue)$/ });
  await views.getByRole('button', { name: /^Cards/ }).click();
  await expect(page).toHaveURL(/view=cards/);

  await page.getByRole('link', { name: /^Lists/ }).first().click();
  await expect(page).toHaveURL(/\/lists/);
  await page.getByRole('link', { name: /^Overview/ }).first().click();
  await views.getByRole('button', { name: /^Board/ }).click();
  await expect(page).toHaveURL(/view=board/);

  await page.goBack(); // lists
  await page.goBack(); // overview, cards
  await expect(views.getByRole('button', { name: /^Cards/ })).toHaveAttribute('aria-pressed', 'true');
});

test('compact page header: icons only, filters in a panel applied together', async ({ page }) => {
  const csrf = await login(page.request);
  const headers = { 'X-CSRF-Token': csrf };
  for (const name of ['E2E header A', 'E2E header B']) expect((await page.request.post('/api/customers', { headers, data: { name } })).ok()).toBeTruthy();
  // an own user: the setting is synced per user, other tests (same admin) would write it back
  const me = await newUser(page.request, csrf, 'admin');
  await login(page.request, me.email, me.password);

  await page.goto('/settings/appearance');
  const toggle = page.getByRole('switch', { name: 'Compact page header' });
  if ((await toggle.getAttribute('aria-checked')) !== 'true') await toggle.click();
  await expect(toggle).toHaveAttribute('aria-checked', 'true');

  await page.goto('/');
  const header = page.getByTestId('page-header');
  await expect(header).toHaveAttribute('data-compact', 'true');
  // views are icons with their name as tooltip, the primary action is an icon too
  await expect(header.getByRole('button', { name: 'Board' })).toHaveAttribute('title', 'Board');
  await expect(header.getByRole('button', { name: /^(Project|Projekt)$/ })).toBeVisible();

  // filter panel: picking a customer changes nothing until "Apply"
  await page.getByTestId('ph-filter').click();
  await page.getByRole('menu').getByRole('button', { name: 'E2E header A' }).click();
  await expect(page.getByTestId('ph-filter').locator('span')).toHaveCount(0);
  await page.screenshot({ path: 'e2e/.results/compact-filter-panel.png' });
  await page.getByTestId('ph-filter-apply').click();
  await expect(page.getByTestId('ph-filter')).toContainText('1');
  await page.screenshot({ path: 'e2e/.results/compact-header.png' });

  // the other main pages use it too (Lists)
  await page.goto('/lists');
  await expect(page.getByTestId('page-header')).toHaveAttribute('data-compact', 'true');
});
