import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const LICENSE_FILE = /^(licen[cs]e|copying)/i;

function notice(root, name) {
  const dir = join(root, 'node_modules', name);
  const { version, license } = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'));
  if (typeof license !== 'string') throw new Error(`no license identifier in ${dir}/package.json`);
  const files = readdirSync(dir).filter((entry) => LICENSE_FILE.test(entry));
  if (files.length === 0) throw new Error(`no license file in ${dir}`);
  const texts = files.sort().map((file) => {
    const text = readFileSync(join(dir, file), 'utf8').trim();
    if (!text) throw new Error(`empty license file ${join(dir, file)}`);
    return text;
  });
  return `\n## ${name} - ${version} (${license})\n\n${texts.join('\n\n')}\n`;
}

/**
 * Appends the notices of `packages` to the file Vite writes for `build.license`. Vite lists only
 * modules it bundles from `node_modules`, not generated code, CSS or its own virtual modules.
 */
export function licenseNotices({ fileName, packages }) {
  return {
    name: 'travo:license-notices',
    apply: 'build',
    applyToEnvironment: (environment) => environment.name === 'client',
    generateBundle: {
      // `vite:license` emits the file in its own generateBundle.
      order: 'post',
      handler(_options, bundle) {
        const asset = bundle[fileName];
        if (asset?.type !== 'asset') throw new Error(`${fileName} is not in the bundle`);
        const { root } = this.environment.config;
        asset.source += packages.map((name) => notice(root, name)).join('');
      },
    },
  };
}
