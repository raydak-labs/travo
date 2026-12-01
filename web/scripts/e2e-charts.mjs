// Headless Chrome check of the history and daily usage charts (ADR 0038) on the built UI served
// by the mock daemon, at 390 px and 1280 px in light and dark: every chart paints its series,
// hover and keyboard focus update the aria-live readout with the exact time and values, a theme
// switch repaints the canvas, nothing overflows, and no CSP violation or script exception
// occurs. Routes without charts must not load the uPlot chunk. History and usage responses
// are stubbed in the page (chart-stubs.mjs).
// Run: pnpm -C web build && scripts/with-daemon-ui.sh -- node web/scripts/e2e-charts.mjs
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { launchChrome } from './cdp.mjs';
import { chartStubScript, historyBody, usageBody } from './chart-stubs.mjs';
import { watch } from './e2e-csp.mjs';

const DEBUG_PORT = Number(process.env.CDP_PORT ?? 9333);
const BASE_URL = `http://127.0.0.1:${process.env.DAEMON_PORT ?? 18081}`;
const MOCK_PASSWORD = 'mock-password';
const VIEWPORTS = [
  { width: 390, height: 844, mobile: true },
  { width: 1280, height: 800, mobile: false },
];
const SCHEMES = ['light', 'dark'];
const CHART = '[aria-roledescription="chart"]';

// Same formats as src/lib/chart.ts formatReadoutTime; Chrome and Node share the machine's zone.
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

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let chrome;

async function wait(expression, what = expression) {
  for (let i = 0; i < 100; i++) {
    if (await chrome.evaluate(expression)) return;
    await sleep(100);
  }
  throw new Error(`UI did not reach: ${what}`);
}

async function key(name) {
  const windowsVirtualKeyCode = { ArrowLeft: 37, ArrowRight: 39, Home: 36, End: 35, Escape: 27 }[
    name
  ];
  for (const type of ['keyDown', 'keyUp']) {
    await chrome.send('Input.dispatchKeyEvent', {
      type,
      key: name,
      code: name,
      windowsVirtualKeyCode,
    });
  }
}

/** Text of the aria-live readout above chart n (0-based, document order). */
function readout(n) {
  return chrome.evaluate(
    `document.querySelectorAll('${CHART}')[${n}].parentElement.querySelector('[aria-live="polite"]').textContent.replace(/\\s+/g, ' ').trim()`,
  );
}

async function expectReadout(n, pattern, what) {
  const deadline = Date.now() + 3000;
  let text = '';
  while (Date.now() < deadline) {
    text = await readout(n);
    if (pattern.test(text)) return text;
    await sleep(50);
  }
  assert.fail(`${what}: readout "${text}" does not match ${pattern}`);
}

const literal = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/**
 * Every chart is mounted, sized, and its canvas holds pixels of a series colour (the line is
 * drawn, not only axes and grid).
 */
async function checkCanvases(count) {
  await wait(
    `document.querySelectorAll('${CHART} canvas').length === ${count} && !document.querySelector('${CHART}[aria-busy="true"]')`,
    `${count} mounted charts`,
  );
  const results = await chrome.evaluate(`(() => {
    const style = getComputedStyle(document.documentElement);
    const tones = ['--accent', '--ok', '--info'].map((token) => {
      const hex = style.getPropertyValue(token).trim();
      return [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
    });
    return [...document.querySelectorAll('${CHART} canvas')].map((canvas) => {
      const { data } = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height);
      let series = 0;
      for (let i = 0; i < data.length; i += 4) {
        const near = (rgb) => rgb.every((c, j) => Math.abs(data[i + j] - c) < 12);
        if (data[i + 3] > 200 && tones.some(near)) series++;
      }
      return { width: canvas.width, height: canvas.height, series };
    });
  })()`);
  for (const [i, r] of results.entries()) {
    assert.ok(r.width > 0 && r.height > 0, `chart ${i} canvas has a size`);
    assert.ok(r.series > 20, `chart ${i} draws a series (${r.series} pixels)`);
  }
}

async function noOverflow() {
  assert.ok(
    await chrome.evaluate(
      `document.documentElement.scrollWidth <= innerWidth && [...document.querySelectorAll('main')].every((e) => e.scrollWidth <= e.clientWidth + 1)`,
    ),
    'no horizontal overflow',
  );
}

/**
 * Hovering the plot at a point's time shows exactly that point's time and both values;
 * leaving it restores the legend. `fraction` is the point's position in the x range.
 */
async function hover(n, fraction, expected) {
  const point = await chrome.evaluate(`(() => {
    const over = document.querySelectorAll('${CHART}')[${n}].querySelector('.u-over');
    over.scrollIntoView({ block: 'center' });
    const r = over.getBoundingClientRect();
    return { x: r.x + r.width * ${fraction}, y: r.y + r.height / 2 };
  })()`);
  await chrome.send('Input.dispatchMouseEvent', { type: 'mouseMoved', ...point });
  await expectReadout(n, exactly(expected), 'hover');
  await chrome.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 1, y: 1 });
  await expectReadout(n, /^Down Up$/, 'hover leave');
}

const exactly = (text) => new RegExp(`^${literal(text)}$`);

/**
 * The crosshair of chart n is visible at `fraction` of the plot width (the selected point's
 * place in the x range), within a pixel of rounding.
 */
async function cursorAt(n, fraction, what) {
  const { x, width, off } = await chrome.evaluate(`(() => {
    const chart = document.querySelectorAll('${CHART}')[${n}];
    const cursor = chart.querySelector('.u-cursor-x');
    const x = Number(/^translate\\(([^p]+)px/.exec(cursor.style.transform)?.[1]);
    return { x, width: chart.querySelector('.u-over').clientWidth, off: cursor.classList.contains('u-off') };
  })()`);
  assert.ok(!off, `${what}: crosshair visible`);
  assert.ok(
    Math.abs(x - fraction * width) <= 1,
    `${what}: crosshair at ${x}, want ${fraction * width}`,
  );
}

/**
 * Focus jumps to the newest point; arrows, Home and End step through the data and move the
 * crosshair; Escape returns to the legend. `home` and `end` are the exact readouts of the
 * first and newest point; `gap` optionally names a missing point (steps from Home, readout).
 */
async function keyboard(n, labels, place, { home, end, gap }) {
  await chrome.evaluate(`document.querySelectorAll('${CHART}')[${n}].focus()`);
  await expectReadout(n, exactly(end), 'focus');
  await key('ArrowLeft');
  await expectReadout(n, new RegExp(`^${literal(labels.at(-2))} Down: `), 'ArrowLeft');
  await key('Home');
  await expectReadout(n, exactly(home), 'Home');
  await cursorAt(n, place(0), 'Home');
  await key('ArrowRight');
  await expectReadout(n, new RegExp(`^${literal(labels[1])} Down: `), 'ArrowRight');
  await cursorAt(n, place(1), 'ArrowRight');
  if (gap) {
    await key('Home');
    for (let i = 0; i < gap.steps; i++) await key('ArrowRight');
    await expectReadout(n, exactly(gap.readout), 'missing point');
  }
  await key('End');
  await expectReadout(n, exactly(end), 'End');
  await cursorAt(n, place(labels.length - 1), 'End');
  await key('Escape');
  await expectReadout(n, /^Down Up$/, 'Escape');
  await chrome.evaluate('document.activeElement.blur()');
}

/**
 * Switching data-theme (as the theme toggle does) repaints the first chart in the other
 * palette and keeps a keyboard selection, crosshair included, across the rebuild.
 */
async function themeRepaint(scheme, home, homePlace) {
  const other = scheme === 'light' ? 'dark' : 'light';
  const pixels = `document.querySelector('${CHART} canvas').toDataURL()`;
  await chrome.evaluate(`document.querySelector('${CHART}').focus()`);
  await key('Home');
  await expectReadout(0, exactly(home), 'Home before theme switch');
  const before = await chrome.evaluate(pixels);
  await chrome.evaluate(`document.documentElement.setAttribute('data-theme', '${other}')`);
  await wait(`${pixels} !== ${JSON.stringify(before)}`, `repaint in ${other}`);
  await expectReadout(0, exactly(home), 'selection kept across the theme switch');
  await cursorAt(0, homePlace, 'after the theme switch');
  await chrome.evaluate(`document.documentElement.setAttribute('data-theme', '${scheme}')`);
  await wait(`${pixels} === ${JSON.stringify(before)}`, `repaint back in ${scheme}`);
  await chrome.evaluate('document.activeElement.blur()');
}

async function signIn() {
  await chrome.open(`${BASE_URL}/#/login`, { width: 1280, height: 800 });
  await chrome.evaluate(`(() => {
    const el = document.getElementById('login-password');
    el.value = ${JSON.stringify(MOCK_PASSWORD)};
    el.dispatchEvent(new Event('input', { bubbles: true }));
    document.querySelector('form').requestSubmit();
  })()`);
  await wait(`location.hash === '#/'`, 'signed in');
}

// Expected readouts, from the stub data and the UI's formatters: the first stubbed wwan bucket
// moves 40e6 bytes down and 6e6 up in 600 s, bucket 10 about twice that; the newest buckets
// are on usbtether, so wwan has no value there.
const WWAN_FIRST = 'Down: 0.5 Mbit/s Up: 80 kbit/s';
const WWAN_TENTH = 'Down: 1.1 Mbit/s Up: 0.2 Mbit/s';
const NO_VALUES = 'Down: — Up: —';

async function dashboard(vp, scheme) {
  await chrome.open(`${BASE_URL}/#/`, { ...vp, scheme });
  const points = historyBody(24).points;
  const day = points.map((p) => bucketTime.format(p.at * 1000));
  // The card draws the 24 h before the newest bucket.
  const end = points.at(-1).at;
  const place = (i) => (points[i].at - (end - 86400)) / 86400;
  // wwan and usbtether traffic, clients, uptime
  await checkCanvases(4);
  await hover(0, place(10), `${day[10]} ${WWAN_TENTH}`);
  await keyboard(0, day, place, {
    home: `${day[0]} ${WWAN_FIRST}`,
    end: `${day.at(-1)} ${NO_VALUES}`,
  });
  await themeRepaint(scheme, `${day[0]} ${WWAN_FIRST}`, place(0));
  await noOverflow();

  await chrome.evaluate(
    `[...document.querySelectorAll('button')].find((b) => b.textContent.trim() === '7 days').click()`,
  );
  await wait(
    `[...document.querySelectorAll('[role="radio"][aria-checked="true"]')].some((b) => b.textContent.trim() === '7 days')`,
    '7 days selected',
  );
  await wait(`!document.querySelector('[aria-busy="true"]')`, '7 day history loaded');
  const weekPoints = historyBody(168).points;
  const week = weekPoints.map((p) => bucketTime.format(p.at * 1000));
  const weekPlace = (i) => (weekPoints[i].at - (end - 7 * 86400)) / (7 * 86400);
  await checkCanvases(4);
  await keyboard(0, week, weekPlace, {
    home: `${week[0]} ${WWAN_FIRST}`,
    end: `${week.at(-1)} ${NO_VALUES}`,
  });
  await noOverflow();
}

async function internet(vp, scheme) {
  await chrome.open(`${BASE_URL}/#/internet`, { ...vp, scheme });
  // Nov 5 to Nov 18; Nov 10 has no record (index 5).
  const days = usageBody().days;
  const start = Date.parse(`${days[0].date}T00:00:00Z`);
  const end = Date.parse(`${days.at(-1).date}T00:00:00Z`);
  const labels = [];
  for (let at = start; at <= end; at += 86400_000) labels.push(utcDay.format(at));
  // wwan and usbtether daily traffic
  await checkCanvases(2);
  const place = (i) => (i * 86400_000) / (end - start);
  await hover(0, place(2), 'Nov 7, 2026 Down: 1018.1 MB Up: 114.4 MB');
  await keyboard(0, labels, place, {
    home: 'Nov 5, 2026 Down: 25.2 MB Up: 38.1 MB',
    end: 'Nov 18, 2026 Down: 153.0 MB Up: 76.3 MB',
    gap: { steps: 5, readout: `Nov 10, 2026 ${NO_VALUES}` },
  });
  await themeRepaint(scheme, 'Nov 5, 2026 Down: 25.2 MB Up: 38.1 MB', place(0));
  await noOverflow();
}

/** The built uPlot chunk; SvelteKit names chunks by hash only, so ask the build manifest. */
function uPlotChunk() {
  const manifest = JSON.parse(
    readFileSync(
      new URL('../.svelte-kit/output/client/.vite/manifest.json', import.meta.url),
      'utf8',
    ),
  );
  const entry = Object.entries(manifest).find(([source]) =>
    /\/uplot\/dist\/uPlot\.esm\.js$/.test(source),
  );
  assert.ok(entry, 'uPlot chunk in the build manifest');
  return entry[1].file;
}

/** A route without charts never requests the uPlot chunk; a route with charts does. */
async function lazyChunk() {
  const loaded = `performance.getEntriesByType('resource').some((e) => e.name.endsWith(${JSON.stringify(`/${uPlotChunk()}`)}))`;
  await chrome.open(`${BASE_URL}/#/wifi`, { width: 1280, height: 800 });
  assert.equal(await chrome.evaluate(loaded), false, 'WiFi does not load uPlot');
  await chrome.open(`${BASE_URL}/#/`, { width: 1280, height: 800 });
  await wait(loaded, 'Dashboard loads uPlot');
}

async function main() {
  const problems = [];
  chrome = await launchChrome();
  let ws;
  try {
    ws = await watch(problems, DEBUG_PORT);
    await chrome.send('Page.addScriptToEvaluateOnNewDocument', { source: chartStubScript() });
    await signIn();
    await lazyChunk();
    for (const vp of VIEWPORTS) {
      for (const scheme of SCHEMES) {
        await dashboard(vp, scheme);
        await internet(vp, scheme);
        console.log(`checked ${vp.width} px ${scheme}`);
      }
    }
    await sleep(300); // late console entries
    // A round trip proves Chrome outlived the wait above: if it died, this never settles.
    await chrome.evaluate('true');
  } finally {
    ws?.close();
    chrome.close();
  }
  assert.deepEqual(problems, [], 'no CSP violations or script exceptions');
  console.log(
    `charts ok: ${VIEWPORTS.length * SCHEMES.length} viewport and theme passes, no CSP violations or exceptions`,
  );
}

// cdp.mjs never settles a call when Chrome dies, so Node can run out of work mid-check and exit
// 0 without an error: only a main() that reached its end passes. A call Chrome never answers
// while it lives would hang instead, so the whole check also has a deadline.
const DEADLINE_MS = 2 * 60_000; // a run takes about 5 s
let outcome = 'unfinished';
const deadline = setTimeout(() => {
  outcome = 'timed out';
  console.error(`charts check did not finish within ${DEADLINE_MS / 1000} s`);
  chrome?.close();
  process.exit(1);
}, DEADLINE_MS);
deadline.unref();
main().then(
  () => {
    outcome = 'passed';
  },
  (err) => {
    outcome = 'failed';
    console.error(err.message);
  },
);
process.on('exit', () => {
  if (outcome === 'passed') return;
  if (outcome === 'unfinished')
    console.error('charts check stopped before its last check (did Chrome exit?)');
  process.exitCode = 1;
});
