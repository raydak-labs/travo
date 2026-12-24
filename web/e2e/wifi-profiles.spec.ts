import { expect, type Page, test } from '@playwright/test';
import { expectNoHorizontalOverflow, openRoute, type Scheme } from './helpers';

const VIEWPORT = { width: 390, height: 844 };

async function savedOrder(page: Page): Promise<string> {
  return page.evaluate(() =>
    Array.from(
      document.querySelectorAll(
        'ol[aria-label="Saved WiFi uplinks"] > li [data-slot="field-title"]',
      ),
    )
      .map((el) => el.textContent?.trim().replace(/^\d+\. /, '') ?? '')
      .join(','),
  );
}

async function openInternet(page: Page, scheme: Scheme) {
  await openRoute(page, '/internet', { ...VIEWPORT, scheme });
  await expect(page.locator('main')).toContainText('Saved WiFi uplinks');
}

async function checkBothThemes(page: Page) {
  for (const scheme of ['light', 'dark'] as const) {
    await openInternet(page, scheme);
    await expect
      .poll(async () => {
        const order = await savedOrder(page);
        const empty = await page.locator('main').textContent();
        return order !== '' || (empty?.includes('No saved uplinks') ?? false);
      })
      .toBe(true);
    await expectNoHorizontalOverflow(page);
  }
}

async function saveUplink(page: Page, ssid: string, key: string) {
  const joinButton = page
    .getByRole('dialog')
    .getByRole('button', { name: new RegExp(`^(Join|Rejoin) ${ssid}$`) });
  if ((await joinButton.count()) === 0) {
    await page.getByRole('button', { name: 'Connect to WiFi' }).click();
  }
  await joinButton.click();
  const dialog = page.getByRole('dialog');
  await expect(dialog.locator('input')).toBeVisible();
  await dialog.locator('input').fill(key);
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
}

const openMenu = (page: Page, ssid: string) =>
  page
    .locator('ol[aria-label="Saved WiFi uplinks"] li', { hasText: ssid })
    .locator('[aria-haspopup="menu"]')
    .click();

test('saved uplinks: save, reject duplicate, reorder, select rollback, forget connected warning', async ({
  page,
}) => {
  const calls: { path: string; method: string }[] = [];
  let connectedSsid: string | null = null;

  await page.route('**/api/v1/**', async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const method = request.method();
    calls.push({ path, method });

    if (path.endsWith('/select') || path.startsWith('/api/v1/transactions/')) {
      const state = path.endsWith('/rollback') ? 'rolled_back' : 'pending';
      return route.fulfill({
        status: path.endsWith('/select') ? 202 : 200,
        json: {
          id: '1234567890abcdef',
          configs: ['wireless', 'network', 'firewall'],
          started: '2026-11-16T10:00:00Z',
          summary: 'UI test',
          state,
          window_seconds: 60,
        },
      });
    }

    if (path === '/api/v1/wifi/profiles' && method === 'GET') {
      const response = await route.fetch();
      if (!response.ok()) return route.fulfill({ response });
      const list = (await response.json()) as {
        profiles: { id: string; ssid: string }[];
        connected_id: string | null;
      };
      list.connected_id = list.profiles.find((p) => p.ssid === connectedSsid)?.id ?? null;
      return route.fulfill({ response, json: list });
    }

    return route.continue();
  });

  const writes = (suffix: string) =>
    calls.filter((c) => c.method !== 'GET' && c.path.endsWith(suffix)).length;

  await openInternet(page, 'light');
  await expect(page.locator('main')).toContainText('No saved uplinks');

  await saveUplink(page, 'HomeUplink', 'test-password-1');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect.poll(() => savedOrder(page)).toBe('HomeUplink');

  await saveUplink(page, 'Neighbor2', 'test-password-2');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect.poll(() => savedOrder(page)).toBe('HomeUplink,Neighbor2');
  expect(writes('/wifi/join'), 'save never joins').toBe(0);
  await expect(page.locator('ol[aria-label="Saved WiFi uplinks"] .status-ok')).toHaveCount(0);

  // A failed duplicate save keeps the entered key in the open dialog.
  await saveUplink(page, 'HomeUplink', 'test-password-3');
  await expect(page.locator('body')).toContainText('This uplink is already saved.');
  await expect(page.getByRole('dialog').locator('input')).not.toHaveValue('');
  await page.getByRole('dialog').getByRole('button', { name: 'Cancel', exact: true }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await checkBothThemes(page);

  await openInternet(page, 'light');
  await openMenu(page, 'HomeUplink');
  await expect(page.getByRole('menuitem', { name: 'Move up' })).toBeDisabled();
  await page.keyboard.press('Escape');
  await openMenu(page, 'Neighbor2');
  await expect(page.getByRole('menuitem', { name: 'Move down' })).toBeDisabled();
  await page.getByRole('menuitem', { name: 'Move up' }).click();
  await expect.poll(() => savedOrder(page)).toBe('Neighbor2,HomeUplink');
  await checkBothThemes(page);

  await openInternet(page, 'light');
  await expect(page.locator('main')).not.toContainText('In use');
  // The router runs the change before it is kept, so the mark moves while the question is open.
  connectedSsid = 'HomeUplink';
  await page.locator('ol [aria-label="Join HomeUplink"]').click();
  await expect(page.locator('body')).toContainText('Keep this change?');
  await expect(
    page.locator('ol[aria-label="Saved WiFi uplinks"] li', { hasText: 'HomeUplink' }),
  ).toContainText('In use');
  connectedSsid = null;
  await page.getByRole('button', { name: 'Roll back', exact: true }).click();
  await expect(page.locator('body')).toContainText('Rolled back');
  expect(await savedOrder(page), 'select keeps order').toBe('Neighbor2,HomeUplink');

  connectedSsid = 'Neighbor2';
  await openInternet(page, 'light');
  await expect(page.locator('ol[aria-label="Saved WiFi uplinks"] .status-ok')).toBeVisible();
  await openMenu(page, 'Neighbor2');
  await page.getByRole('menuitem', { name: 'Forget' }).click();
  await expect(page.locator('body')).toContainText('keeps the current connection up');
  await page.getByRole('alertdialog').getByRole('button', { name: 'Forget', exact: true }).click();
  await expect.poll(() => savedOrder(page)).toBe('HomeUplink');
  await checkBothThemes(page);

  // Clean up the remaining profile so the mock daemon stays in its initial state.
  await openInternet(page, 'light');
  await openMenu(page, 'HomeUplink');
  await page.getByRole('menuitem', { name: 'Forget' }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Forget', exact: true }).click();
  await expect(page.locator('main')).toContainText('No saved uplinks');
});

test('a kept join rereads the auto-reconnect status', async ({ page }) => {
  let joined = false;
  await page.route('**/api/v1/wifi/reconnect', (route) =>
    route.fulfill({
      json: joined
        ? { state: 'idle', attempts: 0, max_attempts: 5 }
        : { state: 'exhausted', attempts: 5, max_attempts: 5 },
    }),
  );
  await page.route('**/api/v1/wifi/profiles', (route) =>
    route.fulfill({
      json: {
        profiles: [{ id: 'home', ssid: 'HomeUplink', security: 'wpa2' }],
        connected_id: null,
      },
    }),
  );
  await page.route('**/api/v1/wifi/profiles/home/select', (route) => {
    joined = true;
    return route.fulfill({
      status: 202,
      json: {
        id: '1234567890abcdef',
        configs: ['wireless', 'network', 'firewall'],
        started: '2026-12-23T10:00:00Z',
        summary: 'UI test',
        state: 'confirmed',
        window_seconds: 60,
      },
    });
  });

  await openInternet(page, 'light');
  const notice = page.getByText('Automatic reconnect stopped after 5 attempts.');
  await expect(notice).toBeVisible();
  await page.locator('ol [aria-label="Join HomeUplink"]').click();
  // Well inside the 30 s poll, so only the reread after the join can clear it.
  await expect(notice).toHaveCount(0, { timeout: 10_000 });
});
