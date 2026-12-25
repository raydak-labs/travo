import AxeBuilder from '@axe-core/playwright';
import { expect, type Page, test } from '@playwright/test';
import { expectNoHorizontalOverflow, openRoute } from './helpers';

const VIEW = { width: 390, height: 844, scheme: 'light' } as const;

const openSettings = (page: Page, item: string) =>
  page.locator('main').getByRole('button', { name: item, exact: true }).click();

test('a phone is used and released from its row, each after a confirmation', async ({ page }) => {
  let used = false;
  const writes: unknown[] = [];
  await page.route('**/api/v1/usbtether', async (route) => {
    if (route.request().method() === 'GET') {
      return route.fulfill({
        json: {
          links: [{ name: 'usb0', kind: 'rndis', carrier: true }],
          drivers: [{ package: 'kmod-usb-net-rndis', phone: 'android', state: 'installed' }],
          configured: used,
          device: used ? 'usb0' : '',
          in_wan_zone: used,
          up: used,
          ipv4: used ? '192.168.42.129/24' : '',
          install_blocked: false,
        },
      });
    }
    const body = route.request().postDataJSON() as { enabled: boolean };
    writes.push(body);
    used = body.enabled;
    return route.fulfill({
      status: 202,
      json: {
        id: '1234567890abcdef',
        configs: ['network', 'firewall'],
        started: '2026-12-23T10:00:00Z',
        summary: 'UI test',
        state: 'confirmed',
        window_seconds: 60,
      },
    });
  });
  await openRoute(page, '/internet', VIEW);
  const row = page.locator('[data-uplink="usbtether"]');
  await row.getByRole('button', { name: 'Add as uplink' }).click();
  expect(writes, 'asking does not write').toEqual([]);
  await page.getByRole('alertdialog').getByRole('button', { name: 'Add as uplink' }).click();
  await expect(row).toContainText('192.168.42.129/24');
  await row.getByRole('button', { name: 'Stop using' }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Stop using USB' }).click();
  await expect(row.getByRole('button', { name: 'Add as uplink' })).toBeVisible();
  expect(writes).toEqual([{ enabled: true, device: 'usb0' }, { enabled: false }]);
});

test('refused WAN settings come back with the edits; Cancel drops them', async ({ page }) => {
  await page.route('**/api/v1/network/wan', (route) =>
    route.request().method() === 'GET'
      ? route.continue()
      : route.fulfill({ status: 409, json: { code: 'wan_overlaps_lan' } }),
  );
  await openRoute(page, '/internet', VIEW);
  await openSettings(page, 'WAN settings');
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('combobox').click();
  await page.getByRole('option', { name: 'Static address' }).click();
  await dialog.getByLabel('Address / prefix').fill('192.168.1.5/24');
  await dialog.getByLabel('Gateway').fill('192.168.1.1');
  expect((await new AxeBuilder({ page }).include('[role="dialog"]').analyze()).violations).toEqual(
    [],
  );
  await dialog.getByRole('button', { name: 'Apply WAN settings' }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Apply WAN settings' }).click();
  await expect(page.getByRole('alertdialog')).toHaveCount(0);
  await expect(dialog.getByLabel('Address / prefix')).toHaveValue('192.168.1.5/24');
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await openSettings(page, 'WAN settings');
  await expect(dialog.getByRole('combobox')).toContainText('DHCP');
});

test('a MAC address is saved once; a refusal comes back with it; the focus returns to the row', async ({
  page,
}) => {
  const writes: unknown[] = [];
  await page.route('**/api/v1/wifi/uplink/mac', (route) => {
    if (route.request().method() === 'GET') return route.continue();
    writes.push(route.request().postDataJSON());
    return route.fulfill({ status: 400, json: { code: 'wifi_mac_invalid' } });
  });
  await openRoute(page, '/internet', VIEW);
  await openSettings(page, 'MAC address');
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByRole('button', { name: 'Save address' })).toBeDisabled();
  await dialog.getByRole('radio', { name: 'Random' }).click();
  expect(writes, 'choosing does not write').toEqual([]);
  await dialog.getByRole('button', { name: 'Save address' }).click();
  await expect.poll(() => writes).toEqual([{ mode: 'random' }]);
  await expect(dialog.getByRole('radio', { name: 'Random' })).toBeChecked();
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'MAC address', exact: true })).toBeFocused();
});

test('a refused order stays as moved, so it can be applied again', async ({ page }) => {
  await page.route('**/api/v1/uplinks/priority', (route) =>
    route.request().method() === 'GET'
      ? route.continue()
      : route.fulfill({ status: 409, json: { code: 'transaction_pending' } }),
  );
  await openRoute(page, '/internet', VIEW);
  const rows = page.locator('[data-uplink]');
  await expect(rows.first()).toHaveAttribute('data-uplink', 'wan');
  await page.getByRole('button', { name: 'Move Ethernet down' }).click();
  await page.getByRole('button', { name: 'Apply order' }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Apply order' }).click();
  await expect(page.locator('[data-sonner-toast]')).toBeVisible();
  await expect(rows.first()).toHaveAttribute('data-uplink', 'wwan');
  await expect(page.getByRole('button', { name: 'Apply order' })).toBeEnabled();
});

test('Data usage opens from the Internet page', async ({ page }) => {
  await openRoute(page, '/internet', VIEW);
  await page
    .locator('main')
    .getByRole('link', { name: /Billing period/ })
    .click();
  await expect(page).toHaveURL(/#\/internet\/usage$/);
  await expect(page.getByRole('heading', { level: 1, name: 'Data usage' })).toBeVisible();
  await expectNoHorizontalOverflow(page);
});

test('an uplink that failover cannot reach the internet through says so', async ({ page }) => {
  await page.route('**/api/v1/failover', (route) =>
    route.fulfill({
      json: {
        enabled: true,
        uplinks: ['wan', 'wwan'],
        installed: true,
        running: true,
        active: true,
        blocked: false,
        states: [
          { name: 'wan', up: false, online: false },
          { name: 'wwan', up: true, online: false },
          { name: 'usbtether', up: false, online: null },
        ],
        warnings: [],
      },
    }),
  );
  await openRoute(page, '/internet', VIEW);
  await expect(page.locator('[data-uplink="wwan"]')).toContainText('No internet');
  await expect(page.locator('[data-uplink="wan"]')).toContainText('Down');
});

test('"In use" follows the router when it changes networks by itself', async ({ page }) => {
  // Without the stream the dashboard sources are polled.
  let roamed = false;
  await page.route('**/api/v1/dashboard/events', (route) => route.abort());
  await page.route('**/api/v1/dashboard/uplinks', async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    for (const u of json.uplinks) if (u.name === 'wwan' && roamed) u.ssid = 'Hotel';
    return route.fulfill({ response, json });
  });
  await page.route('**/api/v1/wifi/profiles', (route) =>
    route.fulfill({
      json: {
        connected_id: roamed ? 'b' : 'a',
        profiles: ['HomeUplink', 'Hotel'].map((ssid, i) => ({
          id: i ? 'b' : 'a',
          ssid,
          security: 'psk2',
          bssid: null,
        })),
      },
    }),
  );
  await openRoute(page, '/internet', VIEW);
  const saved = (ssid: string) =>
    page.locator('main [data-slot=settings-row]', { hasText: ssid }).last();
  await expect(saved('HomeUplink')).toContainText('In use');
  roamed = true;
  await expect(saved('Hotel')).toContainText('In use', { timeout: 15_000 });
  await expect(saved('HomeUplink')).not.toContainText('In use');
});

test('a dialog higher than the window scrolls to its last button', async ({ page }) => {
  await openRoute(page, '/internet', { width: 844, height: 300, scheme: 'dark' });
  await openSettings(page, 'WAN settings');
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  const box = await dialog.boundingBox();
  expect(box?.y).toBeGreaterThanOrEqual(0);
  const last = dialog.locator('[data-slot=dialog-footer] button').last();
  await last.scrollIntoViewIfNeeded();
  await expect(last).toBeInViewport({ ratio: 1 });
});

test('a hotel login is offered on the Internet page too', async ({ page }) => {
  await page.route('**/api/v1/dashboard/events', (route) => route.abort());
  await page.route('**/api/v1/dashboard/connectivity', async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    Object.assign(json, { internet: 'captive', portal_url: 'http://portal.example/login' });
    return route.fulfill({ response, json });
  });
  await openRoute(page, '/internet', VIEW);
  await expect(page.locator('main').getByText('Login needed')).toBeVisible();
  await expect(page.getByRole('link', { name: 'Open hotel login' })).toHaveAttribute(
    'href',
    'http://portal.example/login',
  );
  await expect(page.getByRole('button', { name: 'Try automatic login' })).toBeVisible();
  await expectNoHorizontalOverflow(page);
  expect((await new AxeBuilder({ page }).include('main').analyze()).violations).toEqual([]);
});

test('with the kill switch on, the hotel login does not send the user to a blocked page', async ({
  page,
}) => {
  await page.route('**/api/v1/dashboard/events', (route) => route.abort());
  const patch = (url: string, values: object) =>
    page.route(url, async (route) => {
      const response = await route.fetch();
      return route.fulfill({ response, json: { ...(await response.json()), ...values } });
    });
  await patch('**/api/v1/dashboard/connectivity', {
    internet: 'captive',
    portal_url: 'http://portal.example/login',
  });
  await patch('**/api/v1/vpn/killswitch', { enabled: true });
  await patch('**/api/v1/vpn/status', { state: 'configured', stale: false });
  for (const path of ['/internet', '/']) {
    await openRoute(page, path, VIEW);
    await expect(page.getByText('The kill switch blocks the login page')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Try automatic login' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Open hotel login' })).toHaveCount(0);
    // The tunnel cannot come up before the login.
    await expect(page.getByRole('button', { name: 'Turn on VPN' })).toHaveCount(0);
  }
});

test('a failed read of a tunnel stays inside its row on a phone', async ({ page }) => {
  await page.route('**/api/v1/vpn/status', (route) => route.fulfill({ status: 500, json: {} }));
  await openRoute(page, '/', VIEW);
  const row = page.locator('[data-slot=settings-row]', {
    has: page.getByRole('link', { name: 'WireGuard' }),
  });
  const problem = row.getByRole('alert');
  await expect(problem).toBeVisible();
  const [box, label, alert] = await Promise.all([
    row.boundingBox(),
    row.getByRole('link', { name: 'WireGuard' }).boundingBox(),
    problem.boundingBox(),
  ]);
  if (!box || !label || !alert) throw new Error('row not laid out');
  expect(alert.y).toBeGreaterThanOrEqual(label.y + label.height);
  expect(alert.x).toBeGreaterThanOrEqual(box.x);
  expect(alert.x + alert.width).toBeLessThanOrEqual(box.x + box.width + 1);
});
