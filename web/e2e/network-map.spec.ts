import { expect, type Page, test } from '@playwright/test';
import { openRoute } from './helpers';

/** Distances and collisions of what the map shows. */
function measure(page: Page) {
  return page.locator('figure').evaluate((map) => {
    const box = map.getBoundingClientRect();
    const middle = (e: Element) => {
      const r = e.getBoundingClientRect();
      return r.left + r.width / 2 - box.left;
    };
    const nodes = (part: string) => [...map.querySelectorAll(`[data-part="${part}"] a:has(> svg)`)];
    const [source, router, client] = ['sources', 'router', 'clients'].map((part) =>
      middle(nodes(part)[0] as Element),
    ) as [number, number, number];
    const shown = [...map.querySelectorAll('[data-part] *')].filter((e) => e.clientWidth > 1);
    const labels = nodes('sources')
      .concat(nodes('clients'))
      .map((e) => e.lastElementChild as Element)
      .concat([...map.querySelectorAll('[data-part="marks"] > *')])
      .map((e) => e.getBoundingClientRect());
    const obstacles = [
      ...map.querySelectorAll('a:has(> svg)'),
      ...map.querySelectorAll('[data-part="router"] a, [data-part="router"] > div > div'),
    ].map((e) => e.getBoundingClientRect());
    const hit = (a: DOMRect, b: DOMRect) =>
      a.left < b.right - 1 && b.left < a.right - 1 && a.top < b.bottom - 1 && b.top < a.bottom - 1;
    return {
      offCentre: Math.abs(router - box.width / 2),
      uneven: Math.abs(source + client - box.width),
      cut: shown
        .filter((e) => e.matches('.truncate') && e.scrollWidth > e.clientWidth)
        .map((e) => e.textContent),
      outside: shown.filter((e) => {
        const r = e.getBoundingClientRect();
        return (
          r.right > box.right + 1 ||
          r.left < box.left - 1 ||
          r.top < box.top - 1 ||
          r.bottom > box.bottom + 1
        );
      }).length,
      overlaps: labels.filter((a) => [...obstacles, ...labels].some((b) => a !== b && hit(a, b)))
        .length,
    };
  });
}

// Phones, both sides of the 900px sidebar, the narrowest beside the VPN column, and a wide one.
for (const width of [320, 390, 640, 768, 899, 900, 1024, 1264, 1280, 1440]) {
  test(`network map is centred and complete at ${width}px`, async ({ page }) => {
    await openRoute(page, '/', { width, height: 800, scheme: 'dark' });
    await expect(page.locator('[data-part="sources"] a .truncate').first()).toBeVisible();
    const seen = await measure(page);
    expect(seen.offCentre).toBeLessThan(1);
    expect(seen.uneven).toBeLessThan(1);
    // On the narrowest phone the network name may be cut; the details have it in full.
    const cut = width === 320 ? seen.cut.filter((text) => text !== 'HomeUplink') : seen.cut;
    expect({ ...seen, cut }).toMatchObject({ cut: [], outside: 0, overlaps: 0 });
  });
}

type Patch = (path: string, json: Record<string, never>, read: number) => boolean | undefined;
/** Changes the dashboard's answers; true from `patch` fails the read. Without the stream every
 * source is polled, so all of them pass here. */
async function patchReads(page: Page, patch: Patch) {
  const reads: Record<string, number> = {};
  await page.route(/\/api\/v1\/(dashboard|tailscale|system\/info|clients)/, async (route) => {
    const path = new URL(route.request().url()).pathname.replace('/api/v1/', '');
    if (path === 'dashboard/events') return route.abort();
    const response = await route.fetch();
    const json = await response.json();
    reads[path] = (reads[path] ?? 0) + 1;
    if (patch(path, json, reads[path])) return route.fulfill({ status: 503, json: {} });
    return route.fulfill({ response, json });
  });
}

for (const width of [320, 390, 900, 1440]) {
  test(`a busy network map keeps its parts apart at ${width}px`, async ({ page }) => {
    await patchReads(page, (path, json) => {
      if (path === 'dashboard/uplinks') {
        for (const u of json.uplinks as Record<string, unknown>[]) {
          Object.assign(u, { configured: true, up: true, device: u.device ?? u.name });
          if (u.name === 'wwan') u.ssid = 'Hotel Bellevue Guest WiFi 5G';
        }
      }
      if (path === 'dashboard/throughput') {
        const interfaces = ['phy0-sta0', 'wan', 'usbtether'].map((name) => ({
          name,
          rx_bytes_per_second: 88.8e6 / 8,
          tx_bytes_per_second: 22.4e6 / 8,
        }));
        Object.assign(json, { interfaces });
      }
      if (path === 'tailscale') {
        Object.assign(json, { installed: true, running: true, backend_state: 'Running' });
      }
      return undefined;
    });
    await openRoute(page, '/', { width, height: 800, scheme: 'dark' });
    await expect(page.locator('figure')).toContainText('Standby');
    await expect(page.locator('[data-part="sources"] [data-rate]').first()).toContainText(
      '89 Mbit/s',
    );
    await expect(page.locator('[data-part="router-badges"]')).toContainText('Tailscale');
    const seen = await measure(page);
    expect(seen).toMatchObject({ outside: 0, overlaps: 0 });
    // Only the network name may be cut; the details have it in full.
    expect(seen.cut.filter((text) => !text?.startsWith('Hotel'))).toEqual([]);
  });

  test(`old values, a login page and a long name fit the map at ${width}px`, async ({ page }) => {
    await patchReads(page, (path, json, read) => {
      if (path === 'dashboard/connectivity') Object.assign(json, { internet: 'captive' });
      if (path === 'system/info') {
        Object.assign(json, { hostname: 'TravelRouterLivingRoomUpstairs01' });
      }
      if (path === 'clients') Object.assign(json, { partial: true });
      return path === 'dashboard/uplinks' && read > 1;
    });
    await openRoute(page, '/', { width, height: 800, scheme: 'dark' });
    const map = page.locator('figure');
    await expect(map.locator('[data-part="sources"]')).toContainText('Login needed');
    await expect(map.locator('[data-part="router"]')).toContainText('TravelRouter');
    await expect(map.locator('[data-part="marks"]')).toContainText('Incomplete');
    await expect(map.locator('[data-part="marks"]')).toContainText('Last known value', {
      timeout: 15_000,
    });
    const seen = await measure(page);
    expect(seen).toMatchObject({ cut: [], outside: 0, overlaps: 0 });
  });
}

test('uplinks that cannot be read offer a retry', async ({ page }) => {
  let broken = true;
  await patchReads(page, (path) => path === 'dashboard/uplinks' && broken);
  await openRoute(page, '/', { width: 390, height: 800, scheme: 'dark' });
  const retry = page.getByRole('button', { name: 'Retry' }).first();
  await expect(retry).toBeVisible();
  broken = false;
  await retry.click();
  await expect(page.locator('[data-part="sources"]')).toContainText('Active');
  await expect(retry).toBeHidden();
});

test('the sidebar starts at 900px, a menu button replaces it below', async ({ page }) => {
  await openRoute(page, '/', { width: 899, height: 800, scheme: 'dark' });
  const menu = page.locator('button[aria-controls="sidebar"]');
  await expect(menu).toBeVisible();
  await expect(page.locator('aside#sidebar')).toHaveCount(0);
  await page.setViewportSize({ width: 900, height: 800 });
  await expect(menu).toBeHidden();
  await expect(page.locator('aside#sidebar')).toBeVisible();
});

test.describe('touch', () => {
  test.use({ hasTouch: true });
  test('a tap opens the details of an uplink, their link its page', async ({ page }) => {
    await openRoute(page, '/', { width: 390, height: 800, scheme: 'dark' });
    const uplink = page.locator('[data-part="sources"]').getByRole('link', { name: 'WiFi' });
    const details = page.locator('[data-slot="hover-card-content"]');
    await uplink.tap();
    await expect(details).toContainText('Gateway');
    await uplink.tap();
    await expect(details).toBeHidden();
    await uplink.tap();
    await expect(details).toBeVisible();
    await page.getByRole('heading', { name: 'Network map' }).tap();
    await expect(details).toBeHidden();
    await uplink.tap();
    await details.getByRole('link').tap();
    await expect(page).toHaveURL(/#\/internet$/);
  });
});
