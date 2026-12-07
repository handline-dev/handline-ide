import path from 'node:path';
import { READABILITY } from '#eslint/readability.js';

const repoRoot = path.resolve(import.meta.dirname, '../../..');

const REACT = ['react', 'react-dom', 'react-native'].map((name) => ({ name, message: 'This package must not depend on React.' }));
const RELATIVE = { regex: '^\\.', message: 'Import by package name, or by #path inside this package.' };
const DEEP = { group: ['@handline/*/src/*'], message: 'Import the package entry, not its src.' };
const QUERY = { group: ['@tanstack/react-query'], message: 'React Query lives in packages/app-data.' };
const NO_APPS = { group: ['@handline/web', '@handline/mobile', '@handline/electron'], message: 'An app is never imported.' };
const NO_APP_PKGS = { group: ['@handline/app-*'], message: 'This package sits below the app packages.' };
const NO_FAKE = {
  group: ['@handline/fake-daemon', '@handline/fake-daemon/*'],
  message: 'The fake daemon is for tests, dev scripts and vite.config.ts only.',
};

// no-restricted-imports sees only static imports; this refuses a relative path in import(), require() and vi.mock() too.
// Exported so a package that sets its own no-restricted-syntax keeps it (a rule's options are replaced, not merged).
export const RELATIVE_CALL = {
  selector: [
    'ImportExpression[source.value=/^\\./]',
    "CallExpression[callee.name='require'][arguments.0.value=/^\\./]",
    'CallExpression[callee.property.name=/^(mock|doMock|importActual)$/][arguments.0.value=/^\\./]',
  ].join(', '),
  message: RELATIVE.message,
};

/** What the folder at `where` (relative to the repo root) may not import (packages/README.md). */
function restrictions(where) {
  const [top, name] = where.split(path.sep);
  if (top === 'apps')
    return { paths: [], patterns: [RELATIVE, DEEP, QUERY, NO_APPS, NO_FAKE], exempt: ['test/**', 'scripts/**', 'vite.config.ts'] };
  if (top !== 'packages') return { paths: [], patterns: [RELATIVE, DEEP, QUERY], exempt: [] };
  const patterns = name === 'app-data' ? [RELATIVE, DEEP, NO_APPS] : [RELATIVE, DEEP, QUERY, NO_APPS];
  if (name === 'client' || name === 'tokens') return { paths: REACT, patterns: [...patterns, NO_APP_PKGS], exempt: [] };
  if (name === 'app-core') return { paths: REACT, patterns, exempt: [] };
  return { paths: [], patterns, exempt: [] };
}

/** The import boundaries for the package whose config calls this. A rule's options are replaced, not merged, and `files` globs are relative
 * to the package, so the folder is worked out here from `dir` and not matched by glob. */
export function boundaries(dir) {
  const { paths, patterns, exempt } = restrictions(path.relative(repoRoot, dir));
  const rule = (list) => ({
    'no-restricted-imports': ['error', { paths, patterns: list }],
    'no-restricted-syntax': ['error', RELATIVE_CALL, ...READABILITY],
  });
  const exemptList = patterns.filter((p) => p !== NO_FAKE);
  return [{ rules: rule(patterns) }, ...(exempt.length ? [{ files: exempt, rules: rule(exemptList) }] : [])];
}

const escape = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/** A unit folder of an app's src: the rest imports only its `entry`; it imports only the `may` folders (`ui/`) and files. Tests may
 *  reach in. `imports` keeps the package's patterns (options are replaced); `calls` fence import() in the app's no-restricted-syntax. */
export function unit(dir, { folder, entry, may }) {
  const { paths, patterns } = restrictions(path.relative(repoRoot, dir));
  const doors = [`${folder}/`, ...may].map((m) => (m.endsWith('/') ? escape(m) : `${escape(m)}$`));
  const inside = {
    regex: `^#src/(?!(${doors.join('|')}))`,
    message: `${folder} imports from the rest of the app only what its list says (unit in eslint.config.js).`,
  };
  const outside = {
    regex: `^#src/${escape(folder)}/(?!${escape(entry)}$)`,
    message: `Import ${folder} only through src/${folder}/${entry}.`,
  };
  const rule = (extra) => ({ 'no-restricted-imports': ['error', { paths, patterns: [...patterns, { ...extra, caseSensitive: true }] }] });
  // A selector's regex ends at the first slash, so a slash in it is written \x2F.
  const call = ({ regex, message }) => ({ selector: `ImportExpression[source.value=/${regex.replaceAll('/', '\\x2F')}/]`, message });
  return {
    imports: [
      { files: [`src/${folder}/**`], rules: rule(inside) },
      { files: ['src/**'], ignores: [`src/${folder}/**`], rules: rule(outside) },
    ],
    calls: { inside: call(inside), outside: call(outside) },
  };
}

const AREA_ENTRY = /^@handline\/app-core\/(?<area>\w+)$/;

/** app-core has one entry per area. A screen of an app's src imports `shared` and its own area's entry, the area named by the longest
 *  `folders` prefix of its path (none: shared only); `spans` lists the files that truly span two areas and the other areas each reads. */
export function areas(dir, { folders, spans }) {
  const prefixes = Object.keys(folders).sort((a, b) => b.length - a.length);
  const rule = {
    meta: { type: 'problem', schema: [] },
    create(context) {
      const rel = path.relative(path.join(dir, 'src'), context.filename).split(path.sep).join('/');
      const prefix = prefixes.find((p) => rel.startsWith(`${p}/`));
      const allowed = new Set(['shared', ...(prefix ? [folders[prefix]] : []), ...(spans[rel] ?? [])]);
      const check = (node) => {
        const area = typeof node.source.value === 'string' && node.source.value.match(AREA_ENTRY)?.groups.area;
        if (area && !allowed.has(area))
          context.report({
            node: node.source,
            message: `A screen here imports app-core's shared and ${[...allowed].filter((a) => a !== 'shared').join(', ') || 'no other'} entry; ${area} is another area's (areas in eslint.config.js).`,
          });
      };
      return {
        ImportDeclaration: check,
        ImportExpression: check,
        ExportNamedDeclaration: (n) => n.source && check(n),
        ExportAllDeclaration: check,
      };
    },
  };
  return { files: ['src/**/*.{ts,tsx}'], plugins: { area: { rules: { entry: rule } } }, rules: { 'area/entry': 'error' } };
}
