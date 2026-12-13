// Sharing a personal list with an access per person (see GLOSSARY.md "Access").
import { expect, test } from '@playwright/test';
import { login, newSimpleList, newUser } from './helpers';

test('a list shared read only can be seen but not changed', async ({ page, browser }) => {
  const csrf = await login(page.request);
  const reader = await newUser(page.request, csrf, 'member');
  const { id } = await newSimpleList(page.request, csrf, 'E2E read only', [{ kind: 'item', title: 'Kaffee' }]);

  // the owner shares it read only through the share dialog
  await page.goto(`/checklists/${id}`);
  await page.getByTestId('list-menu').click();
  await page.getByTestId('list-share').click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('checkbox', { name: reader.name }).check();
  await expect(dialog.getByTestId(`share-access-${reader.id}`)).toHaveValue('edit'); // default
  await dialog.getByTestId(`share-access-${reader.id}`).selectOption('view');
  await dialog.locator('button[type="submit"]').click();
  await expect(dialog).toHaveCount(0);
  const shares = (await (await page.request.get(`/api/checklists/${id}`)).json()).shares;
  expect(shares).toEqual([{ id: reader.id, name: reader.name, access: 'view' }]);

  // the reader sees it, marked read only, with nothing to change
  const other = await browser.newContext();
  const page2 = await other.newPage();
  const csrf2 = await login(page2.request, reader.email, reader.password);
  await page2.goto(`/checklists/${id}`);
  await expect(page2.getByTestId('read-only')).toBeVisible();
  await expect(page2.getByRole('checkbox', { name: 'Kaffee' })).toBeDisabled();
  await expect(page2.getByTestId('list-add')).toHaveCount(0);
  const add = await page2.request.post(`/api/checklists/${id}/items`, { headers: { 'X-CSRF-Token': csrf2 }, data: { kind: 'item', title: 'x' } });
  expect(add.status()).toBe(403);
  await other.close();
});
