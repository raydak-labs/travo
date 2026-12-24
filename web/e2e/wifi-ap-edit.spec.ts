import { expect, test } from '@playwright/test';
import { openRoute } from './helpers';

test('a refused access point edit comes back with the name and password', async ({ page }) => {
  let code = 'uci_busy';
  await page.route('**/api/v1/wifi/aps/*', (route) =>
    route.request().method() === 'GET'
      ? route.continue()
      : route.fulfill({ status: 409, json: { code } }),
  );
  await openRoute(page, '/wifi', { width: 390, height: 844, scheme: 'dark' });
  await page.locator('main').getByRole('button', { name: 'Edit' }).first().click();
  const dialog = page.getByRole('dialog');
  const name = dialog.getByLabel('Network name');
  const password = dialog.locator('input[type="password"]');
  await name.fill('Suitcase');
  await password.fill('correct horse');
  const save = dialog.getByRole('button', { name: 'Save' });
  await save.click();
  await expect(dialog).toBeVisible();
  await expect(name).toHaveValue('Suitcase');
  await expect(password).toHaveValue('correct horse');

  // Declining the lockout question keeps the edits too.
  code = 'wifi_lockout_risk';
  await save.click();
  const question = page.getByRole('alertdialog');
  await expect(question).toBeVisible();
  await expect(dialog).toHaveCount(0);
  await question.getByRole('button', { name: 'Cancel' }).click();
  await expect(name).toHaveValue('Suitcase');
  await expect(password).toHaveValue('correct horse');
});
