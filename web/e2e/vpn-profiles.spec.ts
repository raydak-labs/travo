import { expect, test } from '@playwright/test';
import { openRoute } from './helpers';

// A tunnel that runs on one profile while another is chosen: the page must never mix them up.
test('using another profile restarts the tunnel with it, or leaves the old one in use', async ({
  page,
}) => {
  let selected = 'home';
  let running = 'home';
  let txnState = 'pending';
  const selections: string[] = [];
  const tunnelBodies: unknown[] = [];
  const transaction = () => ({
    id: 'tx1',
    state: txnState,
    configs: ['network'],
    started: '2026-11-13T22:47:16Z',
    summary: 'Enable WireGuard tunnel',
    window_seconds: 120,
  });
  const profiles = () => ({
    profiles: [
      { id: 'home', name: 'Home' },
      { id: 'office', name: 'Office' },
    ],
    selected_id: selected,
  });
  await page.route('**/api/v1/vpn/**', async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path === '/api/v1/vpn/status') {
      return route.fulfill({
        json: {
          state: 'connected',
          stale: false,
          observed_at: '2026-11-13T22:47:16Z',
          handshake_age_seconds: 14,
          profile_id: running,
          rx_bytes: 732,
          tx_bytes: 916,
          uptime_seconds: 3700,
        },
      });
    }
    if (path === '/api/v1/vpn/tunnel') {
      tunnelBodies.push(request.postDataJSON());
      txnState = 'pending';
      return route.fulfill({ status: 202, json: transaction() });
    }
    if (path === '/api/v1/vpn/profiles') return route.fulfill({ json: profiles() });
    if (request.method() !== 'GET') {
      selected = path.includes('office') ? 'office' : 'home';
      selections.push(selected);
      return route.fulfill({ json: profiles() });
    }
    return route.continue();
  });
  await page.route('**/api/v1/transactions/**', (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith('/confirm')) {
      txnState = 'confirmed';
      running = selected;
    }
    if (path.endsWith('/rollback')) txnState = 'rolled_back';
    return route.fulfill({ json: transaction() });
  });

  await openRoute(page, '/vpn/wireguard', { width: 1280, height: 800, scheme: 'light' });
  const row = (name: string) => page.getByRole('row').filter({ hasText: name });
  const alert = page.getByRole('alertdialog');
  await expect(row('Home')).toContainText('In use');
  await expect(page.locator('main')).toContainText('1h 1m');

  // Backing out changes nothing.
  await page.getByRole('button', { name: 'Switch to Office', exact: true }).click();
  await alert.getByRole('button', { name: 'Cancel', exact: true }).click();
  expect(selected).toBe('home');

  await page.getByRole('button', { name: 'Switch to Office', exact: true }).click();
  await alert.getByRole('button', { name: 'Switch', exact: true }).click();
  await page.getByRole('button', { name: 'Roll back', exact: true }).click();
  expect(tunnelBodies).toEqual([{ enabled: true }]);
  await expect(page.locator('main')).toContainText('The tunnel still uses Home');
  await expect(row('Home')).toContainText('In use');
  await expect(row('Office')).toContainText('Selected');

  await page.getByRole('button', { name: 'Keep Home' }).click();
  await expect(page.locator('main')).not.toContainText('still uses');
  await expect(page.locator('body')).toContainText('The tunnel keeps using Home.');

  // Another device selects Office here: the switch must still name what it applies.
  selected = 'office';

  await page.getByRole('button', { name: 'Switch to Office', exact: true }).click();
  await alert.getByRole('button', { name: 'Switch', exact: true }).click();
  await page.getByRole('button', { name: /^Keep change/ }).click();
  expect(selections).toEqual(['office', 'home', 'office']);
  await expect(row('Office')).toContainText('In use');
  await expect(row('Home')).not.toContainText('In use');
});

test('refused split tunnel routes come back as typed', async ({ page }) => {
  await page.route('**/api/v1/vpn/split', (route) =>
    route.request().method() === 'GET'
      ? route.fulfill({ json: { routes: ['10.0.0.0/8'] } })
      : route.fulfill({ status: 400, json: { code: 'validation' } }),
  );
  await openRoute(page, '/vpn', { width: 390, height: 844, scheme: 'dark' });
  await page
    .locator('[data-slot=settings-row]', { hasText: 'Split: 1 routes use the VPN' })
    .getByRole('button', { name: 'Edit', exact: true })
    .click();
  const routes = page.getByRole('dialog').getByRole('textbox');
  await routes.fill('10.0.0.0/8\n10.1.0/16');
  await page.getByRole('button', { name: 'Save routes' }).click();
  await expect(page.getByText(/Enter up to 32 distinct IPv4 prefixes/)).toBeVisible();
  await expect(routes).toHaveValue('10.0.0.0/8\n10.1.0/16');
});
