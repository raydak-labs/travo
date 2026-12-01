// CSP sources for the inline scripts in dist/index.html: the theme script and Kit's bootstrap.
import { createHash } from 'node:crypto';

const SCRIPT = /<script(\s[^>]*)?>([\s\S]*?)<\/script>/gi;
const SCRIPT_OPEN = /<script\b/gi;
const HAS_SRC = /(^|\s)src\s*=/i;

/**
 * Returns `'sha256-<base64>'` of every `<script>` without `src`, in document order. Throws when
 * there is none, or when a `<script` opening is not a complete element: a script the parser
 * misses would run without a hash and be blocked.
 */
export function inlineScriptHashes(html) {
  const scripts = [...html.matchAll(SCRIPT)];
  if (scripts.length !== [...html.matchAll(SCRIPT_OPEN)].length) {
    throw new Error('unparsed <script> element');
  }
  const inline = scripts.filter((m) => !HAS_SRC.test(m[1] ?? ''));
  if (inline.length === 0) throw new Error('no inline <script> found');
  return inline.map((m) => `sha256-${createHash('sha256').update(m[2]).digest('base64')}`);
}
