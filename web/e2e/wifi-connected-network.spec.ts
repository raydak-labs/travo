import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';
import { openRoute } from './helpers';

test('the Connected mark follows the WiFi status read with each scan', async ({ page }) => {
  let status: 'connected' | 'disconnected' | 'unreadable' = 'connected';
  await page.route('**/api/v1/wifi', async (route) => {
    if (status === 'unreadable') {
      return route.fulfill({ status: 503, json: { code: 'wifi_unavailable' } });
    }
    const response = await route.fetch();
    const summary = await response.json();
    for (const sta of summary.stas) sta.associated = status === 'connected';
    return route.fulfill({ response, json: summary });
  });

  await openRoute(page, '/internet', { width: 390, height: 844, scheme: 'light' });
  await page.getByRole('button', { name: 'Connect to WiFi' }).click();
  const dialog = page.getByRole('dialog');
  const scan = dialog.getByRole('button', { name: 'Scan', exact: true });
  const row = dialog.getByRole('button', { name: /^HomeUplink .*Connected/ });
  await expect(row).toBeVisible();
  await expect(dialog.getByText('Connected', { exact: true })).toHaveCount(1);
  expect((await new AxeBuilder({ page }).include('[role="dialog"]').analyze()).violations).toEqual(
    [],
  );

  status = 'disconnected';
  await scan.click();
  await expect(row).toHaveCount(0);

  status = 'connected';
  await scan.click();
  await expect(row).toBeVisible();

  status = 'unreadable';
  await scan.click();
  await expect(row).toHaveCount(0);
  await dialog.getByRole('button', { name: 'Join HomeUplink' }).click();
  // The scan dialog stays in the page while it fades out.
  const join = dialog.filter({ has: page.locator('input[type="password"]') });
  await expect(join).toBeVisible();
  await expect(join).not.toContainText('already connected');
});
