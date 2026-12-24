// Screenshots of the shared overlays (docs/web-ui.md): a confirmation dialog, the pending
// transaction toast and a result toast. Only the responses that start a flow are stubbed;
// nothing writes to the mock daemon.

const PENDING_TXN = {
  configs: ['wireless'],
  id: 'screenshot-txn',
  started: '2026-11-13T22:47:16Z',
  state: 'pending',
  summary: 'wifi: disable TravelAP',
  window_seconds: 60,
};

const KEPT_TXN = {
  ...PENDING_TXN,
  state: 'confirmed',
  summary: 'wifi: join Neighbor2',
  saved_uplink: 'saved',
};

const DIALOG = '[role="alertdialog"]';
const TOAST = '[data-sonner-toast]';

async function openHeaderMenu(driver, base, vp) {
  await driver.open(`${base}/#/`, vp);
  const trigger = driver.page.locator('header button[aria-label="Open menu"]');
  await trigger.waitFor({ state: 'visible' });
  await trigger.focus();
  await driver.page.keyboard.press('Enter');
  await driver.page.locator('[data-slot="dropdown-menu-content"]').waitFor({ state: 'visible' });
}

async function rebootDialog(driver, base, vp, shoot) {
  await openHeaderMenu(driver, base, vp);
  await driver.page
    .locator('[data-slot="dropdown-menu-item"]', { hasText: 'Restart router' })
    .click();
  await driver.page.locator(DIALOG).waitFor({ state: 'visible' });
  await shoot('system-reboot-dialog');
}

async function apDisableFlow(driver, base, vp, shoot) {
  await driver.open(`${base}/#/wifi`, vp);
  const apSwitch = driver.page
    .locator('main [id^="ap-"][aria-checked="true"]:not([disabled])')
    .first();
  await apSwitch.waitFor({ state: 'visible' });
  await apSwitch.click();
  await driver.page.locator(DIALOG).waitFor({ state: 'visible' });
  await shoot('wifi-ap-disable-dialog');
  await driver.page.locator(DIALOG).getByRole('button', { name: 'Disable', exact: true }).click();
  await driver.page.locator(TOAST).first().waitFor({ state: 'visible' });
  await shoot('wifi-pending-toast');
}

// The daemon kept a wired client's join itself (ADR 0050).
async function joinKept(driver, base, vp, shoot) {
  await driver.open(`${base}/#/internet?connect`, vp);
  await driver.page.locator('[role="dialog"] [aria-label="Join Neighbor2"]').click();
  await driver.page.locator('[role="dialog"] input[type="password"]').fill('test-password');
  await shoot('wifi-join-dialog');
  await driver.page.locator('[role="dialog"] button[type="submit"]').click();
  const settled = driver.page.locator(TOAST, { hasText: /Connected to|Change confirmed/ });
  await settled.waitFor({ state: 'visible' });
  await shoot('wifi-join-result-toast');
}

async function scheduleLockout(driver, base, vp, shoot) {
  await driver.open(`${base}/#/wifi`, vp);
  await driver.page
    .locator('main')
    .getByRole('button', { name: 'Add schedule', exact: true })
    .click();
  const dialog = driver.page.locator('[role="dialog"]');
  await dialog.waitFor({ state: 'visible' });
  await shoot('wifi-schedule-dialog');
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await driver.page.locator(DIALOG).waitFor({ state: 'visible' });
  await shoot('wifi-schedule-lockout-dialog');
}

async function navSheet(driver, base, vp, shoot) {
  if (!vp.mobile) return;
  await driver.open(`${base}/#/network/dhcp`, vp);
  const menu = driver.page.locator('header button[aria-controls="sidebar"]');
  await menu.waitFor({ state: 'visible' });
  await menu.click();
  await driver.page.locator('[data-slot="sheet-content"] nav').waitFor({ state: 'visible' });
  await shoot('nav-sheet');
}

async function headerMenu(driver, base, vp, shoot) {
  await openHeaderMenu(driver, base, vp);
  await shoot('header-menu');
}

async function resultToast(driver, base, vp, shoot) {
  await driver.open(`${base}/#/vpn/wireguard`, vp);
  await driver.page
    .locator('main')
    .getByRole('button', { name: 'Add profile', exact: true })
    .click();
  const form = driver.page.locator('[role="dialog"] form');
  await form.waitFor({ state: 'visible' });
  await shoot('wireguard-add-dialog');
  await form.locator('input').first().fill('Office');
  await form.locator('textarea').first().fill('[Interface]');
  await driver.page.locator('[role="dialog"] button[type="submit"]').click();
  await driver.page.locator(TOAST).first().waitFor({ state: 'visible' });
  await shoot('vpn-error-toast');
}

async function connectDialog(driver, base, vp, shoot) {
  await driver.open(`${base}/#/internet`, vp);
  await driver.page
    .locator('main header')
    .getByRole('button', { name: 'Connect to WiFi', exact: true })
    .click();
  await driver.page
    .locator('[role="dialog"]', { hasText: 'HomeUplink' })
    .waitFor({ state: 'visible' });
  await shoot('internet-connect-dialog');
  await driver.page.locator('[role="dialog"] [aria-label="Rejoin HomeUplink"]').click();
  await driver.page.locator('[role="dialog"] input[type="password"]').waitFor({ state: 'visible' });
  await shoot('wifi-join-connected-dialog');
}

// testdata/device/axt1800-25.12.6/factory-default/uci-show-wireless.txt as the API lists it.
const FACTORY_APS = {
  aps: ['radio0', 'radio1'].map((radio, i) => ({
    section: `default_${radio}`,
    radio,
    band: i === 0 ? '5g' : '2g',
    ssid: 'OpenWrt',
    enabled: false,
    guest: false,
    security: 'open',
  })),
};

async function wifiFirstRun(driver, base, vp, shoot) {
  const handler = (route) => {
    const req = route.request();
    const path = new URL(req.url()).pathname;
    if (req.method() !== 'GET') return route.continue();
    if (path === '/api/v1/wifi/aps') return route.fulfill({ json: FACTORY_APS });
    if (path === '/api/v1/wifi') return route.fulfill({ json: { radios: [], stas: [], aps: [] } });
    // No event stream: the shell falls back to polling, which reads the stubbed alerts.
    if (path === '/api/v1/dashboard/events') {
      return route.fulfill({ status: 503, json: { code: 'unavailable' } });
    }
    if (path === '/api/v1/system/alerts') {
      return route.fulfill({
        json: {
          alerts: [
            { id: 'wifi_not_set_up', severity: 'danger', code: 'wifi_not_set_up', since: null },
          ],
        },
      });
    }
    return route.continue();
  };
  await driver.page.route('**/api/v1/**', handler);
  try {
    await driver.open(`${base}/#/wifi`, vp);
    await driver.page.locator('main', { hasText: 'Turn on WiFi' }).waitFor({ state: 'visible' });
    await driver.page.locator('body', { hasText: 'WiFi is off' }).waitFor({ state: 'visible' });
    await shoot('wifi-first-run');
  } finally {
    await driver.page.unroute('**/api/v1/**', handler);
  }
}

// An install whose last step failed: package present and off, guard kept.
const UNFINISHED_TAILSCALE = {
  installed: true,
  version: '1.106.4-r2',
  running: false,
  busy: true,
  blocked: true,
  install_unfinished: true,
  backend_state: '',
  auth_url: '',
  self: { id: '', host_name: '', dns_name: '', ips: [], online: false },
  magic_dns: { enabled: false, suffix: '' },
  exit_nodes: [],
  prefs: {
    exit_node: '',
    advertise_routes: [],
    ssh: false,
    accept_dns: false,
    want_running: false,
  },
  health: [],
  settings: { exit_node: '', advertise_lan: false, ssh: false },
  firewall_in_sync: false,
};

// A settings change that failed on a connected router: guard kept, nothing running.
const INTERRUPTED_TAILSCALE = {
  ...UNFINISHED_TAILSCALE,
  running: true,
  install_unfinished: false,
  backend_state: 'Running',
  self: {
    id: 'nSelfCNTRL',
    host_name: 'travo',
    dns_name: 'travo.tail0000.ts.net.',
    ips: ['100.64.0.1'],
    online: true,
  },
  magic_dns: { enabled: true, suffix: 'tail0000.ts.net' },
  firewall_in_sync: true,
};

async function tailscaleUnfinished(driver, base, vp, shoot) {
  for (const [name, path, json, ready] of [
    ['tailscale-install-unfinished', '/vpn/tailscale', UNFINISHED_TAILSCALE, 'Finish install'],
    ['tailscale-change-unfinished', '/vpn/tailscale', INTERRUPTED_TAILSCALE, 'Log out'],
    ['vpn-tailscale-unfinished', '/vpn', INTERRUPTED_TAILSCALE, 'Connected'],
  ]) {
    const handler = (route) => {
      const req = route.request();
      if (req.method() !== 'GET' || new URL(req.url()).pathname !== '/api/v1/tailscale') {
        return route.fallback();
      }
      return route.fulfill({ json });
    };
    await driver.page.route('**/api/v1/tailscale', handler);
    try {
      await driver.open(`${base}/#${path}`, vp);
      await driver.page.locator('main', { hasText: ready }).waitFor({ state: 'visible' });
      await shoot(name);
    } finally {
      await driver.page.unroute('**/api/v1/tailscale', handler);
    }
  }
}

// The hotel DNS bypass is still on after the uplink went away (#443).
const BYPASS_NO_UPLINK = {
  active_interface: null,
  uplink_interface: null,
  carrier: null,
  medium: null,
  internet: 'offline',
  portal_url: null,
  captive: {
    dns_bypass: true,
    pending: false,
    restore_in_seconds: 272,
    dhcp_renew: 'not_applicable',
  },
};

async function captiveNoUplink(driver, base, vp, shoot) {
  const handler = (route) => {
    const path = new URL(route.request().url()).pathname;
    // No event stream: the dashboard falls back to polling, which reads the stub.
    if (path === '/api/v1/dashboard/events') {
      return route.fulfill({ status: 503, json: { code: 'unavailable' } });
    }
    if (path === '/api/v1/dashboard/connectivity') return route.fulfill({ json: BYPASS_NO_UPLINK });
    return route.fallback();
  };
  await driver.page.route('**/api/v1/dashboard/**', handler);
  try {
    await driver.open(`${base}/#/`, vp);
    await driver.page
      .getByRole('button', { name: 'Restore DNS now', exact: true })
      .waitFor({ state: 'visible' });
    await shoot('dashboard-captive-no-uplink');
  } finally {
    await driver.page.unroute('**/api/v1/dashboard/**', handler);
  }
}

/** Runs every overlay flow at each viewport and scheme; `out(name, vp, scheme)` names the file. */
export async function shootOverlays(driver, base, viewports, schemes, out) {
  const handler = (route) => {
    const req = route.request();
    const path = new URL(req.url()).pathname;
    if (req.method() === 'POST' && /^\/api\/v1\/wifi\/aps\/[^/]+$/.test(path)) {
      return route.fulfill({ status: 202, json: PENDING_TXN });
    }
    if (req.method() === 'POST' && path === '/api/v1/wifi/join') {
      return route.fulfill({ status: 202, json: KEPT_TXN });
    }
    if (req.method() === 'GET' && path === '/api/v1/transactions/screenshot-txn') {
      return route.fulfill({ status: 200, json: PENDING_TXN });
    }
    if (req.method() === 'POST' && path === '/api/v1/vpn/profiles') {
      return route.fulfill({ status: 422, json: { code: 'invalid_profile' } });
    }
    if (req.method() === 'PUT' && path === '/api/v1/wifi/schedule') {
      return route.fulfill({ status: 409, json: { code: 'wifi_lockout_risk' } });
    }
    return route.continue();
  };
  await driver.page.route('**/api/v1/**', handler);
  try {
    for (const flow of [
      rebootDialog,
      apDisableFlow,
      joinKept,
      scheduleLockout,
      resultToast,
      navSheet,
      headerMenu,
      connectDialog,
      wifiFirstRun,
      tailscaleUnfinished,
      captiveNoUplink,
    ]) {
      for (const viewport of viewports) {
        for (const scheme of schemes) {
          await flow(driver, base, { ...viewport, scheme }, async (name) => {
            const path = out(name, viewport.width, scheme);
            await driver.screenshot(path);
            console.log(`wrote ${path}`);
          });
        }
      }
    }
  } finally {
    await driver.page.unroute('**/api/v1/**', handler);
  }
}
