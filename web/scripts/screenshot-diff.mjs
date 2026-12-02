// Compares two screenshot directories (docs/testing.md "Screenshots").
// Without --marks: a local triage view for the author, never published: every changed shot as a
// full-page "Before | After" with the changed regions boxed, and index.md listing what changed.
// With --marks: the PR images. For each mark, the union of its elements is cropped from the
// before and after shot and written side by side; index.md lists each image with its caption.
// The pixel work runs in Playwright Chromium (canvas).
// Usage: node web/scripts/screenshot-diff.mjs --base DIR --head DIR --out DIR [--match REGEX] [--marks FILE]
import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { chromium } from '@playwright/test';
import { readMarks, rectsPath, shotKey } from './screenshot-marks.mjs';

/** Parses `--key value` pairs; unknown keys are an error so a typo never compares everything. */
export function parseArgs(argv) {
  const out = { match: '.*' };
  for (let i = 0; i < argv.length; i += 2) {
    const key = argv[i]?.replace(/^--/, '');
    if (!['base', 'head', 'out', 'match', 'marks'].includes(key ?? ''))
      throw new Error(`unknown flag ${argv[i]}`);
    const value = argv[i + 1];
    if (!value || value.startsWith('--')) throw new Error(`--${key} needs a value`);
    out[key] = value;
  }
  for (const k of ['base', 'head', 'out']) if (!out[k]) throw new Error(`--${k} is required`);
  return out;
}

/** Splits the two listings into changed candidates (in both), new and removed names. */
export function pairUp(baseNames, headNames, match) {
  const re = new RegExp(match);
  const base = new Set(baseNames.filter((n) => n.endsWith('.png') && re.test(n)));
  const head = headNames.filter((n) => n.endsWith('.png') && re.test(n)).sort();
  return {
    both: head.filter((n) => base.has(n)),
    added: head.filter((n) => !base.has(n)),
    removed: [...base].filter((n) => !head.includes(n)).sort(),
  };
}

/**
 * Merges changed grid blocks into boxes: blocks closer than `gap` blocks join one box. Pure, so
 * the grouping is unit-tested; the browser only reports which blocks changed.
 */
export function boxes(blocks, gap = 3) {
  const out = [];
  for (const [x, y] of blocks) {
    const hit = out.find(
      (b) => x >= b.x0 - gap && x <= b.x1 + gap && y >= b.y0 - gap && y <= b.y1 + gap,
    );
    if (hit) {
      hit.x0 = Math.min(hit.x0, x);
      hit.y0 = Math.min(hit.y0, y);
      hit.x1 = Math.max(hit.x1, x);
      hit.y1 = Math.max(hit.y1, y);
    } else out.push({ x0: x, y0: y, x1: x, y1: y });
  }
  // A merge can make two boxes overlap: repeat until stable.
  for (let merged = true; merged; ) {
    merged = false;
    for (let i = 0; i < out.length && !merged; i++) {
      for (let j = i + 1; j < out.length && !merged; j++) {
        const a = out[i];
        const b = out[j];
        if (a.x0 - gap <= b.x1 && b.x0 - gap <= a.x1 && a.y0 - gap <= b.y1 && b.y0 - gap <= a.y1) {
          out[i] = {
            x0: Math.min(a.x0, b.x0),
            y0: Math.min(a.y0, b.y0),
            x1: Math.max(a.x1, b.x1),
            y1: Math.max(a.y1, b.y1),
          };
          out.splice(j, 1);
          merged = true;
        }
      }
    }
  }
  return out;
}

const CROP_PAD = 24;

/**
 * The region to crop for one mark: the union of its element rects in both shots, padded and
 * clipped to the image, so before and after show the same area. Null when neither shot shows it.
 */
export function cropRect(baseRects, headRects, size, pad = CROP_PAD) {
  const rects = [...baseRects, ...headRects];
  if (rects.length === 0) return null;
  const x0 = Math.max(0, Math.min(...rects.map((r) => r.x)) - pad);
  const y0 = Math.max(0, Math.min(...rects.map((r) => r.y)) - pad);
  const x1 = Math.min(size.w, Math.max(...rects.map((r) => r.x + r.w)) + pad);
  const y1 = Math.min(size.h, Math.max(...rects.map((r) => r.y + r.h)) + pad);
  return x1 > x0 && y1 > y0 ? { x: x0, y: y0, w: x1 - x0, h: y1 - y0 } : null;
}

/** `vpn-1280-light.png`, mark 0 -> `vpn-1280-light--1.png`. */
export function cropName(shot, index) {
  return shot.replace(/\.png$/, `--${index + 1}.png`);
}

/** Triage index: what changed, for the author to pick the marks from. Not published. */
export function triageLines({ changed, added, removed, unchanged }) {
  return [
    '# Screenshot triage (local, not for the PR)',
    '',
    `Changed: ${changed.length}, new: ${added.length}, removed: ${removed.length}, unchanged: ${unchanged}.`,
    '',
    ...changed.map((n) => `- changed: ${n}`),
    ...added.map((n) => `- new: ${n}`),
    ...removed.map((n) => `- removed: ${n}`),
    '',
  ];
}

/** PR index: one line per cropped image with its caption, in marks order; publish reads it. */
export function prLines(images) {
  return ['# Screenshots', '', ...images.map((i) => `- ${i.file}: ${i.caption}`), ''];
}

/** Marks that show nothing: a key no shot has, or a mark whose elements are in neither shot. */
export function markWarnings(marks, shotNames, missing) {
  const keys = new Set(shotNames.map(shotKey));
  return [
    ...Object.keys(marks)
      .filter((key) => !keys.has(key))
      .map((key) => `marks key "${key}" matches no screenshot`),
    ...missing.map((m) => `${m}: no marked element is visible in either shot`),
  ];
}

const BLOCK = 8;

async function findChangedBlocks(page, a, b) {
  return page.evaluate(
    async ({ aSrc, bSrc, block }) => {
      const load = (src) =>
        new Promise((ok, fail) => {
          const i = new Image();
          i.onload = () => ok(i);
          i.onerror = fail;
          i.src = src;
        });
      const [ia, ib] = await Promise.all([load(aSrc), load(bSrc)]);
      const w = Math.max(ia.width, ib.width);
      const h = Math.max(ia.height, ib.height);
      const px = (img) => {
        const c = new OffscreenCanvas(w, h);
        const g = c.getContext('2d');
        g.drawImage(img, 0, 0);
        return g.getImageData(0, 0, w, h).data;
      };
      const da = px(ia);
      const db = px(ib);
      const changed = [];
      for (let by = 0; by < Math.ceil(h / block); by++) {
        for (let bx = 0; bx < Math.ceil(w / block); bx++) {
          let hit = false;
          for (let y = by * block; y < Math.min(h, (by + 1) * block) && !hit; y++) {
            for (let x = bx * block; x < Math.min(w, (bx + 1) * block); x++) {
              const i = (y * w + x) * 4;
              if (
                Math.abs(da[i] - db[i]) +
                  Math.abs(da[i + 1] - db[i + 1]) +
                  Math.abs(da[i + 2] - db[i + 2]) >
                48
              ) {
                hit = true;
                break;
              }
            }
          }
          if (hit) changed.push([bx, by]);
        }
      }
      return { w, h, blocks: changed };
    },
    { aSrc: a, bSrc: b, block: BLOCK },
  );
}

async function composeTriage(page, a, b, w, h, rects) {
  return page.evaluate(
    async ({ aSrc, bSrc, width, height, boxRects }) => {
      const load = (src) =>
        new Promise((ok) => {
          const i = new Image();
          i.onload = () => ok(i);
          i.src = src;
        });
      const imgs = await Promise.all([aSrc, bSrc].map(load));
      const s = 0.5;
      const head = 56;
      const pad = 24;
      const cw = width * s;
      const ch = height * s;
      const c = document.createElement('canvas');
      c.width = 2 * cw + 3 * pad;
      c.height = ch + head + pad;
      const g = c.getContext('2d');
      g.fillStyle = '#ffffff';
      g.fillRect(0, 0, c.width, c.height);
      imgs.forEach((img, k) => {
        const x = pad + k * (cw + pad);
        g.fillStyle = '#111827';
        g.font = '600 28px system-ui, sans-serif';
        g.fillText(['Before', 'After'][k], x, 38);
        g.drawImage(img, x, head, img.width * s, img.height * s);
        g.strokeStyle = '#d1d5db';
        g.lineWidth = 1;
        g.strokeRect(x - 0.5, head - 0.5, cw + 1, ch + 1);
        g.strokeStyle = '#ef4444';
        g.lineWidth = 4;
        for (const r of boxRects) {
          g.strokeRect(x + r.x * s - 4, head + r.y * s - 4, r.w * s + 8, r.h * s + 8);
        }
      });
      return c.toDataURL('image/png').split(',')[1];
    },
    { aSrc: a, bSrc: b, width: w, height: h, boxRects: rects },
  );
}

async function composeCrop(page, a, b, crop) {
  return page.evaluate(
    async ({ aSrc, bSrc, r }) => {
      const load = (src) =>
        src
          ? new Promise((ok) => {
              const i = new Image();
              i.onload = () => ok(i);
              i.src = src;
            })
          : null;
      const imgs = await Promise.all([aSrc, bSrc].map(load));
      const s = Math.min(1, 1200 / r.w);
      const head = 56;
      const pad = 24;
      const cw = r.w * s;
      const ch = r.h * s;
      const c = document.createElement('canvas');
      c.width = 2 * cw + 3 * pad;
      c.height = ch + head + pad;
      const g = c.getContext('2d');
      g.fillStyle = '#ffffff';
      g.fillRect(0, 0, c.width, c.height);
      imgs.forEach((img, k) => {
        const x = pad + k * (cw + pad);
        g.fillStyle = '#111827';
        g.font = '600 28px system-ui, sans-serif';
        g.fillText(img ? ['Before', 'After'][k] : 'New', x, 38);
        if (img) g.drawImage(img, r.x, r.y, r.w, r.h, x, head, cw, ch);
        g.strokeStyle = '#d1d5db';
        g.lineWidth = 1;
        g.strokeRect(x - 0.5, head - 0.5, cw + 1, ch + 1);
      });
      return c.toDataURL('image/png').split(',')[1];
    },
    { aSrc: a, bSrc: b, r: crop },
  );
}

const dataUrl = (path) => `data:image/png;base64,${readFileSync(path).toString('base64')}`;
const markedRects = (dir, name) => {
  const path = rectsPath(join(dir, name));
  return existsSync(path) ? JSON.parse(readFileSync(path, 'utf8')) : [];
};
const pixelBoxes = (changed) =>
  boxes(changed).map((r) => ({
    x: r.x0 * BLOCK,
    y: r.y0 * BLOCK,
    w: (r.x1 - r.x0 + 1) * BLOCK,
    h: (r.y1 - r.y0 + 1) * BLOCK,
  }));

async function triage(page, args) {
  const { both, added, removed } = pairUp(
    readdirSync(args.base),
    readdirSync(args.head),
    args.match,
  );
  const changed = [];
  for (const name of both) {
    const a = dataUrl(join(args.base, name));
    const b = dataUrl(join(args.head, name));
    const { w, h, blocks } = await findChangedBlocks(page, a, b);
    if (blocks.length === 0) continue;
    const png = await composeTriage(page, a, b, w, h, pixelBoxes(blocks));
    writeFileSync(join(args.out, name), Buffer.from(png, 'base64'));
    changed.push(name);
  }
  return triageLines({ changed, added, removed, unchanged: both.length - changed.length });
}

/** Width and height from a PNG's IHDR chunk. */
export function pngSize(path) {
  const header = readFileSync(path).subarray(16, 24);
  return { w: header.readUInt32BE(0), h: header.readUInt32BE(4) };
}

async function crops(page, args, marks) {
  const headNames = readdirSync(args.head).filter(
    (n) => n.endsWith('.png') && new RegExp(args.match).test(n) && Object.hasOwn(marks, shotKey(n)),
  );
  const images = [];
  const missing = [];
  for (const key of Object.keys(marks)) {
    for (const name of headNames.filter((n) => shotKey(n) === key).sort()) {
      const basePath = join(args.base, name);
      const a = existsSync(basePath) ? dataUrl(basePath) : null;
      const b = dataUrl(join(args.head, name));
      const { w, h } = pngSize(join(args.head, name));
      const baseRects = a ? markedRects(args.base, name) : [];
      const headRects = markedRects(args.head, name);
      for (const [i, entry] of marks[key].entries()) {
        const crop = cropRect(baseRects[i] ?? [], headRects[i] ?? [], { w, h });
        if (!crop) {
          missing.push(`${name} mark ${i + 1}`);
          continue;
        }
        const file = cropName(name, i);
        const png = await composeCrop(page, a, b, crop);
        writeFileSync(join(args.out, file), Buffer.from(png, 'base64'));
        images.push({ file, caption: entry.caption });
      }
    }
  }
  for (const warning of markWarnings(marks, readdirSync(args.head), missing))
    console.warn(`warning: ${warning}`);
  return prLines(images);
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  const marks = readMarks(args.marks);
  if (existsSync(args.out)) rmSync(args.out, { recursive: true });
  mkdirSync(args.out, { recursive: true });
  const browser = await chromium.launch();
  let lines;
  try {
    const page = await browser.newPage();
    await page.goto('about:blank');
    lines = marks ? await crops(page, args, marks) : await triage(page, args);
  } finally {
    await browser.close();
  }
  writeFileSync(join(args.out, 'index.md'), lines.join('\n'));
  console.log(marks ? `${lines.length - 3} images for the PR` : lines[2]);
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  main().catch((err) => {
    console.error(err.message);
    process.exit(1);
  });
}
