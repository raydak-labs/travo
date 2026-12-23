import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { build } from 'vite';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { licenseNotices } from './license-notices.mjs';

const fileName = 'LICENSES.md';
let root;

function write(path, content) {
  const file = join(root, path);
  mkdirSync(dirname(file), { recursive: true });
  writeFileSync(file, content);
}

function addPackage(name, version, licenseFile) {
  write(
    `node_modules/${name}/package.json`,
    JSON.stringify({ name, version, license: 'MIT', type: 'module', main: 'index.js' }),
  );
  write(`node_modules/${name}/index.js`, `export const name = '${name}';`);
  if (licenseFile) write(`node_modules/${name}/${licenseFile}`, `Copyright ${name}\n`);
}

async function buildLicenses(packages) {
  const { output } = await build({
    root,
    configFile: false,
    logLevel: 'silent',
    plugins: [licenseNotices({ fileName, packages })],
    build: { write: false, license: { fileName } },
  });
  return output.find((file) => file.fileName === fileName).source;
}

beforeEach(() => {
  root = mkdtempSync(join(tmpdir(), 'license-notices-'));
  write('index.html', '<script type="module" src="/main.js"></script>');
  write('main.js', "import { name } from 'bundled';\ndocument.title = name;");
  addPackage('bundled', '1.0.0', 'LICENSE');
});

afterEach(() => rmSync(root, { recursive: true }));

describe('licenseNotices', () => {
  it('appends the listed packages after the ones Vite found', async () => {
    addPackage('generator', '2.3.4', 'LICENSE');
    addPackage('@scope/styles', '5.6.7', 'LICENSE.md');

    const text = await buildLicenses(['generator', '@scope/styles']);

    expect(text.slice(text.indexOf('## '))).toBe(
      [
        '## bundled - 1.0.0 (MIT)\n\nCopyright bundled\n',
        '## generator - 2.3.4 (MIT)\n\nCopyright generator\n',
        '## @scope/styles - 5.6.7 (MIT)\n\nCopyright @scope/styles\n',
      ].join('\n'),
    );
  });

  it('fails the build when a listed package is not installed', async () => {
    await expect(buildLicenses(['absent'])).rejects.toThrow(/absent/);
  });

  it('fails the build when a listed package has no license file', async () => {
    addPackage('unlicensed', '1.0.0');
    await expect(buildLicenses(['unlicensed'])).rejects.toThrow(/no license file in .*unlicensed/);
  });

  it('includes every license file of a package', async () => {
    addPackage('dual', '1.0.0');
    write('node_modules/dual/LICENSE-MIT', 'MIT text');
    write('node_modules/dual/LICENSE-APACHE', 'Apache text');

    expect(await buildLicenses(['dual'])).toContain(
      '## dual - 1.0.0 (MIT)\n\nApache text\n\nMIT text\n',
    );
  });

  it('fails the build when a license file is empty', async () => {
    addPackage('blank', '1.0.0');
    write('node_modules/blank/LICENSE', '\n');
    await expect(buildLicenses(['blank'])).rejects.toThrow(/empty license file .*blank/);
  });

  it('fails the build when a listed package names no license', async () => {
    addPackage('unnamed', '1.0.0', 'LICENSE');
    write('node_modules/unnamed/package.json', JSON.stringify({ version: '1.0.0' }));
    await expect(buildLicenses(['unnamed'])).rejects.toThrow(/no license identifier in .*unnamed/);
  });
});
