import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { ESLint } from 'eslint';
import tseslint from 'typescript-eslint';

const repo = path.resolve(import.meta.dirname, '../../..');

/** The rule ids ESLint reports for `code` as if it sat at `file` (repo-relative), under that package's own config. The file does not exist,
 * so type information is off; the rules under test do not need it. */
async function lint(file: string, code: string): Promise<string[]> {
  const pkg = file.split('/').slice(0, 2).join('/');
  const eslint = new ESLint({
    cwd: path.join(repo, pkg),
    overrideConfig: [
      tseslint.configs.disableTypeChecked,
      { languageOptions: { parserOptions: { projectService: false, tsconfigRootDir: path.join(repo, pkg) } } },
    ],
  });
  const [result] = await eslint.lintText(code, { filePath: path.join(repo, file) });
  return result.messages.map((m) => m.ruleId ?? m.message.slice(0, 200));
}

const restricted = 'no-restricted-imports';
const bad: [string, string, string][] = [
  ['React in the client', 'packages/client/src/zz.ts', "import 'react';\n"],
  ['an app package below the apps', 'packages/client/src/zz.ts', "import '@handline/app-core';\n"],
  ['React in app-core', 'packages/app-core/src/zz.ts', "import 'react-dom';\n"],
  ['a deep import', 'packages/app-core/src/zz.ts', "import '@handline/client/src/client.ts';\n"],
  ['an app from a package', 'packages/app-react/src/zz.ts', "import '@handline/web';\n"],
  ['a relative import in a package', 'packages/app-core/src/zz.ts', "import './store.ts';\n"],
  ['a relative import in an app test', 'apps/web/test/zz.ts', "import '../src/zz.ts';\n"],
  ['a relative import()', 'apps/web/src/zz.ts', "void import('./zz.ts');\n"],
  ['a relative vi.mock', 'apps/web/test/zz.ts', "vi.mock('../src/zz.ts');\n"],
  ['the electron app from a package', 'packages/app-data/src/zz.ts', "import '@handline/electron';\n"],
  ['the phone app from a package', 'packages/app-data/src/zz.ts', "import '@handline/phone';\n"],
  ['React Query in the phone app', 'apps/phone/src/zz.ts', "import '@tanstack/react-query';\n"],
  ['React Query outside app-data', 'packages/app-react/src/zz.ts', "import '@tanstack/react-query';\n"],
  ['React Query in an app', 'apps/web/src/zz.ts', "import '@tanstack/react-query';\n"],
  ['the fake daemon in app source', 'apps/web/src/zz.ts', "import '@handline/fake-daemon/daemon';\n"],
  ['one app from another', 'apps/electron/src/zz.ts', "import '@handline/web';\n"],
  ['a town file past its entry', 'apps/web/src/zz.ts', "import '#src/town/Town.tsx';\n"],
  ['a work screen town does not list', 'apps/web/src/town/zz.ts', "import '#src/tools/RunPlan.tsx';\n"],
  ['a listed file with more after its name', 'apps/web/src/town/zz.ts', "import '#src/Workspace.tsx.bak';\n"],
  ['React Query in town', 'apps/web/src/town/zz.ts', "import '@tanstack/react-query';\n"],
  ['a town file past its entry by import()', 'apps/web/src/zz.ts', "void import('#src/town/Town.tsx');\n"],
  ['a town file past its entry from the layout', 'apps/web/src/layout/zz.ts', "void import('#src/town/Town.tsx');\n"],
  ['an unlisted file by import() from town', 'apps/web/src/town/zz.ts', "void import('#src/tools/RunPlan.tsx');\n"],
  ['the entry in other letters', 'apps/web/src/zz.ts', "import '#src/town/Mode.tsx';\n"],
  ["another area's app-core entry", 'apps/web/src/usage/zz.ts', "import '@handline/app-core/tasks';\n"],
  ['an area entry from a shared layer', 'apps/web/src/ui/zz.ts', "void import('@handline/app-core/chat');\n"],
  ['hooks inside an array', 'apps/web/src/zz.tsx', 'const [a, b] = [useRef(null), useRef(null)!];\nvoid [a, b];\n'],
  ['a hook in a JSX attribute', 'apps/web/src/zz.tsx', 'export const A = () => <div ref={useRef(null)} />;\n'],
];
for (const [what, file, code] of bad) {
  test(`${what} is refused`, async () => {
    const ids = await lint(file, code);
    assert.ok(ids.includes(restricted) || ids.includes('no-restricted-syntax') || ids.includes('area/entry'), ids.join('; '));
  });
}

const allowed: [string, string, string][] = [
  ['the fake daemon in an app test', 'apps/web/test/zz.ts', "import '@handline/fake-daemon';\n"],
  ['the fake daemon in a dev script', 'apps/electron/scripts/zz.ts', "import '@handline/fake-daemon';\n"],
  ['React in an app', 'apps/web/src/zz.ts', "import 'react';\n"],
  ['a #path inside the package', 'apps/web/test/zz.ts', "import '#src/zz.ts';\nvoid import('#src/zz.ts');\n"],
  ['the town entry', 'apps/web/src/zz.ts', "import '#src/town/mode.tsx';\n"],
  [
    'what town lists, and its own files',
    'apps/web/src/town/zz.ts',
    "import '#src/ui/Button.tsx';\nimport '#src/Workspace.tsx';\nimport '#src/town/room.ts';\n",
  ],
  [
    'shared, its own area and a listed span',
    'apps/web/src/chat/agent/AccountSwitch.tsx',
    "import '@handline/app-core/shared';\nimport '@handline/app-core/agents';\nimport '@handline/app-core/usage';\n",
  ],
  ['town files in a test', 'apps/web/test/zz.ts', "import '#src/town/room.ts';\n"],
  ['a hook on its own line', 'apps/web/src/zz.tsx', 'const a = useRef(null);\nconst b = useRef(null);\nvoid [a, b];\n'],
  ['the entry by import()', 'apps/web/src/zz.ts', "void import('#src/town/mode.tsx');\n"],
  [
    'its own and listed files by import() from town',
    'apps/web/src/town/zz.ts',
    "void import('#src/town/Town.tsx');\nvoid import('#src/ui/Button.tsx');\n",
  ],
];
for (const [what, file, code] of allowed) {
  test(`${what} is allowed`, async () => {
    const ids = await lint(file, code);
    assert.ok(!ids.includes(restricted) && !ids.includes('no-restricted-syntax'), ids.join('; '));
  });
}

test('a file over the limit and a function over the limit are refused', async () => {
  const ids = await lint(
    'packages/client/src/zz.ts',
    `${'export const a = 1;\n'.repeat(401)}export function f() {\n${'  void 0;\n'.repeat(121)}}\n`,
  );
  assert.ok(ids.includes('max-lines') && ids.includes('max-lines-per-function'));
});
