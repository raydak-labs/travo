// Headless Chrome check of the history and daily usage charts (ADR 0038) on the built UI served
// by the mock daemon, at 390 px and 1280 px in light and dark: every chart paints its series,
// hover and keyboard focus update the aria-live readout with the exact time and values, a theme
// switch repaints the canvas, nothing overflows, and no CSP violation or script exception
// occurs. Routes without charts must not load the uPlot chunk. History and usage responses
// are stubbed in the page (chart-stubs.mjs).
// Run: pnpm -C web build && scripts/with-daemon-ui.sh -- node web/scripts/e2e-charts.mjs
import assert from 'node:assert/strict';
import { launchChrome } from './cdp.mjs';
import { chartStubScript, historyBody, usageBody } from './chart-stubs.mjs';
import { problemOf } from './e2e-csp.mjs';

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
 * Hovering the plot shows a point's time and both series (a value or the missing mark);
 * leaving it restores the legend.
 */
async function hover(n, timePattern) {
  const point = await chrome.evaluate(`(() => {
    const over = document.querySelectorAll('${CHART}')[${n}].querySelector('.u-over');
    over.scrollIntoView({ block: 'center' });
    const r = over.getBoundingClientRect();
    return { x: r.x + r.width * 0.4, y: r.y + r.height / 2 };
  })()`);
  await chrome.send('Input.dispatchMouseEvent', { type: 'mouseMoved', ...point });
  const value = '(?:—|\\S+ \\S+)';
  await expectReadout(n, new RegExp(`^${timePattern} Down: ${value} Up: ${value}$`), 'hover');
  await chrome.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 1, y: 1 });
  await expectReadout(n, /^Down Up$/, 'hover leave');
}

/**
 * Focus jumps to the newest point; arrows, Home and End step through the data and move the
 * crosshair; Escape returns to the legend.
 */
async function keyboard(n, labels) {
  const first = literal(labels[0]);
  const second = literal(labels[1]);
  const beforeLast = literal(labels.at(-2));
  const last = literal(labels.at(-1));
  await chrome.evaluate(`document.querySelectorAll('${CHART}')[${n}].focus()`);
  await expectReadout(n, new RegExp(`^${last} Down: `), 'focus');
  await key('ArrowLeft');
  await expectReadout(n, new RegExp(`^${beforeLast} Down: `), 'ArrowLeft');
  await key('Home');
  await expectReadout(n, new RegExp(`^${first} Down: `), 'Home');
  await key('ArrowRight');
  await expectReadout(n, new RegExp(`^${second} Down: `), 'ArrowRight');
  const cursor = await chrome.evaluate(
    `document.querySelectorAll('${CHART}')[${n}].querySelector('.u-cursor-x').style.transform`,
  );
  assert.match(cursor, /translate\((?!-10px)/, 'the crosshair follows the keyboard');
  await key('End');
  await expectReadout(n, new RegExp(`^${last} Down: `), 'End');
  await key('Escape');
  await expectReadout(n, /^Down Up$/, 'Escape');
  await chrome.evaluate('document.activeElement.blur()');
}

/** Switching data-theme (as the theme toggle does) repaints the first chart in the other palette. */
async function themeRepaint(scheme) {
  const other = scheme === 'light' ? 'dark' : 'light';
  const pixels = `document.querySelector('${CHART} canvas').toDataURL()`;
  const before = await chrome.evaluate(pixels);
  await chrome.evaluate(`document.documentElement.setAttribute('data-theme', '${other}')`);
  await wait(`${pixels} !== ${JSON.stringify(before)}`, `repaint in ${other}`);
  await chrome.evaluate(`document.documentElement.setAttribute('data-theme', '${scheme}')`);
  await wait(`${pixels} === ${JSON.stringify(before)}`, `repaint back in ${scheme}`);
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

async function dashboard(vp, scheme) {
  await chrome.open(`${BASE_URL}/#/`, { ...vp, scheme });
  const day = historyBody(24).points.map((p) => bucketTime.format(p.at * 1000));
  // wwan and usbtether traffic, clients, uptime
  await checkCanvases(4);
  await hover(0, '[A-Z][a-z]{2} \\d{1,2}, \\d{2}:\\d{2}');
  await keyboard(0, day);
  await themeRepaint(scheme);
  await noOverflow();

  await chrome.evaluate(
    `[...document.querySelectorAll('button')].find((b) => b.textContent.trim() === '7 days').click()`,
  );
  await wait(
    `[...document.querySelectorAll('button[aria-pressed="true"]')].some((b) => b.textContent.trim() === '7 days')`,
    '7 days selected',
  );
  const week = historyBody(168).points.map((p) => bucketTime.format(p.at * 1000));
  await wait(`!document.querySelector('[aria-busy="true"]')`, '7 day history loaded');
  await checkCanvases(4);
  await keyboard(0, week);
  await noOverflow();
}

async function internet(vp, scheme) {
  await chrome.open(`${BASE_URL}/#/internet`, { ...vp, scheme });
  const days = usageBody().days;
  const labels = [];
  for (
    let at = Date.parse(`${days[0].date}T00:00:00Z`);
    at <= Date.parse(`${days.at(-1).date}T00:00:00Z`);
    at += 86400_000
  ) {
    labels.push(utcDay.format(at));
  }
  // wwan and usbtether daily traffic
  await checkCanvases(2);
  await hover(0, '[A-Z][a-z]{2} \\d{1,2}, \\d{4}');
  await keyboard(0, labels);
  await themeRepaint(scheme);
  await noOverflow();
}

/** A route without charts never requests the uPlot chunk; a route with charts does. */
async function lazyChunk() {
  const loaded = `performance.getEntriesByType('resource').some((e) => /uPlot/.test(e.name))`;
  await chrome.open(`${BASE_URL}/#/wifi`, { width: 1280, height: 800 });
  assert.equal(await chrome.evaluate(loaded), false, 'WiFi does not load uPlot');
  await chrome.open(`${BASE_URL}/#/`, { width: 1280, height: 800 });
  await wait(loaded, 'Dashboard loads uPlot');
}

async function watch(problems) {
  const page = (await (await fetch(`http://127.0.0.1:${DEBUG_PORT}/json`)).json()).find(
    (t) => t.type === 'page',
  );
  const ws = new WebSocket(page.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => {
    ws.addEventListener('open', resolve, { once: true });
    ws.addEventListener('error', () => reject(new Error('CDP watcher failed to connect')), {
      once: true,
    });
  });
  ws.addEventListener('message', (ev) => {
    const p = problemOf(JSON.parse(ev.data));
    if (p) problems.push(p);
  });
  ws.send(JSON.stringify({ id: 1, method: 'Log.enable' }));
  ws.send(JSON.stringify({ id: 2, method: 'Runtime.enable' }));
  return ws;
}

async function main() {
  const problems = [];
  chrome = await launchChrome();
  let ws;
  try {
    ws = await watch(problems);
    await chrome.send('Page.addScriptToEvaluateOnNewDocument', { source: chartStubScript() });
    await signIn();
    await lazyChunk();
    for (const vp of VIEWPORTS) {
      for (const scheme of SCHEMES) {
        await dashboard(vp, scheme);
        await internet(vp, scheme);
        console.log(`charts ok at ${vp.width} px ${scheme}`);
      }
    }
    await sleep(300); // late console entries
  } finally {
    ws?.close();
    chrome.close();
  }
  assert.deepEqual(problems, [], 'no CSP violations or script exceptions');
  console.log('charts ok: no CSP violations or exceptions');
}

main().catch((err) => {
  console.error(err.message);
  process.exitCode = 1;
});
