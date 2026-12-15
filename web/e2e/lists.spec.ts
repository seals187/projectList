// "Lists" page: a right click on a list opens the same actions menu as the
// "…" button of the list.
import { type Page } from '@playwright/test';
import { expect, test, login, newSimpleList } from './helpers';

const menuItems = (page: Page) => page.getByRole('menu').getByRole('menuitem').allInnerTexts();

test('right click on a list shows the actions menu of its "…" button', async ({ page }) => {
  const csrf = await login(page.request);
  const { id } = await newSimpleList(page.request, csrf, 'E2E right click', [{ kind: 'item', title: 'Brot' }]);

  await page.goto(`/lists?id=${id}`);
  // the header shows a progress bar left of "0 of 1 done"
  const progress = page.getByTestId('list-progress');
  await expect(progress).toContainText('0 of 1 done');
  await expect(progress.locator('[title="0 %"]')).toBeVisible();
  await page.getByTestId('list-menu').click();
  const viaButton = await menuItems(page);
  await page.keyboard.press('Escape');
  await expect(page.getByRole('menu')).toHaveCount(0);

  await page.getByTestId('lists').getByRole('link', { name: /E2E right click/ }).click({ button: 'right' });
  await expect(page.getByTestId('list-share')).toBeVisible(); // own personal list: share is offered
  expect(await menuItems(page)).toEqual(viaButton);

  // an action from the right click menu: the shown list follows
  await page.getByTestId('to-detailed').click();
  await expect(page.getByTestId('lists').getByRole('link', { name: /E2E right click/ }).locator('span').first()).toBeVisible();
  await expect.poll(async () => (await (await page.request.get(`/api/checklists/${id}`)).json()).checklist.display).toBe('detailed');
});

test('the checklist menu deletes a list after the confirmation inside the menu', async ({ page }) => {
  const csrf = await login(page.request);
  const { id } = await newSimpleList(page.request, csrf, 'E2E delete me', [{ kind: 'item', title: 'Milch' }]);

  await page.goto(`/lists?id=${id}`);
  await page.getByTestId('lists').getByRole('link', { name: /E2E delete me/ }).click({ button: 'right' });
  await page.getByTestId('menu-delete').click();
  await expect(page.getByTestId('checklist-delete-confirm')).toBeVisible();
  await page.getByTestId('confirm-delete').click();

  await expect(page.getByTestId('lists').getByRole('link', { name: /E2E delete me/ })).toHaveCount(0);
  // gone on the server; SQLite may already have given its id to a list another test created
  const after = await page.request.get(`/api/checklists/${id}`);
  if (after.status() !== 404) expect((await after.json()).checklist.title).not.toBe('E2E delete me');
});
