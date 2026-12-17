import { test } from 'node:test';
import assert from 'node:assert/strict';
import { commandName, heaviestWork, runningOf, workKind } from '#src/processes.ts';

const HELPER = '/Applications/Handline.app/Contents/Frameworks/Handline Helper (GPU).app/Contents/MacOS/Handline Helper (GPU)';

test('a command is one of five kinds of work by its program and first words', () => {
  const kinds: [string, ReturnType<typeof workKind>][] = [
    ['go test ./internal/daemon -run TestLoad', 'Tests'],
    ['/tmp/go-build45/b549/daemon.test -test.timeout=30m0s', 'Tests'],
    ['node (vitest 1)', 'Tests'],
    ['node --test test/a.test.ts', 'Tests'],
    ['node /opt/homebrew/bin/pnpm --dir apps/web exec vitest run', 'Tests'],
    ['pnpm test', 'Tests'],
    ['python3 -m pytest', 'Tests'],
    ['node --import tsx --test a.ts', 'Tests'],
    ['env FOO=1 go test ./x', 'Tests'],
    ['node /work/node_modules/vite/bin/vite.js build', 'Build'],
    ['/opt/homebrew/go/pkg/tool/darwin_arm64/compile -o x.a', 'Build'],
    ['node /work/app/node_modules/.bin/vite build', 'Build'],
    ['go build ./cmd/hl', 'Build'],
    ['xcodebuild -scheme App', 'Build'],
    ['/Applications/Xcode.app/Contents/Developer/usr/bin/git commit -q', 'Git'],
    ['/Applications/Google Chrome.app/Contents/MacOS/Google Chrome --headless', 'Browser'],
    ['/Applications/Xcode.app/Contents/Developer/Applications/Simulator.app/Contents/MacOS/Simulator', 'Simulator'],
    ['/Library/Developer/CoreSimulator/Volumes/iOS/RuntimeRoot/usr/libexec/backboardd', 'Simulator'],
    // Not the work a word in a path or an argument names.
    ['node /work/test/server.mjs', null],
    ['node /opt/homebrew/bin/pnpm --dir apps/test exec eslint a.ts', null],
    ['pnpm --filter test dev', null],
    ['npm install vite', null],
    ['go get vitest', null],
    ['vim notes-on-git.md', null],
    ['tail -f vitest.log', null],
    ['/usr/local/bin/claude --print', null],
    [HELPER, null],
    ['', null],
  ];
  assert.deepEqual(
    kinds.map(([c]) => [c, workKind(c)]),
    kinds,
  );
});

test('a command is named by its file and its first words, a Mac app by its bundle', () => {
  const names: [string, string][] = [
    ['go test ./internal/daemon -run TestLoad', 'go test daemon'],
    ['node /work/app/node_modules/.bin/vite build', 'node vite build'],
    ['/usr/local/bin/claude --print --verbose', 'claude'],
    ['-zsh', 'zsh'],
    [`${HELPER} --type=gpu-process`, 'Handline Helper (GPU)'],
    [HELPER.slice(0, -5), 'Handline Helper (GPU)'],
    ['/Applications/Python.app/Contents/MacOS/Python tools/gen.py', 'Python gen.py'],
    ['/Users/me/Library/Application Support/Tool/run --fast', 'run'],
  ];
  assert.deepEqual(
    names.map(([c]) => [c, commandName(c)]),
    names,
  );
});

test("an agent's work is its heaviest running process of a known kind", () => {
  const proc = (command: string, cpu_pct: number, over = {}) => ({ agent: 'a', command, cpu_pct, rss_bytes: 1, running: true, ...over });
  const all = [
    proc('go build ./x', 500, { running: false }),
    proc('git status', 400, { agent: 'b' }),
    proc('git log', 1),
    proc('claude', 90),
    proc('go test ./x', 30),
  ];
  assert.deepEqual(
    runningOf(all, 'a').map((p) => p.command),
    ['claude', 'go test ./x', 'git log'],
  );
  assert.equal(heaviestWork(all, 'a'), 'Tests');
  assert.equal(heaviestWork([proc('claude', 90)], 'a'), null);
});
