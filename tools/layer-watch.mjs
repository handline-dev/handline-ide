// The layer watch: counts that make a layer harder to keep, each with its number in tools/layer-watch.json. Most are a baseline, which may
// only fall: a count above it fails, and one below it fails until the commit that lowered it writes the new value. The exported names have a
// ceiling: only a count above it fails. Prints one table of every count. The Go counts are checked by go/internal/layers
// (TestLayerWatchGoCounts), which logs the one with a ceiling for the table.
//   node tools/layer-watch.mjs
import { spawnSync } from 'node:child_process';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import ts from 'typescript';
import { METHODS } from '../contract/protocol.ts';
import { setup } from '../packages/fake-daemon/src/helpers.ts';

const root = join(import.meta.dirname, '..');
const baseFile = join(root, 'tools', 'layer-watch.json');

const walk = (dir, keep) =>
  readdirSync(dir).flatMap((n) => {
    const p = join(dir, n);
    if (n === 'node_modules' || n === 'test' || n === 'testdata' || n.startsWith('.')) return [];
    return statSync(p).isDirectory() ? walk(p, keep) : keep(n) ? [p] : [];
  });
const tsSource = (n) => /\.tsx?$/.test(n) && !/\.test\.tsx?$/.test(n) && !n.endsWith('.d.ts');
const srcDirs = (group, pick) =>
  readdirSync(join(root, group))
    .filter(pick)
    .map((n) => join(root, group, n, 'src'))
    .filter((d) => statSync(d, { throwIfNoEntry: false })?.isDirectory());

/** The names app-core's entries (its package.json exports) export, as the type checker resolves them, as `<entry> <name>`: a name two
 * entries export counts twice. */
function appCoreExports() {
  const dir = join(root, 'packages', 'app-core');
  const config = ts.getParsedCommandLineOfConfigFile(
    join(dir, 'tsconfig.json'),
    {},
    { ...ts.sys, onUnRecoverableConfigFileDiagnostic: () => {} },
  );
  const exports = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8')).exports;
  const entries = Object.entries(exports).map(([at, file]) => [at, join(dir, file)]);
  const program = ts.createProgram(
    entries.map(([, file]) => file),
    { ...config.options, noEmit: true },
  );
  const checker = program.getTypeChecker();
  return entries.flatMap(([at, file]) =>
    checker.getExportsOfModule(checker.getSymbolAtLocation(program.getSourceFile(file))).map((s) => `${at} ${s.name}`),
  );
}

// The calls that send a method: the client's own and the app's read and write hooks, each with the method name first.
const SENDS = new Set(['call', 'callNow', 'useRead', 'useWrite']);

/** The contract methods the apps send: a method name given as the first argument of a call that sends one. A lower bound: a name sent
 * through a variable or another hook is not seen. */
function appCalls() {
  const dirs = [...srcDirs('apps', () => true), ...srcDirs('packages', (n) => n.startsWith('app-') || n === 'client')];
  const called = new Set();
  for (const f of dirs.flatMap((d) => walk(d, tsSource))) {
    const sf = ts.createSourceFile(f, readFileSync(f, 'utf8'), ts.ScriptTarget.Latest, true);
    const visit = (n) => {
      if (
        ts.isCallExpression(n) &&
        n.arguments.length > 0 &&
        ts.isStringLiteralLike(n.arguments[0]) &&
        Object.hasOwn(METHODS, n.arguments[0].text)
      ) {
        const c = n.expression;
        const name = ts.isIdentifier(c) ? c.text : ts.isPropertyAccessExpression(c) ? c.name.text : '';
        if (SENDS.has(name)) called.add(n.arguments[0].text);
      }
      ts.forEachChild(n, visit);
    };
    visit(sf);
  }
  return [...called].sort();
}

/** Of `methods`, those the fake daemon refuses as unsupported. */
async function fakeRefuses(methods) {
  const { client, daemon } = setup({ client: 'layer-watch', reconnect: false });
  await client.start();
  const refused = [];
  for (const m of methods) {
    let timer;
    const late = new Promise((_, no) => {
      timer = setTimeout(() => no(new Error(`the fake daemon did not answer ${m} in 5 s`)), 5000);
    });
    try {
      await Promise.race([client.call(m, { request_id: `layer-watch-${m}` }), late]);
    } catch (e) {
      if (e?.gate === 'unsupported') refused.push(m);
      else if (!e?.code) throw e;
    } finally {
      clearTimeout(timer);
    }
  }
  client.close();
  return refused;
}

/** The registry's keys that no code names: a key is read when, outside its declaration (settingsreg/defs.go, data/config/keys.go), the generated contract,
 * the fake daemon and tests, some Go or app file quotes it whole; or quotes a prefix of it ending in `_` or `.` and quotes the rest
 * (a key built as "push_" + kind); or names the Go constant defs.go declares it by, or config.<the name keys.go declares it by>. */
function unreadKeys() {
  const defs = join(root, 'go', 'internal', 'settingsreg', 'defs.go');
  const gen = readFileSync(join(root, 'contract', 'settings.gen.ts'), 'utf8');
  const keys = [...gen.matchAll(/^ {2}"([^"]+)": \{/gm)].map((m) => m[1]);
  const consts = new Map([...readFileSync(defs, 'utf8').matchAll(/\b([A-Z]\w*)\s*=\s*"([^"]+)"/g)].map((m) => [m[2], m[1]]));
  const confKeys = join(root, 'go', 'data', 'config', 'keys.go');
  const conf = new Map();
  let name = '';
  for (const line of readFileSync(confKeys, 'utf8').split('\n')) {
    name = line.match(/^\t([A-Z]\w*)\s*=/)?.[1] ?? name;
    const key = line.match(/[({](?:Name: )?"([^"]+)"/)?.[1];
    if (key) conf.set(key, name);
  }
  const files = [
    ...walk(join(root, 'go'), (n) => n.endsWith('.go') && !n.endsWith('_test.go')).filter((f) => f !== defs && f !== confKeys),
    ...srcDirs('apps', () => true).flatMap((d) => walk(d, tsSource)),
    ...srcDirs('packages', (n) => n !== 'fake-daemon').flatMap((d) => walk(d, tsSource)),
  ];
  const quoted = new Set();
  const words = new Set();
  for (const f of files) {
    const text = readFileSync(f, 'utf8');
    for (const m of text.matchAll(/["'`]([\w.]+)["'`]/g)) quoted.add(m[1]);
    if (f.endsWith('.go')) for (const m of text.matchAll(/\b(?:config\.)?[A-Z]\w*\b/g)) words.add(m[0]);
  }
  const built = (k) => [...k.matchAll(/[_.]/g)].some((m) => quoted.has(k.slice(0, m.index + 1)) && quoted.has(k.slice(m.index + 1)));
  return keys.filter((k) => !quoted.has(k) && !built(k) && !(consts.has(k) && words.has(consts.get(k))) && !words.has(`config.${conf.get(k)}`));
}

const base = JSON.parse(readFileSync(baseFile, 'utf8'));
const calls = appCalls();
const counts = [
  {
    key: 'app_core_exported_names',
    what: 'names app-core entries export',
    items: appCoreExports(),
    fix: 'keep the new name inside its file',
    ceiling: true,
  },
  {
    key: 'app_calls_the_fake_refuses',
    what: 'app calls the fake daemon refuses',
    items: await fakeRefuses(calls),
    fix: 'serve the call in packages/fake-daemon as the daemon answers it',
    show: true,
  },
  {
    key: 'settings_keys_unread',
    what: 'settings no code reads by name',
    items: unreadKeys(),
    fix: 'read the setting, or delete it',
    show: true,
  },
];
const goRows = [
  ['go_files_over_400_lines', 'Go files over 400 code lines'],
  ['go_functions_over_120_lines', 'Go functions over 120 code lines'],
  ['data_db_exported_names', 'names data/db exports'],
];

/** A count the Go test logs, or 'go test' where Go is not installed or the test gives none in two minutes. */
const goLog =
  spawnSync(join(root, 'tools', 'test-go.sh'), ['./internal/layers', '-run', '^TestLayerWatchGoCounts$', '-v'], {
    encoding: 'utf8',
    timeout: 120_000,
  }).stdout ?? '';
const goCount = (key) => goLog.match(new RegExp(`${key}=(\\d+)`))?.[1] ?? 'go test';

const rows = [...goRows.map(([key, what]) => [what, base[key], goCount(key)]), ...counts.map((c) => [c.what, base[c.key], c.items.length])];
const width = Math.max(...rows.map((r) => r[0].length));
console.log(`${'layer watch'.padEnd(width)}     limit  now`);
for (const [what, b, now] of rows) console.log(`${what.padEnd(width)}  ${String(b ?? '-').padStart(8)}  ${now}`);

let failed = false;
for (const c of counts) {
  const got = c.items.length;
  const want = base[c.key];
  const say = (s) => {
    failed = true;
    console.error(`layer-watch: ${s}`);
  };
  if (want === undefined) say(`${relative(root, baseFile)} has no ${c.key}: write ${got}`);
  else if (c.ceiling) {
    if (got > want)
      say(`${c.key} is ${got}, above its ceiling of ${want}: ${c.fix}. Only the owner of the layer raises the ceiling: ask with a task`);
  } else if (got > want) say(`${c.key} is ${got}, above its baseline of ${want}: ${c.fix}.${c.show ? `\n\t${c.items.join('\n\t')}` : ''}`);
  else if (got < want) say(`${c.key} fell to ${got} from ${want}: write ${got} for it in ${relative(root, baseFile)}`);
}
process.exit(failed ? 1 : 0);
