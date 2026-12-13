// Board overview: the transparency slider in Settings → Appearance changes the
// background of the board columns.
import { expect, test } from '@playwright/test';
import { login, serverPrefs } from './helpers';

test('the board column transparency slider makes the columns see-through', async ({ page }) => {
  const csrf = await login(page.request);
  const headers = { 'X-CSRF-Token': csrf };
  const c = await page.request.post('/api/customers', { headers, data: { name: 'E2E board customer' } });
  expect(c.ok()).toBeTruthy();
  const p = await page.request.post(`/api/customers/${(await c.json()).id}/projects`, { headers, data: { name: 'E2E board project' } });
  expect(p.ok()).toBeTruthy();

  await page.goto('/settings/appearance');
  const slider = page.getByTestId('board-glass');
  await slider.fill('40');
  await expect(page.getByText('40 %')).toBeVisible();
  await expect.poll(async () => ((await serverPrefs(page.request)).ui as { prefs?: Record<string, unknown> } | undefined)?.prefs?.boardGlass).toBe(40);

  await page.addInitScript(() => sessionStorage.setItem('overview-view', 'board'));
  await page.goto('/');
  const col = page.locator('section.board-col').first();
  await expect(col).toBeVisible();
  const alpha = await col.evaluate((el) => getComputedStyle(el).getPropertyValue('--board-col-alpha').trim());
  expect(Number(alpha)).toBeCloseTo(0.6);
  const bg = await col.evaluate((el) => getComputedStyle(el).backgroundColor);
  expect(bg).not.toMatch(/^rgb\(/); // translucent: rgba(…) / color(… / a), never fully opaque rgb(…)
});
