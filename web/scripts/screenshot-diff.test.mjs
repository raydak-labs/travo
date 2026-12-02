import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import {
  boxes,
  cropName,
  cropRect,
  markWarnings,
  pairUp,
  parseArgs,
  pngSize,
  prLines,
  triageLines,
} from './screenshot-diff.mjs';
import { parseMarks, rectsPath, shotKey, toShotRects } from './screenshot-marks.mjs';

describe('screenshot diff', () => {
  it('needs base, head and out, and refuses unknown flags', () => {
    expect(parseArgs(['--base', 'a', '--head', 'b', '--out', 'c'])).toEqual({
      base: 'a',
      head: 'b',
      out: 'c',
      match: '.*',
    });
    expect(parseArgs(['--base', 'a', '--head', 'b', '--out', 'c', '--marks', 'm.json']).marks).toBe(
      'm.json',
    );
    expect(() => parseArgs(['--base', 'a'])).toThrow('--head is required');
    expect(() => parseArgs(['--bsae', 'a'])).toThrow('unknown flag');
    expect(() => parseArgs(['--base', 'a', '--head', 'b', '--out', 'c', '--marks'])).toThrow(
      '--marks needs a value',
    );
    expect(() => parseArgs(['--marks', '--base', 'a', '--head', 'b', '--out', 'c'])).toThrow(
      '--marks needs a value',
    );
  });

  it('pairs shots into compared, new and removed', () => {
    const r = pairUp(['a.png', 'gone.png', 'x.txt'], ['a.png', 'new.png'], '.*');
    expect(r).toEqual({ both: ['a.png'], added: ['new.png'], removed: ['gone.png'] });
    expect(
      pairUp(
        ['a-1280-light.png', 'a-390-light.png'],
        ['a-1280-light.png', 'a-390-light.png'],
        '-1280-',
      ).both,
    ).toEqual(['a-1280-light.png']);
  });

  it('merges nearby changed blocks into one box and keeps distant ones apart', () => {
    expect(
      boxes([
        [0, 0],
        [1, 0],
        [2, 1],
      ]),
    ).toEqual([{ x0: 0, y0: 0, x1: 2, y1: 1 }]);
    expect(
      boxes([
        [0, 0],
        [50, 50],
      ]),
    ).toHaveLength(2);
    // Two boxes that grow into each other end up as one.
    expect(
      boxes(
        [
          [0, 0],
          [6, 0],
          [3, 0],
        ],
        3,
      ),
    ).toEqual([{ x0: 0, y0: 0, x1: 6, y1: 0 }]);
  });

  it('keys a marks file by shot name without width and theme', () => {
    expect(shotKey('servicesadguard-390-light.png')).toBe('servicesadguard');
    expect(shotKey('/x/internet-connect-dialog-1280-dark.png')).toBe('internet-connect-dialog');
    expect(rectsPath('/x/dashboard-1280-light.png')).toBe('/x/dashboard-1280-light.marks.json');
  });

  it('accepts only shot -> captioned selector lists', () => {
    const entry = { caption: 'Empty state from the registry', selectors: ['[data-slot=empty]'] };
    expect(parseMarks(JSON.stringify({ clients: [entry] }))).toEqual({ clients: [entry] });
    expect(() => parseMarks('["main"]')).toThrow('must be an object');
    expect(() => parseMarks('{"clients": ["main"]}')).toThrow('needs a caption');
    expect(() => parseMarks('{"clients": []}')).toThrow('non-empty list');
    expect(() => parseMarks('{"clients": [{"caption": " ", "selectors": ["main"]}]}')).toThrow(
      'needs a caption',
    );
    expect(() => parseMarks('{"clients": [{"caption": "x", "selectors": []}]}')).toThrow(
      'list of CSS selectors',
    );
  });

  it('turns element rects into screenshot pixels clipped to the viewport', () => {
    const viewport = { width: 390, height: 844 };
    expect(
      toShotRects(
        [
          { x: 10, y: 20, width: 100, height: 30 },
          { x: 300, y: 830, width: 200, height: 40 },
          { x: 0, y: 900, width: 50, height: 50 },
          { x: 5, y: 5, width: 0, height: 10 },
        ],
        viewport,
        2,
      ),
    ).toEqual([
      { x: 20, y: 40, w: 200, h: 60 },
      { x: 600, y: 1660, w: 180, h: 28 },
    ]);
  });

  it('crops the same padded region from both shots, clipped to the image', () => {
    const size = { w: 1000, h: 800 };
    expect(
      cropRect([{ x: 100, y: 100, w: 50, h: 20 }], [{ x: 120, y: 110, w: 80, h: 40 }], size, 10),
    ).toEqual({ x: 90, y: 90, w: 120, h: 70 });
    expect(cropRect([], [{ x: 0, y: 790, w: 2000, h: 30 }], size, 10)).toEqual({
      x: 0,
      y: 780,
      w: 1000,
      h: 20,
    });
    expect(cropRect([], [], size)).toBeNull();
    expect(cropName('vpn-1280-light.png', 0)).toBe('vpn-1280-light--1.png');
  });

  it('warns about marks that show nothing', () => {
    const marks = { dashboard: [{}], typo: [{}] };
    const shots = ['dashboard-1280-light.png', 'dashboard-1280-light.marks.json'];
    expect(markWarnings(marks, shots, ['dashboard-1280-light.png mark 2'])).toEqual([
      'marks key "typo" matches no screenshot',
      'dashboard-1280-light.png mark 2: no marked element is visible in either shot',
    ]);
  });

  it('publishes only captioned crops; the triage list stays local', () => {
    expect(prLines([{ file: 'vpn-1280-light--1.png', caption: 'Rows built from field.' }])).toEqual(
      ['# Screenshots', '', '- vpn-1280-light--1.png: Rows built from field.', ''],
    );
    const triage = triageLines({
      changed: ['dashboard-1280-light.png'],
      added: ['new-1280-light.png'],
      removed: ['gone-1280-light.png'],
      unchanged: 3,
    });
    expect(triage[0]).toBe('# Screenshot triage (local, not for the PR)');
    expect(triage[2]).toBe('Changed: 1, new: 1, removed: 1, unchanged: 3.');
    expect(triage).toContain('- changed: dashboard-1280-light.png');
  });

  it('reads the image size from the PNG header', () => {
    const png = Buffer.alloc(24);
    png.write('\x89PNG\r\n\x1a\n', 0, 'latin1');
    png.writeUInt32BE(1280, 16);
    png.writeUInt32BE(720, 20);
    const dir = mkdtempSync(join(tmpdir(), 'png-'));
    try {
      const file = join(dir, 'a.png');
      writeFileSync(file, png);
      expect(pngSize(file)).toEqual({ w: 1280, h: 720 });
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });
});
