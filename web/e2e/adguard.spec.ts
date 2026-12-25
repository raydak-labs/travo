import { expect, test } from '@playwright/test';
import { openRoute } from './helpers';

test('moving AdGuard Home to port 53 survives a failed status poll', async ({ page }) => {
  let fail = false;
  await page.route('**/api/v1/adguard', (route) =>
    fail
      ? route.fulfill({ status: 500, json: {} })
      : route.fulfill({
          json: {
            installed: true,
            version: '0.107.79-r1',
            running: true,
            loopback: true,
            busy: false,
            default_dns: true,
            fail_open_since: null,
            topology: 'default',
            migration_failed: false,
          },
        }),
  );
  await openRoute(page, '/services/adguard', { width: 1280, height: 800, scheme: 'dark' });
  await page.getByRole('button', { name: 'Move AdGuard Home to port 53' }).click();
  const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'));
  await expect(dialog).toBeVisible();
  fail = true;
  // The next poll is due within 10 s.
  await expect(page.getByText('Last known value')).toBeVisible({ timeout: 15_000 });
  await expect(dialog).toBeVisible();
});
