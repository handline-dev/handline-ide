// Third-party notices for what an app carries, made at build time from the dependencies it bundles.
//   node tools/notices.mjs mac <file>            the Mac app: the web bundle and shell's npm packages, the daemon and CLI's Go modules
//   node tools/notices.mjs phone <Settings.bundle>   the iPhone app: its npm packages and the Go client, as a Settings bundle (iOS Settings, Handline, Licenses)
// npm: `pnpm licenses list --prod` names each bundled package and where it sits; Go: go-licenses (pinned) names each linked module's licence file.
// Each licence text is read from the package, and packages that carry the same text are listed under it once.
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

const top = path.resolve(import.meta.dirname, '..');
const GO_LICENSES = 'github.com/google/go-licenses/v2@v2.0.1';
const TARGETS = {
  mac: { npm: ['@handline/web', '@handline/electron'], go: ['./cmd/handlined', './cmd/hl'] },
  phone: { npm: ['@handline/phone'], go: ['./mobile/phone'] },
};
// The chosen text of each: a licence file, and the notice file an Apache-2.0 package asks to be passed on.
const LICENSE_FILE = /^(licen[cs]e|copying|unlicen[cs]e)([-._].*)?$/i;
const NOTICE_FILE = /^notice([-._].*)?$/i;

/** @returns {{ name: string, version: string, license: string, dir: string }[]} */
function npmPackages(filters) {
  const args = filters.flatMap((f) => ['--filter', f]);
  const out = execFileSync('pnpm', [...args, 'licenses', 'list', '--prod', '--json'], { cwd: top, encoding: 'utf8', maxBuffer: 1 << 28 });
  const found = [];
  for (const [license, list] of Object.entries(JSON.parse(out)))
    for (const pkg of list)
      pkg.versions.forEach((version, i) => {
        if (!pkg.name.startsWith('@handline/')) found.push({ name: pkg.name, version, license, author: pkg.author, dir: installedAt(pkg.name, version, pkg.paths[i]) });
      });
  return found;
}

/** pnpm names a package's folder in its own store layout; this repository installs hoisted, so the folder is found by name and version. */
let installed;
function installedAt(name, version, reported) {
  if (fs.existsSync(reported)) return reported;
  installed ??= indexInstalled(top);
  const dir = installed.get(`${name}@${version}`);
  if (!dir) throw new Error(`${name} ${version}: not installed under ${top}`);
  return dir;
}

/** Every package folder under any node_modules below dir, by name@version. */
function indexInstalled(dir, index = new Map(), inModules = false) {
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    if (!e.isDirectory() || e.name.startsWith('.')) continue;
    const sub = path.join(dir, e.name);
    if (e.name === 'node_modules') indexInstalled(sub, index, true);
    else if (inModules && e.name.startsWith('@')) indexInstalled(sub, index, true);
    else if (inModules) {
      const manifest = path.join(sub, 'package.json');
      if (fs.existsSync(manifest)) {
        const pkg = JSON.parse(fs.readFileSync(manifest, 'utf8'));
        index.set(`${pkg.name}@${pkg.version}`, sub);
      }
      indexInstalled(sub, index, false);
    } else if (!['dist', 'build', 'Pods', 'ios'].includes(e.name)) indexInstalled(sub, index, false);
  }
  return index;
}

/** The Go modules the commands link, outside this repository; one entry per licence file go-licenses found. */
function goPackages(commands) {
  const work = fs.mkdtempSync(path.join(os.tmpdir(), 'notices-'));
  try {
    const template = path.join(work, 'report.tmpl');
    fs.writeFileSync(template, '{{range .}}{{.Name}}\t{{.Version}}\t{{.LicenseName}}\t{{.LicensePath}}\n{{end}}');
    const out = execFileSync(
      'go',
      ['run', GO_LICENSES, 'report', ...commands, '--ignore', 'github.com/handline', '--template', template],
      { cwd: path.join(top, 'go'), encoding: 'utf8', env: { ...process.env, GOOS: 'darwin', CGO_ENABLED: '0' }, stdio: ['ignore', 'pipe', 'inherit'] },
    );
    return out
      .split('\n')
      .filter(Boolean)
      .map((line) => {
        const [name, version, license, file] = line.split('\t');
        return { name, version: version || '', license, dir: path.dirname(file), file };
      });
  } finally {
    fs.rmSync(work, { recursive: true, force: true });
  }
}

function textsOf(pkg) {
  if (!pkg.dir) return [];
  const names = fs.readdirSync(pkg.dir, { withFileTypes: true }).filter((e) => e.isFile()).map((e) => e.name);
  const picked = pkg.file ? [path.basename(pkg.file)] : names.filter((n) => LICENSE_FILE.test(n));
  const notices = names.filter((n) => NOTICE_FILE.test(n));
  return [...new Set([...picked, ...notices])]
    .sort()
    .map((n) => fs.readFileSync(path.join(pkg.dir, n), 'utf8').trim())
    .filter(Boolean);
}

const MIT = `Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the "Software"), to deal in the Software without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.`;

/** A package that ships no licence file: the standard MIT text over its author where it is MIT, else the licence and author its manifest names. */
function fallbackText(pkg) {
  const by = pkg.author ? ` ${pkg.author}` : '';
  if (pkg.license === 'MIT') return `MIT License\n\nCopyright (c)${by}\n\n${MIT}`;
  return `Licensed under ${pkg.license}${pkg.author ? `, by ${pkg.author}` : ''}.`;
}

/** What a native library inside an npm package carries that the package does not say: the Mac app's speech addon ships ONNX Runtime. */
const EXTRA = {
  mac: [{ name: 'ONNX Runtime (libonnxruntime.dylib, in sherpa-onnx)', version: '', license: 'MIT', author: 'Microsoft Corporation' }],
  phone: [],
};

/** One section per distinct text: the packages that carry it, then the text. */
function sections(packages) {
  const byText = new Map();
  for (const pkg of packages) {
    const text = textsOf(pkg).join('\n\n') || fallbackText(pkg);
    const group = byText.get(text) ?? { names: new Set(), text };
    group.names.add(`${pkg.name} ${pkg.version}`.trim());
    byText.set(text, group);
  }
  return [...byText.values()].map((g) => ({ title: [...g.names].sort().join('\n'), text: g.text })).sort((a, b) => a.title.localeCompare(b.title));
}

const xml = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/[^\t\n\r\u0020-\uFFFF]/g, '');
const plist = (body) =>
  `<?xml version="1.0" encoding="UTF-8"?>\n<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">\n<plist version="1.0">\n<dict>\n${body}</dict>\n</plist>\n`;

/** The Settings bundle iOS lists under Settings, Handline: one Licenses pane whose groups are the notices. */
function settingsBundle(dir, list) {
  fs.rmSync(dir, { recursive: true, force: true });
  fs.mkdirSync(dir, { recursive: true });
  const specs = list
    .map((s) => `    <dict><key>Type</key><string>PSGroupSpecifier</string><key>Title</key><string>${xml(s.title)}</string><key>FooterText</key><string>${xml(s.text)}</string></dict>\n`)
    .join('');
  fs.writeFileSync(path.join(dir, 'Licenses.plist'), plist(`  <key>StringsTable</key><string>Licenses</string>\n  <key>PreferenceSpecifiers</key>\n  <array>\n${specs}  </array>\n`));
  const pane = '<dict><key>Type</key><string>PSChildPaneSpecifier</string><key>Title</key><string>Licenses</string><key>File</key><string>Licenses</string></dict>';
  fs.writeFileSync(path.join(dir, 'Root.plist'), plist(`  <key>StringsTable</key><string>Root</string>\n  <key>PreferenceSpecifiers</key>\n  <array>\n    ${pane}\n  </array>\n`));
}

const [kind, out] = process.argv.slice(2);
if (!(kind in TARGETS) || !out) {
  console.error('usage: node tools/notices.mjs mac <file> | phone <Settings.bundle>');
  process.exit(2);
}
const target = TARGETS[kind];
const list = sections([...npmPackages(target.npm), ...goPackages(target.go), ...EXTRA[kind]]);
if (kind === 'phone') settingsBundle(path.resolve(out), list);
else {
  const head = 'Handline includes the open source software below. Each notice is the one its authors published.\n';
  fs.mkdirSync(path.dirname(path.resolve(out)), { recursive: true });
  fs.writeFileSync(out, [head, ...list.map((s) => `${'='.repeat(72)}\n${s.title}\n${'-'.repeat(72)}\n${s.text}\n`)].join('\n'));
}
console.log(`notices: ${list.length} notices -> ${out}`);
