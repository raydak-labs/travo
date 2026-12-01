import { describe, expect, it } from 'vitest';
import { inlineScriptHashes } from '../../../scripts/csp-hash.mjs';

const A = 'sha256-ypeBEsobvcr6wjGzmiPcTaeG7/gUfE5yuYB3ha/uSLs=';
const B = 'sha256-PiPoFgA5WUoziU9lZOGxNIu9egCI1CxKy3PurtWcAJ0=';

describe('inlineScriptHashes', () => {
  it('hashes every inline script in document order', () => {
    expect(
      inlineScriptHashes('<html><script>a</script><div><script>b</script></div></html>'),
    ).toEqual([A, B]);
  });

  it('ignores scripts with a src attribute', () => {
    const html = '<script type="module" src="/x.js"></script><script>a</script>';
    expect(inlineScriptHashes(html)).toEqual([A]);
  });

  it('throws without an inline script', () => {
    expect(() => inlineScriptHashes('<script src="/x.js"></script>')).toThrow(/no inline/);
    expect(() => inlineScriptHashes('<html></html>')).toThrow(/no inline/);
  });

  it('throws on a script element it cannot parse', () => {
    expect(() => inlineScriptHashes('<script>a</script><script>b')).toThrow(/unparsed/);
  });
});
