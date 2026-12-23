import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { visualizer } from 'rollup-plugin-visualizer';
import { loadEnv, type Plugin } from 'vite';
import { defineConfig } from 'vitest/config';
import { licenseNotices } from './scripts/license-notices.mjs';

const LICENSES_FILE = 'THIRD-PARTY-LICENSES.md';
// Third-party code in dist that Vite does not list. Add new code generators and CSS packages here.
const UNLISTED_PACKAGES = ['@inlang/paraglide-js', 'tailwindcss', 'tw-animate-css', 'vite'];

function bundleReport(): Plugin[] {
  const reports = [
    { filename: 'stats/treemap.html', template: 'treemap' },
    { filename: 'stats/report.md', template: 'markdown' },
  ] as const;
  return reports.map((report) => visualizer({ ...report, gzipSize: true }) as Plugin);
}

export default defineConfig(async ({ mode }) => {
  // Daemon for local dev: `travo --mock` (default :8081); override with DAEMON_URL.
  const env = loadEnv(mode, '.', '');
  const target = env.DAEMON_URL || 'http://127.0.0.1:8081';
  const proxy = { '/api': target };
  return {
    plugins: [
      tailwindcss(),
      ...(await sveltekit({
        adapter: adapter({ pages: 'dist', assets: 'dist' }),
        // No leading underscore: internal/static serves only this nested tree (ADR 0042).
        appDir: 'app',
        router: { type: 'hash' },
        // The default is a build timestamp, which would break reproducible release tarballs. A tab
        // left open across a self-update sees the new name in app/version.json and reloads.
        version: { name: env.VERSION || 'dev' },
      })),
      licenseNotices({ fileName: LICENSES_FILE, packages: UNLISTED_PACKAGES }),
      ...(env.ANALYZE === '1' ? bundleReport() : []),
    ],
    build: { license: { fileName: LICENSES_FILE } },
    server: { proxy },
    preview: { proxy },
    test: {
      include: ['src/**/*.test.ts', 'scripts/**/*.test.mjs'],
    },
  };
});
