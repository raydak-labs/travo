import { readFileSync } from 'node:fs';
import { expect, type Page, test } from '@playwright/test';
import { historyBody, usageBody } from '../scripts/chart-stubs.mjs';
import { expectNoHorizontalOverflow, openRoute, type Scheme, watchProblems } from './helpers';

const VIEWPORTS = [
  { width: 390, height: 844 },
  { width: 1280, height: 800 },
] as const;
const SCHEMES: readonly Scheme[] = ['light', 'dark'];
const CHART = '[aria-roledescription="chart"]';

// Same formats as src/lib/chart.ts formatReadoutTime; Chromium and Node share the machine's zone.
const bucketTime = new Intl.DateTimeFormat('en-US', {
  month: 'short',
  day: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
});
const utcDay = new Intl.DateTimeFormat('en-US', {
  month: 'short',
  day: 'numeric',
  year: 'numeric',
  timeZone: 'UTC',
});

const WWAN_FIRST = 'Down: 0.5 Mbit/s Up: 80 kbit/s';
const WWAN_TENTH = 'Down: 1.1 Mbit/s Up: 0.2 Mbit/s';
const NO_VALUES = 'Down: — Up: —';

const literal = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
const exactly = (text: string) => new RegExp(`^${literal(text)}$`);

function uPlotChunk(): string {
  const manifest = JSON.parse(
    readFileSync(
      new URL('../.svelte-kit/output/client/.vite/manifest.json', import.meta.url),
      'utf8',
    ),
  ) as Record<string, { file: string }>;
  const entry = Object.entries(manifest).find(([source]) =>
    /\/uplot\/dist\/uPlot\.esm\.js$/.test(source),
  );
  if (!entry) throw new Error('uPlot chunk missing from build manifest');
  return entry[1].file;
}

async function stubChartApis(page: Page) {
  await page.route('**/api/v1/stats/history**', (route) => {
    if (route.request().method() !== 'GET') return route.continue();
    const url = new URL(route.request().url());
    const hours = Number(url.searchParams.get('hours') ?? 24);
    return route.fulfill({ json: historyBody(hours) });
  });
  await page.route('**/api/v1/network/usage', (route) => {
    if (route.request().method() !== 'GET') return route.continue();
    return route.fulfill({ json: usageBody() });
  });
}

async function readoutText(page: Page, n: number): Promise<string> {
  return page.evaluate(
    ({ sel, idx }) => {
      const chart = document.querySelectorAll(sel)[idx];
      return (
        chart?.parentElement
          ?.querySelector('[aria-live="polite"]')
          ?.textContent?.replace(/\s+/g, ' ')
          .trim() ?? ''
      );
    },
    { sel: CHART, idx: n },
  );
}

async function expectReadout(page: Page, n: number, pattern: RegExp, what: string) {
  await expect.poll(() => readoutText(page, n), { message: what }).toMatch(pattern);
}

async function checkCanvases(page: Page, count: number) {
  await expect(page.locator(`${CHART} canvas`)).toHaveCount(count);
  await expect(page.locator(`${CHART}[aria-busy="true"]`)).toHaveCount(0);
  const results = await page.evaluate((sel) => {
    const style = getComputedStyle(document.documentElement);
    const tones = ['--accent', '--ok', '--info'].map((token) => {
      const hex = style.getPropertyValue(token).trim();
      return [1, 3, 5].map((i) => Number.parseInt(hex.slice(i, i + 2), 16));
    });
    return [...document.querySelectorAll<HTMLCanvasElement>(`${sel} canvas`)].map((canvas) => {
      const ctx = canvas.getContext('2d');
      if (!ctx) throw new Error('missing 2d canvas context');
      const { data } = ctx.getImageData(0, 0, canvas.width, canvas.height);
      let series = 0;
      for (let i = 0; i < data.length; i += 4) {
        const near = (rgb: number[]) => rgb.every((c, j) => Math.abs((data[i + j] ?? 0) - c) < 12);
        if ((data[i + 3] ?? 0) > 200 && tones.some(near)) series++;
      }
      return { width: canvas.width, height: canvas.height, series };
    });
  }, CHART);
  for (const [i, r] of results.entries()) {
    expect(r.width > 0 && r.height > 0, `chart ${i} canvas has a size`).toBe(true);
    expect(r.series, `chart ${i} draws a series`).toBeGreaterThan(20);
  }
}

/** Phones show one history chart at a time: every one in the list draws; ends on the first. */
async function checkHistoryCharts(page: Page, width: number) {
  if (width >= 768) return checkCanvases(page, 4);
  const picker = page.getByRole('combobox', { name: 'Chart', exact: true });
  const names = ['Traffic · USB tethering', 'Clients', 'Uptime', 'Traffic · WiFi uplink (wwan)'];
  for (const name of names) {
    await picker.click();
    await expect(page.getByRole('option')).toHaveCount(names.length);
    await page.getByRole('option', { name }).click();
    await expect(page.locator(CHART)).toHaveAttribute('aria-label', name);
    await checkCanvases(page, 1);
  }
}

async function hoverChart(page: Page, n: number, fraction: number, expected: string) {
  const over = page.locator(CHART).nth(n).locator('.u-over');
  await over.scrollIntoViewIfNeeded();
  const box = await over.boundingBox();
  if (!box) throw new Error('chart plot overlay has no bounding box');
  await page.mouse.move(box.x + box.width * fraction, box.y + box.height / 2);
  await expectReadout(page, n, exactly(expected), 'hover');
  await page.mouse.move(1, 1);
  await expectReadout(page, n, /^Down Up$/, 'hover leave');
}

async function cursorAt(page: Page, n: number, fraction: number, what: string) {
  const { x, width, off } = await page.evaluate(
    ({ sel, idx }) => {
      const chart = document.querySelectorAll(sel)[idx];
      const cursor = chart?.querySelector<HTMLElement>('.u-cursor-x');
      const over = chart?.querySelector<HTMLElement>('.u-over');
      if (!cursor || !over) throw new Error('missing chart cursor or overlay');
      const xVal = Number(/^translate\(([^p]+)px/.exec(cursor.style.transform)?.[1]);
      return {
        x: xVal,
        width: over.clientWidth,
        off: cursor.classList.contains('u-off'),
      };
    },
    { sel: CHART, idx: n },
  );
  expect(off, `${what}: crosshair visible`).toBe(false);
  expect(Math.abs(x - fraction * width), `${what}: crosshair position`).toBeLessThanOrEqual(1);
}

async function keyboardChart(
  page: Page,
  n: number,
  labels: string[],
  place: (i: number) => number,
  expected: { home: string; end: string; gap?: { steps: number; readout: string } },
) {
  await page.locator(CHART).nth(n).focus();
  await expectReadout(page, n, exactly(expected.end), 'focus');
  await page.keyboard.press('ArrowLeft');
  const prevLabel = labels.at(-2) ?? '';
  const secondLabel = labels[1] ?? '';
  await expectReadout(page, n, new RegExp(`^${literal(prevLabel)} Down: `), 'ArrowLeft');
  await page.keyboard.press('Home');
  await expectReadout(page, n, exactly(expected.home), 'Home');
  await cursorAt(page, n, place(0), 'Home');
  await page.keyboard.press('ArrowRight');
  await expectReadout(page, n, new RegExp(`^${literal(secondLabel)} Down: `), 'ArrowRight');
  await cursorAt(page, n, place(1), 'ArrowRight');
  if (expected.gap) {
    await page.keyboard.press('Home');
    for (let i = 0; i < expected.gap.steps; i++) await page.keyboard.press('ArrowRight');
    await expectReadout(page, n, exactly(expected.gap.readout), 'missing point');
  }
  await page.keyboard.press('End');
  await expectReadout(page, n, exactly(expected.end), 'End');
  await cursorAt(page, n, place(labels.length - 1), 'End');
  await page.keyboard.press('Escape');
  await expectReadout(page, n, /^Down Up$/, 'Escape');
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
}

async function themeRepaint(page: Page, scheme: Scheme, home: string, homePlace: number) {
  const other: Scheme = scheme === 'light' ? 'dark' : 'light';
  const getPixels = () =>
    page.evaluate((sel) => {
      const canvas = document.querySelector<HTMLCanvasElement>(`${sel} canvas`);
      if (!canvas) throw new Error('missing chart canvas');
      return canvas.toDataURL();
    }, CHART);
  await page.locator(CHART).first().focus();
  await page.keyboard.press('Home');
  await expectReadout(page, 0, exactly(home), 'Home before theme switch');
  const before = await getPixels();
  await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), other);
  await expect.poll(getPixels, { message: `repaint in ${other}` }).not.toBe(before);
  await expectReadout(page, 0, exactly(home), 'selection kept across theme switch');
  await cursorAt(page, 0, homePlace, 'after theme switch');
  await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), scheme);
  await expect.poll(getPixels, { message: `repaint back in ${scheme}` }).toBe(before);
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
}

test('routes without charts do not load uPlot; dashboard loads uPlot lazily', async ({ page }) => {
  const problems = await watchProblems(page);
  await stubChartApis(page);
  const chunkSuffix = `/${uPlotChunk()}`;
  const isLoaded = () =>
    page.evaluate(
      (suffix) =>
        performance.getEntriesByType('resource').some((entry) => entry.name.endsWith(suffix)),
      chunkSuffix,
    );

  await openRoute(page, '/wifi', { width: 1280, height: 800, scheme: 'light' });
  expect(await isLoaded(), 'WiFi does not load uPlot').toBe(false);

  await openRoute(page, '/', { width: 1280, height: 800, scheme: 'light' });
  await expect.poll(isLoaded, { message: 'Dashboard loads uPlot' }).toBe(true);
  expect(problems).toEqual([]);
});

for (const vp of VIEWPORTS) {
  for (const scheme of SCHEMES) {
    test(`charts render, respond to hover/keyboard/theme without overflow or CSP errors (${vp.width}px ${scheme})`, async ({
      page,
    }) => {
      const problems = await watchProblems(page);
      await stubChartApis(page);

      // Dashboard history charts
      await openRoute(page, '/', { ...vp, scheme });
      const points = historyBody(24).points;
      const day = points.map((p) => bucketTime.format(p.at * 1000));
      const lastPoint = points.at(-1);
      if (!lastPoint) throw new Error('expected history points');
      const end = lastPoint.at;
      const place = (i: number) => ((points[i]?.at ?? 0) - (end - 86400)) / 86400;

      await checkHistoryCharts(page, vp.width);
      await hoverChart(page, 0, place(10), `${day[10]} ${WWAN_TENTH}`);
      await keyboardChart(page, 0, day, place, {
        home: `${day[0]} ${WWAN_FIRST}`,
        end: `${day.at(-1)} ${NO_VALUES}`,
      });
      await themeRepaint(page, scheme, `${day[0]} ${WWAN_FIRST}`, place(0));
      await expectNoHorizontalOverflow(page);

      await page.getByRole('radio', { name: '7 days' }).click();
      await expect(page.getByRole('radio', { name: '7 days' })).toHaveAttribute(
        'aria-checked',
        'true',
      );
      await expect(page.locator('[aria-busy="true"]')).toHaveCount(0);
      const weekPoints = historyBody(168).points;
      const week = weekPoints.map((p) => bucketTime.format(p.at * 1000));
      const weekPlace = (i: number) => ((weekPoints[i]?.at ?? 0) - (end - 7 * 86400)) / (7 * 86400);
      await checkHistoryCharts(page, vp.width);
      await keyboardChart(page, 0, week, weekPlace, {
        home: `${week[0]} ${WWAN_FIRST}`,
        end: `${week.at(-1)} ${NO_VALUES}`,
      });
      await expectNoHorizontalOverflow(page);

      // Daily traffic on the Data usage page
      await openRoute(page, '/internet/usage', { ...vp, scheme });
      const days = usageBody().days;
      const firstDay = days[0];
      const lastDay = days.at(-1);
      if (!firstDay || !lastDay) throw new Error('expected usage days');
      const startMs = Date.parse(`${firstDay.date}T00:00:00Z`);
      const endMs = Date.parse(`${lastDay.date}T00:00:00Z`);
      const labels: string[] = [];
      for (let at = startMs; at <= endMs; at += 86400_000) labels.push(utcDay.format(at));

      await checkCanvases(page, 2);
      const dayPlace = (i: number) => (i * 86400_000) / (endMs - startMs);
      await hoverChart(page, 0, dayPlace(2), 'Nov 7, 2026 Down: 1018.1 MB Up: 114.4 MB');
      await keyboardChart(page, 0, labels, dayPlace, {
        home: 'Nov 5, 2026 Down: 25.2 MB Up: 38.1 MB',
        end: 'Nov 18, 2026 Down: 153.0 MB Up: 76.3 MB',
        gap: { steps: 5, readout: `Nov 10, 2026 ${NO_VALUES}` },
      });
      await themeRepaint(page, scheme, 'Nov 5, 2026 Down: 25.2 MB Up: 38.1 MB', dayPlace(0));
      await expectNoHorizontalOverflow(page);

      await page.waitForTimeout(200);
      expect(problems, 'no CSP violations or script exceptions').toEqual([]);
    });
  }
}
