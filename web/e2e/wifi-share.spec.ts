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
  const password = dialog.getByLabel('Password', { exact: true });
  await expect(password).not.toHaveValue('');
  await expect(password, 'hidden until asked').toHaveAttribute('type', 'password');
  await dialog.getByRole('button', { name: 'Show characters' }).click();
  await expect(password).toHaveAttribute('type', 'text');
  await dialog.getByRole('button', { name: 'Hide characters' }).click();
  await expect(password).toHaveAttribute('type', 'password');
  expect((await new AxeBuilder({ page }).include('[role=dialog]').analyze()).violations).toEqual(
    [],
  );
  await dialog.getByRole('button', { name: 'Done' }).click();
  await expect(dialog).toHaveCount(0);
  await share.click();
  await expect(password, 'hidden again').toHaveAttribute('type', 'password');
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

test('Copy works on a hidden password without the clipboard API (plain http)', async ({ page }) => {
  await page.addInitScript(() =>
    Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true }),
  );
  await openRoute(page, '/wifi', VIEW);
  await page
    .locator('main')
    .getByRole('button', { name: /^Share / })
    .first()
    .click();
  const dialog = page.getByRole('dialog');
  const password = dialog.getByLabel('Password', { exact: true });
  const secret = await password.inputValue();
  await page.evaluate(() => {
    document.addEventListener('copy', () => {
      const field = document.activeElement as HTMLInputElement;
      document.body.dataset.copied = field.value.slice(
        field.selectionStart ?? 0,
        field.selectionEnd ?? 0,
      );
    });
  });
  await dialog.getByRole('button', { name: 'Copy' }).click();
  await expect(dialog.getByRole('button', { name: 'Copied' })).toBeVisible();
  await expect(page.locator('body')).toHaveAttribute('data-copied', secret);
  await expect(password).toHaveAttribute('type', 'password');
});
