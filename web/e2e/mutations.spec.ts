import { expect, test } from '@playwright/test';
import { openRoute } from './helpers';

const TEST_SSH_KEY =
  'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl e2e@laptop';

test('DDNS save updates via TanStack mutation and refills form', async ({ page }) => {
  let state = {
    installed: true,
    enabled: false,
    service: 'duckdns.org',
    services: ['duckdns.org', 'cloudflare.com-v4'],
    domain: '',
    username: '',
    password_set: false,
    registered_ip: '',
    last_update: '',
  };
  let savedBody: Record<string, unknown> | undefined;

  await page.route('**/api/v1/network/ddns', async (route) => {
    const req = route.request();
    if (req.method() === 'GET') {
      return route.fulfill({ json: state });
    }
    if (req.method() === 'PUT') {
      savedBody = req.postDataJSON() as Record<string, unknown>;
      state = {
        ...state,
        enabled: Boolean(savedBody.enabled),
        service: String(savedBody.service ?? state.service),
        domain: String(savedBody.domain ?? ''),
        username: String(savedBody.username ?? ''),
        password_set: true,
      };
      return route.fulfill({ json: state });
    }
    return route.continue();
  });

  await openRoute(page, '/network/port-forwards', { width: 1280, height: 800, scheme: 'light' });
  await page.getByRole('textbox', { name: 'Host name' }).fill('trip.duckdns.org');
  await page.getByLabel('Token or password').fill('secret-token');
  await page.getByRole('button', { name: 'Save dynamic DNS', exact: true }).click();

  await expect(page.locator('[data-sonner-toast]')).toContainText('Dynamic DNS saved');
  expect(savedBody?.domain).toBe('trip.duckdns.org');
  await expect(page.getByLabel('Token or password')).toHaveValue('');
});

test('SSH keys add and remove invalidate query cache cleanly', async ({ page }) => {
  await openRoute(page, '/system/access', { width: 1280, height: 800, scheme: 'light' });

  await page.getByRole('button', { name: 'Add key', exact: true }).click();
  const dialog = page.getByRole('dialog');
  await dialog.locator('textarea').fill(TEST_SSH_KEY);
  await dialog.getByRole('button', { name: 'Add key', exact: true }).click();

  await expect(dialog).toHaveCount(0);
  await expect(page.locator('main')).toContainText('e2e@laptop');

  await page.locator('[aria-label="Remove e2e@laptop"]').click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Remove', exact: true }).click();
  await expect(page.locator('[aria-label="Remove e2e@laptop"]')).toHaveCount(0);
});

test('Clients reservation save and removal invalidate query cache cleanly', async ({ page }) => {
  await openRoute(page, '/clients', { width: 1280, height: 800, scheme: 'light' });

  const actionsButton = page.locator('main button[aria-label^="Actions for "]').first();
  await expect(actionsButton).toBeVisible();
  await actionsButton.click();
  await page.getByRole('menuitem', { name: 'Edit' }).click();

  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  await dialog.getByRole('checkbox').check();
  await dialog.getByLabel('Host name (optional)').fill('travel-laptop');
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();

  await expect(dialog).toHaveCount(0);
  await expect(page.locator('main')).toContainText('travel-laptop');

  // Remove the reservation so the mock daemon stays clean.
  await expect(page.locator('main')).toContainText('Reserved IP');
  await page.getByRole('button', { name: 'Actions for travel-laptop' }).click();
  await page.getByRole('menuitem', { name: 'Remove reservation' }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Remove', exact: true }).click();
  await expect(page.locator('main')).not.toContainText('travel-laptop');
});

test('installing SQM on Services reveals SQM in sidebar nav without page reload', async ({
  page,
}) => {
  let sqmInstalled = false;

  await page.route('**/api/v1/sqm', (route) => {
    if (route.request().method() !== 'GET') return route.continue();
    if (!sqmInstalled) {
      return route.fulfill({
        status: 503,
        json: { error: 'SQM is not installed', code: 'sqm_not_installed' },
      });
    }
    return route.fulfill({
      status: 200,
      json: {
        installed: true,
        enabled: false,
        interface: 'wan',
        download: 40000,
        upload: 10000,
        qdisc: 'cake',
        script: 'piece_of_cake.qos',
        linklayer: 'ethernet',
        overhead: 44,
        interfaces: ['wan'],
      },
    });
  });

  await page.route('**/api/v1/services/catalog', (route) => {
    if (route.request().method() !== 'GET') return route.continue();
    return route.fulfill({
      status: 200,
      json: {
        entries: [
          {
            id: 'sqm',
            installed: sqmInstalled,
            built_in: false,
            autostart: sqmInstalled,
            autostart_supported: true,
            running: sqmInstalled,
            running_supported: false,
            packages: ['sqm-scripts', 'luci-app-sqm'],
            size_bytes: 524288,
            luci_path: 'admin/network/sqm',
          },
        ],
      },
    });
  });

  await page.route('**/api/v1/services/catalog/sqm/install', (route) => {
    sqmInstalled = true;
    return route.fulfill({ status: 200, json: { ok: true } });
  });

  await openRoute(page, '/services', { width: 1280, height: 800, scheme: 'light' });
  await expect(page.locator('aside nav a[href="#/services/sqm"]')).toHaveCount(0);

  await page
    .locator('main')
    .getByRole('button', { name: /^Install\b/ })
    .first()
    .click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Install', exact: true }).click();

  await expect(page.locator('aside nav a[href="#/services/sqm"]')).toBeVisible();
});

test('an interrupted Tailscale change is retried from the Tailscale page', async ({ page }) => {
  let state = {
    installed: true,
    version: '1.104.1',
    running: true,
    busy: true,
    blocked: true,
    install_unfinished: false,
    backend_state: 'Running',
    auth_url: '',
    self: {
      id: 'n',
      host_name: 'travo',
      dns_name: 'travo.tail0000.ts.net.',
      ips: ['100.64.0.1'],
      online: true,
    },
    magic_dns: { enabled: true, suffix: 'tail0000.ts.net' },
    exit_nodes: [],
    prefs: {
      exit_node: '',
      advertise_routes: [],
      ssh: false,
      accept_dns: false,
      want_running: true,
    },
    health: [],
    settings: { exit_node: '', advertise_lan: false, ssh: false },
    firewall_in_sync: true,
  };
  let sent: unknown;
  await page.route('**/api/v1/tailscale', (route) => route.fulfill({ json: state }));
  await page.route('**/api/v1/tailscale/settings', (route) => {
    sent = route.request().postDataJSON();
    state = {
      ...state,
      busy: false,
      blocked: false,
      settings: { ...state.settings, ssh: true },
    };
    return route.fulfill({ json: state });
  });

  await openRoute(page, '/vpn/tailscale', { width: 1280, height: 800, scheme: 'light' });
  const header = page.locator('[data-slot="header-toggle"]');
  await expect(header).toContainText('Last change unfinished');
  await expect(page.locator('#tailscale-running')).toBeEnabled();
  await expect(page.getByRole('button', { name: 'Log out', exact: true })).toBeEnabled();

  await page.locator('#tailscale-ssh').click();
  await expect(header).toContainText('Connected');
  expect(sent).toEqual({ exit_node: '', advertise_lan: false, ssh: true });
});

test('the SQM switch saves on its own and keeps unsaved edits', async ({ page }) => {
  const saved = {
    enabled: false,
    interface: 'eth1',
    download: 40000,
    upload: 10000,
    qdisc: 'cake',
    script: 'piece_of_cake.qos',
    linklayer: 'none',
    overhead: 0,
  };
  const writes: unknown[] = [];
  let unreadable = false;
  await page.route('**/api/v1/sqm', (route) => {
    if (unreadable && route.request().method() === 'GET') {
      return route.fulfill({ status: 503, json: { error: 'busy', code: 'sqm_unavailable' } });
    }
    if (route.request().method() !== 'GET') {
      const body = route.request().postDataJSON();
      writes.push(body);
      Object.assign(saved, body);
    }
    return route.fulfill({ status: 200, json: saved });
  });
  await openRoute(page, '/services/sqm', { width: 1280, height: 800, scheme: 'dark' });
  const download = page.getByLabel('Download speed (kbit/s)');
  await download.fill('50000');
  await page.locator('[data-slot="header-toggle"]').getByRole('switch').click();
  await expect(page.locator('[data-slot="header-toggle"]')).toContainText('On');
  expect(writes).toEqual([expect.objectContaining({ enabled: true, download: 40000 })]);
  await expect(download).toHaveValue('50000');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect.poll(() => writes.length).toBe(2);
  // Off again while the reread fails: the switch must not bring the old speed back.
  unreadable = true;
  await expect(page.locator('[data-slot="header-toggle"]').getByRole('switch')).toBeEnabled();
  await page.locator('[data-slot="header-toggle"]').getByRole('switch').click();
  await expect.poll(() => writes.length).toBe(3);
  expect(writes[2]).toEqual(expect.objectContaining({ enabled: false, download: 50000 }));
});

test('replacing two DNS upstreams with the first of them can be saved', async ({ page }) => {
  await page.route('**/api/v1/adguard/doh', (route) =>
    route.fulfill({
      status: 200,
      json: { upstreams: ['https://dns10.quad9.net/dns-query', '1.1.1.1'], encrypted: false },
    }),
  );
  await openRoute(page, '/services/adguard', { width: 1280, height: 800, scheme: 'dark' });
  const save = page.getByRole('button', { name: 'Test and use' });
  await expect(page.getByRole('button', { name: 'Quad9' })).toBeVisible();
  await expect(save).toHaveCount(0);
  await page.getByRole('button', { name: 'Quad9' }).click();
  await expect(save).toBeVisible();
});

test('the factory reset asks for the phrase in its dialog and sends it once', async ({ page }) => {
  const sent: unknown[] = [];
  await page.route('**/api/v1/system/factory-reset', (route) => {
    sent.push(route.request().postDataJSON());
    return route.fulfill({ status: 202, json: {} });
  });
  await openRoute(page, '/system/firmware', { width: 390, height: 844, scheme: 'dark' });
  await page.getByRole('button', { name: 'Erase…' }).click();
  const dialog = page.getByRole('dialog');
  const erase = dialog.getByRole('button', { name: 'Erase everything and restart' });
  await expect(erase).toBeDisabled();
  await dialog.getByRole('textbox').fill('factory');
  await expect(erase).toBeDisabled();
  await dialog.getByRole('textbox').fill('factory reset');
  await erase.click();
  await expect(page.getByText('Factory reset started.')).toBeVisible();
  expect(sent).toHaveLength(1);
});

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
