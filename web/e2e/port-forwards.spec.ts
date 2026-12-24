import { expect, test } from '@playwright/test';
import { openRoute } from './helpers';

test('a port forward can be added, edited and switched off in place', async ({ page }) => {
  await openRoute(page, '/network/port-forwards', { width: 1280, height: 800, scheme: 'light' });
  const alert = page.getByRole('alertdialog');
  const dialog = page.getByRole('dialog');
  const keep = async (action: string) => {
    await alert.getByRole('button', { name: action, exact: true }).click();
    await page.getByRole('button', { name: /^Keep/ }).click();
    await expect(page.getByRole('button', { name: /^Keep/ })).toHaveCount(0);
  };

  await page.getByRole('button', { name: 'Add forward', exact: true }).click();
  await dialog.getByLabel('Name (optional)').fill('NAS');
  await dialog.getByLabel('External port').fill('8080');
  await dialog.getByLabel('LAN device').fill('192.168.1.50');
  await dialog.getByRole('button', { name: 'Add forward', exact: true }).click();
  await keep('Add forward');
  const row = page.getByRole('row').filter({ hasText: 'NAS' });
  await expect(row).toContainText('8080');

  await row.getByRole('button', { name: 'Edit forward NAS' }).click();
  await expect(dialog.getByLabel('External port')).toHaveValue('8080');
  await dialog.getByLabel('External port').fill('8081');
  await dialog.getByRole('button', { name: 'Save forward', exact: true }).click();
  // Backing out of the confirmation keeps the edit for the next try.
  await alert.getByRole('button', { name: 'Cancel', exact: true }).click();
  await row.getByRole('button', { name: 'Edit forward NAS' }).click();
  await expect(dialog.getByLabel('External port')).toHaveValue('8081');
  await dialog.getByRole('button', { name: 'Save forward', exact: true }).click();
  await keep('Save forward');
  await expect(row).toContainText('8081');

  const toggle = row.getByRole('switch', { name: 'Forward NAS' });
  await toggle.click();
  // The switch follows the router, not the click.
  await expect(toggle).toHaveAttribute('aria-checked', 'true');
  await keep('Turn off');
  await expect(toggle).toHaveAttribute('aria-checked', 'false');

  await row.getByRole('button', { name: 'Remove forward NAS' }).click();
  await keep('Remove');
  await expect(row).toHaveCount(0);
});

test('a refused port forward comes back with what was typed', async ({ page }) => {
  await page.route('**/api/v1/network/port-forwards**', (route) =>
    route.request().method() === 'GET'
      ? route.fulfill({
          json: {
            forwards: [
              {
                id: 'nas',
                name: 'NAS',
                src: 'wan',
                dest: 'lan',
                enabled: true,
                owned: true,
                proto: 'tcp',
                external_port: '8080',
                target: 'DNAT',
                target_ip: '192.168.1.50',
                target_port: '',
              },
            ],
          },
        })
      : route.fulfill({
          status: 409,
          json: { code: 'port_forward_in_use', message: 'taken' },
        }),
  );
  await openRoute(page, '/network/port-forwards', { width: 1280, height: 800, scheme: 'light' });
  const alert = page.getByRole('alertdialog');
  const dialog = page.getByRole('dialog');

  await page.getByRole('button', { name: 'Add forward', exact: true }).click();
  await dialog.getByLabel('External port').fill('9090');
  await dialog.getByLabel('LAN device').fill('192.168.1.60');
  await dialog.getByRole('button', { name: 'Add forward', exact: true }).click();
  await alert.getByRole('button', { name: 'Add forward', exact: true }).click();
  await expect(dialog.getByRole('heading', { name: 'Add forward' })).toBeVisible();
  await expect(dialog.getByLabel('External port')).toHaveValue('9090');
  await expect(dialog.getByLabel('LAN device')).toHaveValue('192.168.1.60');
  await dialog.getByRole('button', { name: 'Cancel', exact: true }).click();

  await page.getByRole('button', { name: 'Edit forward NAS' }).click();
  await dialog.getByLabel('External port').fill('9091');
  await dialog.getByRole('button', { name: 'Save forward', exact: true }).click();
  await alert.getByRole('button', { name: 'Save forward', exact: true }).click();
  await expect(dialog.getByRole('heading', { name: 'Edit forward' })).toBeVisible();
  await expect(dialog.getByLabel('External port')).toHaveValue('9091');
});

test.describe('touch', () => {
  test.use({ hasTouch: true });
  test('the devices table fits a phone, whatever a device calls itself', async ({ page }) => {
    await page.route('**/api/v1/clients', (route) =>
      route.fulfill({
        json: {
          partial: false,
          clients: [
            {
              mac: '02:00:00:00:00:01',
              ip: '192.168.1.101',
              hostname: '0123456789abcdef0123456789abcdef0123456789',
              connection: 'wifi',
              ssid: 'TravelAP',
              signal: -50,
              caller: false,
              reserved: true,
              blocked: true,
            },
          ],
        },
      }),
    );
    await openRoute(page, '/clients', { width: 390, height: 844, scheme: 'dark' });
    const table = page.locator('[data-slot=table-container]').first();
    await expect(table).toContainText('0123456789abcdef');
    expect(await table.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
  });
});
