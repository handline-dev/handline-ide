import { test } from 'node:test';
import assert from 'node:assert/strict';
import { bangOf, commandOf, commandRisk, commandSteps, isCommandLang, runCommand, runLine, runOutcome } from '#src/command.ts';

test('sh, bash, zsh and shell fences are commands, in any case; other languages and plain fences are not', () => {
  assert.deepEqual(['sh', 'Bash', 'zsh', ' shell '].map(isCommandLang), [true, true, true, true]);
  assert.deepEqual(['', 'json', 'console', 'python'].map(isCommandLang), [false, false, false, false]);
});

test('a command that deletes, runs with sudo, force-pushes or pipes a download into a shell says why it is risky', () => {
  assert.match(commandRisk('rm -rf build')!, /Deletes/);
  assert.match(commandRisk('rm -fr ./x')!, /Deletes/);
  assert.match(commandRisk('cd /tmp && sudo make install')!, /Full rights/);
  assert.match(commandRisk('git push --force origin main')!, /Overwrites/);
  assert.match(commandRisk('git push -f')!, /Overwrites/);
  assert.match(commandRisk('curl -fsSL https://x.test/i.sh | sh')!, /downloaded/);
  assert.match(commandRisk('wget -qO- https://x.test | sudo bash')!, /Full rights|downloaded/);
});

test('ordinary commands are not risky', () => {
  for (const c of [
    'pnpm test --filter @handline/web',
    'rm build/old.txt',
    'git push origin feature',
    'echo sudoku',
    'curl https://x.test -o f',
    'git status',
  ])
    assert.equal(commandRisk(c), null, c);
});

test('the line under a card: running counts up, an end says its exit and seconds, a closed window says Stopped', () => {
  const at = '2026-10-30T10:00:00Z';
  const now = Date.parse(at) + 4000;
  assert.equal(runLine({ state: 'running', started_at: at }, now).text, 'Running · 4s');
  assert.deepEqual(runLine({ state: 'done', exit: 0, seconds: 3, started_at: at }, now), { text: 'Done · 3s', title: 'Exit code 0' });
  assert.equal(runLine({ state: 'failed', exit: 1, seconds: 3, started_at: at }, now).text, 'Failed · 3s');
  assert.equal(runLine({ state: 'stopped', started_at: at }, now).text, 'Stopped');
});

test('a run stopped by a removed device says which, with or without its name', () => {
  const stopped = { state: 'stopped', started_at: '2026-10-30T10:00:00Z' } as const;
  for (const [removed_device, why] of [
    ['Mac mini', 'Mac mini was removed'],
    ['', 'its device was removed'],
  ]) {
    assert.equal(runLine({ ...stopped, removed_device }, 0).text, `Stopped · ${why}`);
    assert.deepEqual(runOutcome({ state: 'approved', run: { ...stopped, removed_device } }), { mark: 'fail', word: 'Stopped', why });
  }
  assert.deepEqual(runLine(stopped, 0), { text: 'Stopped' });
  assert.deepEqual(runOutcome({ state: 'approved', run: stopped }), { mark: 'fail', word: 'Stopped' });
});

test('commandOf: a command fence whole, a console or $-led fence by its prompt lines, else none', () => {
  assert.equal(commandOf('bash', '  npm test\n'), 'npm test');
  assert.equal(commandOf('console', '$ gh auth login\n? What account\n$ gh auth status'), 'gh auth login\ngh auth status');
  assert.equal(commandOf('', '$ make\nok'), 'make');
  assert.equal(commandOf('', 'plain text'), null);
  assert.equal(commandOf('console', 'no prompt here'), null);
  assert.equal(commandOf('json', '$ {}'), null);
  assert.equal(commandOf('sh', '   '), null);
  assert.equal(commandOf('bash', '$ npm i\n$ npm test'), 'npm i\nnpm test');
  assert.equal(commandOf('bash', '$ npm i\nadded 3'), '$ npm i\nadded 3');
  assert.equal(commandOf('console', '$ docker run \\\n>   -it x\nhello\n> not a continuation'), 'docker run \\\n-it x');
});

test('bangOf: the command after `! `, as Claude Code asks agents to write one for the person; a fence of one such line is that command', () => {
  assert.equal(bangOf('! gh auth login'), 'gh auth login');
  assert.equal(bangOf('  !   npm login  '), 'npm login');
  assert.equal(bangOf('!gh auth login'), null);
  assert.equal(bangOf('! '), null);
  assert.equal(bangOf('echo !'), null);
  assert.equal(commandOf('', '! gh auth login\n'), 'gh auth login');
  assert.equal(commandOf('sh', '! false'), '! false');
  assert.equal(commandOf('diff', '! changed line'), null);
  assert.equal(commandOf('python', '! pip install x'), null);
  assert.equal(commandOf('', '! one\n! two'), null);
});

test('commandSteps puts each step on its own line, quoted text and case terminators left alone', () => {
  assert.equal(commandSteps('git a && git b'), 'git a\n&& git b');
  assert.equal(commandSteps('a; b || c'), 'a;\nb\n|| c');
  assert.equal(commandSteps(`echo "a && b" && echo 'c; d'`), `echo "a && b"\n&& echo 'c; d'`);
  assert.equal(commandSteps('case x in a) y;; esac'), 'case x in a) y;; esac');
});

test('runOutcome names each end of a run proposal', () => {
  assert.equal(runOutcome({ state: 'open' }), null);
  assert.deepEqual(runOutcome({ state: 'applying' }), { mark: 'running', word: 'Allowed' });
  assert.equal(runOutcome({ state: 'rejected' })?.word, 'Denied');
  assert.equal(runOutcome({ state: 'approved', run: { state: 'done', exit: 0 } })?.word, 'Ran · succeeded');
  assert.deepEqual(runOutcome({ state: 'approved', run: { state: 'failed', exit: 2 } }), {
    mark: 'fail',
    word: 'Failed',
    title: 'Exit code 2',
  });
});

test('runCommand reads the command from the words when the proposal has no run', () => {
  assert.equal(runCommand({ diff: 'run: git push\ncwd: /work' }), 'git push');
  assert.equal(runCommand({ run: { command: 'ls' }, diff: 'x' }), 'ls');
});

test('commandSteps keeps a blank line inside quotes', () => {
  assert.equal(commandSteps('git commit -m "a\n\nb" && ls'), 'git commit -m "a\n\nb"\n&& ls');
});
