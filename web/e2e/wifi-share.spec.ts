import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';
import { expectNoHorizontalOverflow, openRoute } from './helpers';

const VIEW = { width: 390, height: 844, scheme: 'dark' } as const;

test('Share shows the QR code and password of a network, and drops them on close', async ({
  page,
}) => {
  let reads = 0;
  await page.route('**/api/v1/wifi/aps/*/share', async (route) => {
    reads++;
    await route.continue();
  });
  await openRoute(page, '/wifi', VIEW);
  await expectNoHorizontalOverflow(page);
  const share = page
    .locator('main')
    .getByRole('button', { name: /^Share / })
    .first();
  await expect(share).toBeVisible();
  expect(reads, 'the page itself reads no password').toBe(0);
  await share.click();
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByRole('img', { name: /^QR code to join/ })).toBeVisible();
  await expect(dialog.getByLabel('Password')).not.toHaveValue('');
  expect((await new AxeBuilder({ page }).include('[role=dialog]').analyze()).violations).toEqual(
    [],
  );
  await dialog.getByRole('button', { name: 'Done' }).click();
  await expect(dialog).toHaveCount(0);
  await share.click();
  await expect(dialog.getByLabel('Password')).toBeVisible();
  expect(reads, 'read again, not cached').toBe(2);
});

test('a network without a shared password says so', async ({ page }) => {
  await page.route('**/api/v1/wifi/aps/*/share', (route) =>
    route.fulfill({ status: 409, json: { code: 'wifi_no_shared_key' } }),
  );
  await openRoute(page, '/wifi', VIEW);
  await page
    .locator('main')
    .getByRole('button', { name: /^Share / })
    .first()
    .click();
  await expect(page.getByRole('dialog')).toContainText('no single password');
});
