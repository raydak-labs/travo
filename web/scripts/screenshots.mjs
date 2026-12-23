// Writes PNG screenshots of the UI at mobile and desktop widths in light and dark scheme.
// Expects the daemon and `vite preview` already running (see `mise run screenshots`).
// SCREENSHOT_MARKS (a marks file, see screenshot-marks.mjs) also stores each mark's element rects.
import { mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { chromium } from '@playwright/test';
import { historyBody, usageBody } from './chart-stubs.mjs';
import { readMarks, rectsPath, shotKey, toShotRects } from './screenshot-marks.mjs';
import { shootOverlays } from './screenshots-overlays.mjs';

const BASE_URL = process.env.SCREENSHOT_URL ?? `http://localhost:${process.env.WEB_PORT ?? 18092}`;
// Login and setup are only reachable signed out; the rest needs the session (see main).
const SIGNED_IN_ROUTES = [
  '/',
  '/internet',
  '/internet/usage',
  '/wifi',
  '/vpn',
  '/vpn/wireguard',
  '/vpn/tailscale',
  '/clients',
  '/services',
  '/services/adguard',
  '/services/sqm',
  '/network/lan',
  '/network/port-forwards',
  '/network/ipv6',
  '/network/diagnostics',
  '/system',
  '/system/hardware',
  '/system/logs',
  '/system/firmware',
  '/system/access',
];
const MOCK_PASSWORD = 'mock-password';
const VIEWPORTS = [
  { width: 390, height: 844, mobile: true },
  { width: 1280, height: 800, mobile: false },
];
const SCHEMES = ['light', 'dark'];

const OUT_DIR = fileURLToPath(new URL('../screenshots/', import.meta.url));

/** `/` becomes `dashboard`; other routes drop their slashes (`/system` -> `system`). */
export function routeName(route) {
  return route === '/' ? 'dashboard' : route.replace(/\//g, '');
}

export function screenshotPath(route, width, scheme) {
  return `${OUT_DIR}${routeName(route)}-${width}-${scheme}.png`;
}

async function openPage(page, url, { width, height, scheme = 'light' }) {
  await page.setViewportSize({ width, height });
  await page.emulateMedia({ colorScheme: scheme, reducedMotion: 'reduce' });
  if (page.url().startsWith('http')) {
    await page.evaluate((s) => localStorage.setItem('theme', s), scheme);
    await page.goto('about:blank');
    await page.goto(url);
  } else {
    await page.goto(url);
    const current = await page.evaluate((s) => {
      const cur = document.documentElement.getAttribute('data-theme');
      localStorage.setItem('theme', s);
      return cur;
    }, scheme);
    if (current !== scheme) {
      await page.goto('about:blank');
      await page.goto(url);
    }
  }
  await page.locator('#app > :not(script)').first().waitFor({ state: 'attached' });
  await page.waitForFunction(() => !document.querySelector('[aria-busy="true"]'));
}

async function capture(page, path, marks) {
  const entries = marks?.[shotKey(path)];
  if (entries) {
    const perMark = [];
    for (const { selectors } of entries) {
      const { rects, viewport, scale } = await page.evaluate(
        (sels) => ({
          rects: sels
            .map((s) => document.querySelector(s))
            .filter(Boolean)
            .map((el) => el.getBoundingClientRect())
            .map((r) => ({ x: r.x, y: r.y, width: r.width, height: r.height })),
          viewport: { width: window.innerWidth, height: window.innerHeight },
          scale: window.devicePixelRatio,
        }),
        selectors,
      );
      perMark.push(toShotRects(rects, viewport, scale));
    }
    writeFileSync(rectsPath(path), JSON.stringify(perMark));
  }
  await page.screenshot({ path });
}

async function shootAll(driver, routes) {
  for (const route of routes) {
    for (const vp of VIEWPORTS) {
      for (const scheme of SCHEMES) {
        await driver.open(`${BASE_URL}/#${route}`, { ...vp, scheme });
        const out = screenshotPath(route, vp.width, scheme);
        await driver.screenshot(out);
        console.log(`wrote ${out}`);
      }
    }
  }
}

async function signIn(driver) {
  await driver.open(`${BASE_URL}/#/login`, { width: 1280, height: 800, scheme: 'light' });
  await driver.page.locator('#login-password').fill(MOCK_PASSWORD);
  await driver.page.locator('form button[type="submit"]').click();
  await driver.page.waitForFunction(() => location.hash === '#/' && !!document.querySelector('dl'));
}

// The mock device has no network config and therefore covers disabled through the real daemon.
// Render the other states locally by stubbing only their status response; no router is involved.
async function shootVpnStates(driver) {
  for (const state of ['configured', 'enabled_not_up', 'no_handshake', 'connected']) {
    const status = {
      state,
      stale: false,
      observed_at: '2026-11-13T22:47:16Z',
      handshake_age_seconds: state === 'connected' ? 14 : null,
    };
    const handler = (route) => route.fulfill({ json: status });
    await driver.page.route('**/api/v1/vpn/status', handler);
    try {
      const pages = state === 'configured' ? ['vpn', 'dashboard'] : ['vpn'];
      for (const target of pages) {
        for (const vp of VIEWPORTS) {
          for (const scheme of SCHEMES) {
            await driver.open(`${BASE_URL}/#/${target === 'dashboard' ? '' : target}`, {
              ...vp,
              scheme,
            });
            const out = `${OUT_DIR}${target === 'vpn' ? 'vpn' : 'dashboard-vpn'}-${state}-${vp.width}-${scheme}.png`;
            await driver.screenshot(out);
            console.log(`wrote ${out}`);
          }
        }
      }
    } finally {
      await driver.page.unroute('**/api/v1/vpn/status', handler);
    }
  }
}

// A fresh mock daemon has no history or usage yet. Stub them (chart-stubs.mjs) so the charts are visible.
async function shootCharts(driver, route, name, anchor) {
  const historyHandler = (r) => {
    if (r.request().method() !== 'GET') return r.continue();
    const hours = Number(new URL(r.request().url()).searchParams.get('hours') ?? 24);
    return r.fulfill({ json: historyBody(hours) });
  };
  const usageHandler = (r) => {
    if (r.request().method() !== 'GET') return r.continue();
    return r.fulfill({ json: usageBody() });
  };
  await driver.page.route('**/api/v1/stats/history**', historyHandler);
  await driver.page.route('**/api/v1/network/usage', usageHandler);
  try {
    for (const vp of VIEWPORTS) {
      for (const scheme of SCHEMES) {
        await driver.open(`${BASE_URL}/#${route}`, { ...vp, scheme });
        // The Internet page draws its daily charts on demand.
        const details = driver.page.getByRole('button', { name: 'Show details', exact: true });
        if ((await details.count()) > 0) {
          await details.click();
          // The chart library loads on demand: shoot once every plot is drawn.
          await driver.page.waitForFunction(
            () => document.querySelector('canvas') && !document.querySelector('[aria-busy="true"]'),
          );
        }
        await driver.page.evaluate((sel) => {
          document.querySelector(sel)?.scrollIntoView();
          window.scrollBy(0, -72);
        }, anchor);
        const out = `${OUT_DIR}${name}-${vp.width}-${scheme}.png`;
        await driver.screenshot(out);
        console.log(`wrote ${out}`);
      }
    }
  } finally {
    await driver.page.unroute('**/api/v1/stats/history**', historyHandler);
    await driver.page.unroute('**/api/v1/network/usage', usageHandler);
  }
}

async function main() {
  // Start empty: a page that no longer exists must not leave an old shot behind.
  rmSync(OUT_DIR, { recursive: true, force: true });
  mkdirSync(OUT_DIR, { recursive: true });
  const marks = readMarks(process.env.SCREENSHOT_MARKS);
  const browser = await chromium.launch();
  const context = await browser.newContext({
    deviceScaleFactor: 2,
    reducedMotion: 'reduce',
  });
  const page = await context.newPage();
  const driver = {
    page,
    open: (url, opts) => openPage(page, url, opts),
    screenshot: (path) => capture(page, path, marks),
  };
  try {
    await shootAll(driver, ['/login']);
    const firstRunHandler = (route) =>
      route.request().method() === 'GET'
        ? route.fulfill({ json: { password_set: false } })
        : route.continue();
    await page.route('**/api/v1/setup', firstRunHandler);
    await shootAll(driver, ['/setup']);
    await page.unroute('**/api/v1/setup', firstRunHandler);

    await signIn(driver);
    await shootAll(driver, SIGNED_IN_ROUTES);
    await shootVpnStates(driver);
    await shootCharts(driver, '/', 'dashboard-history', '[aria-label="Time range"]');
    await shootCharts(driver, '/internet/usage', 'internet-usage', '[aria-label="Period"]');
    await shootOverlays(
      driver,
      BASE_URL,
      VIEWPORTS,
      SCHEMES,
      (name, width, scheme) => `${OUT_DIR}${name}-${width}-${scheme}.png`,
    );
  } finally {
    await browser.close();
  }
}

main().catch((err) => {
  console.error(err.message);
  process.exitCode = 1;
});
