import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import type { Sender } from '#src/bridge.ts';
import { makeApi } from '#src/api.ts';
import { scratch } from '#src/git-view.ts';
import { Opener } from '#src/open.ts';

const ORIGIN = 'http://127.0.0.1:5000';
const top: Sender = { senderFrame: { url: `${ORIGIN}/`, parent: null } };

const made = fs.mkdtempSync(path.join(os.tmpdir(), 'hl-open-'));
const root = fs.realpathSync(made);
after(() => fs.rmSync(root, { recursive: true, force: true }));
const wt = path.join(root, 'wt');
const home = path.join(root, 'home');
fs.mkdirSync(path.join(wt, 'docs'), { recursive: true });
fs.mkdirSync(path.join(wt, 'x.app'));
fs.mkdirSync(path.join(wt, 'thing.bundle'));
fs.mkdirSync(path.join(wt, 'plain'));
fs.mkdirSync(home);
fs.writeFileSync(path.join(wt, 'docs', 'a.md'), 'x');
fs.writeFileSync(path.join(wt, 'RUN.SH'), 'x');
fs.writeFileSync(path.join(wt, 'tool'), 'x', { mode: 0o755 });
fs.writeFileSync(path.join(home, 'n.txt'), 'x');
fs.writeFileSync(path.join(root, 'outside.md'), 'x');
fs.symlinkSync('/bin/sh', path.join(wt, 'link-to-sh'));
fs.symlinkSync(path.join(root, 'outside.md'), path.join(wt, 'link-out.md'));

function make() {
  const log: string[] = [];
  const o = new Opener(ORIGIN, {
    home,
    worktreeOf: async (a) => (a === 'handline.x' ? wt : null),
    open: async (p) => {
      log.push(`open ${p}`);
      return p.endsWith('refused.md') ? 'no opener' : '';
    },
    reveal: (p) => void log.push(`reveal ${p}`),
  });
  return { o, log };
}
const call = (o: Opener, path: unknown, agent?: string) => o.openPath(top, agent === undefined ? { path } : { path, agent });

test('a plain file, a plain folder and a path under ~ open in the default app, by their real path', async () => {
  const { o, log } = make();
  assert.deepEqual(await call(o, 'docs/a.md', 'handline.x'), { ok: true, how: 'opened' });
  assert.deepEqual(await call(o, 'plain', 'handline.x'), { ok: true, how: 'opened' });
  assert.deepEqual(await call(o, '~/n.txt'), { ok: true, how: 'opened' });
  assert.deepEqual(await call(o, path.join(wt, 'docs/a.md')), { ok: true, how: 'opened' });
  assert.deepEqual(log, [
    `open ${path.join(wt, 'docs/a.md')}`,
    `open ${path.join(wt, 'plain')}`,
    `open ${path.join(home, 'n.txt')}`,
    `open ${path.join(wt, 'docs/a.md')}`,
  ]);
});

test('a thing that runs is revealed, not opened: a script in any case, an executable, an app, any directory with an extension, a link to an executable', async () => {
  const { o, log } = make();
  for (const p of ['RUN.SH', 'tool', 'x.app', 'thing.bundle', 'link-to-sh'])
    assert.deepEqual(await call(o, p, 'handline.x'), { ok: true, how: 'revealed' }, p);
  assert.equal(
    log.every((l) => l.startsWith('reveal ')),
    true,
  );
  assert.ok(log.includes(`reveal ${fs.realpathSync('/bin/sh')}`)); // the real path of the link, not the link
});

test('a link out of the worktree is judged by what it points to; the page decides nothing else about where a path is', async () => {
  const { o, log } = make();
  assert.deepEqual(await call(o, 'link-out.md', 'handline.x'), { ok: true, how: 'opened' });
  assert.deepEqual(log, [`open ${path.join(root, 'outside.md')}`]);
});

test('a relative path needs an agent with a worktree and stays inside it; a missing file is not_found', async () => {
  const { o, log } = make();
  for (const [p, a] of [
    ['docs/a.md', undefined],
    ['docs/a.md', 'no.worktree'],
    ['../outside.md', 'handline.x'],
    ['docs/nope.md', 'handline.x'],
    ['/nope/nothing.md', undefined],
  ] as const) {
    const r = await call(o, p, a);
    assert.equal(r.ok === false && r.code === 'not_found', true, `${p} ${a}`);
  }
  assert.deepEqual(log, []);
});

test('only a path: links, UNC and drive-less shapes, control characters, NUL, long strings and extra keys are bad_request and nothing is opened', async () => {
  const { o, log } = make();
  for (const p of [
    'file:///etc/passwd',
    'http://x.example/a',
    'smb://h/s',
    '\\\\host\\share',
    '//host/share',
    '\\\\?\\C:\\x',
    'a\u0000b',
    'a\nb',
    '',
    'x'.repeat(4096),
  ]) {
    const r = await call(o, p);
    assert.equal(r.ok === false && r.code === 'bad_request', true, JSON.stringify(p).slice(0, 30));
  }
  assert.equal((await o.openPath(top, { path: 'x', extra: 1 })).ok, false);
  assert.equal((await o.openPath(top, 'x')).ok, false);
  assert.equal((await o.openPath(top, { path: 7 })).ok, false);
  assert.equal((await o.openPath(top, { path: 'x', agent: 7 })).ok, false);
  const r = await call(o, 'C:\\x'); // a drive letter is one letter: not a scheme, and not found on this machine
  assert.equal(r.ok === false && r.code === 'not_found', true);
  assert.deepEqual(log, []);
});

test('a call from another frame or origin is refused', async () => {
  const { o, log } = make();
  for (const e of [
    { senderFrame: { url: `${ORIGIN}/`, parent: {} } },
    { senderFrame: { url: 'https://evil.example/', parent: null } },
    { senderFrame: null },
  ]) {
    const r = await o.openPath(e, { path: path.join(wt, 'docs/a.md') });
    assert.equal(r.ok === false && r.code === 'bad_request', true);
  }
  assert.deepEqual(log, []);
});

test('an opener that refuses is unavailable with its message', async () => {
  const { o } = make();
  fs.writeFileSync(path.join(wt, 'refused.md'), 'x');
  const r = await call(o, 'refused.md', 'handline.x');
  assert.deepEqual(r, { ok: false, code: 'unavailable', message: 'no opener' });
});

function withGit({
  files,
  branches,
  repo = 'acme/app',
  def = null,
}: {
  files: Record<string, Record<string, string>>;
  branches: string[];
  repo?: string | null;
  def?: string | null;
}) {
  const log: string[] = [];
  const o = new Opener(ORIGIN, {
    home,
    worktreeOf: async (a) => (a === 'handline.x' ? wt : null),
    open: async (p) => {
      log.push(`open ${p}`);
      return '';
    },
    reveal: (p) => void log.push(`reveal ${p}`),
    git: {
      hasBranch: async (_c, n) => branches.includes(n),
      show: async (_c, ref, file) => (files[ref]?.[file] !== undefined ? Buffer.from(files[ref][file]) : null),
      repoOf: async () => repo,
      defaultBranch: async () => def,
    },
    openExternal: async (u) => void log.push(`web ${u}`),
    scratch: async (name, bytes) => {
      log.push(`copy ${name} ${bytes}`);
      return path.join(root, 'view', name);
    },
  });
  return { o, log };
}
const callB = (o: Opener, p: string, branches: string[]) => o.openPath(top, { path: p, agent: 'handline.x', branches });

test('a repo path opens the version on a branch the message names, read-only, before the worktree file', async () => {
  const { o, log } = withGit({ files: { 'feat-x': { 'docs/a.md': 'on the branch' } }, branches: ['feat-x'] });
  assert.deepEqual(await callB(o, 'docs/a.md', ['feat-x']), { ok: true, how: 'branch' });
  assert.deepEqual(log, ['copy a.md on the branch', `open ${path.join(root, 'view', 'a.md')}`]);
});

test('a branch that does not exist, or lacks the file, falls to the worktree file', async () => {
  const { o, log } = withGit({ files: { 'feat-x': {} }, branches: ['feat-x'] });
  assert.equal((await callB(o, 'docs/a.md', ['nope', 'feat-x'])).ok, true);
  assert.equal(log.length, 1);
  assert.match(log[0], new RegExp(`open ${path.join(wt, 'docs', 'a.md')}`));
});

test("a file the worktree lacks opens main's version, else the file on GitHub on the named branch", async () => {
  const onMain = withGit({ files: { main: { 'docs/gone.md': 'main has it' } }, branches: [] });
  assert.deepEqual(await callB(onMain.o, 'docs/gone.md', []), { ok: true, how: 'main' });
  const web = withGit({ files: {}, branches: [] });
  assert.deepEqual(await callB(web.o, 'docs/gone.md', ['feat-y']), { ok: true, how: 'github' });
  assert.deepEqual(web.log, ['web https://github.com/acme/app/blob/feat-y/docs/gone.md']);
  const none = withGit({ files: {}, branches: [], repo: null });
  assert.equal((await callB(none.o, 'docs/gone.md', [])).ok, false);
});

test('where the default branch is not main, the fallback is that branch, here and on GitHub', async () => {
  const onMaster = withGit({
    files: { master: { 'docs/gone.md': 'master has it' }, main: { 'docs/gone.md': 'a stale main' } },
    branches: [],
    repo: 'acme/app',
    def: 'master',
  });
  assert.deepEqual(await callB(onMaster.o, 'docs/gone.md', []), { ok: true, how: 'main' });
  assert.equal(onMaster.log[0], 'copy gone.md master has it');
  const web = withGit({ files: {}, branches: [], repo: 'acme/app', def: 'master' });
  assert.deepEqual(await callB(web.o, 'docs/gone.md', []), { ok: true, how: 'github' });
  assert.deepEqual(web.log, ['web https://github.com/acme/app/blob/master/docs/gone.md']);
  // a name that could not be a branch's is put in no git argument and no link
  const odd = withGit({ files: {}, branches: [], repo: 'acme/app', def: '--upload-pack=x' });
  assert.deepEqual(await callB(odd.o, 'docs/gone.md', []), { ok: true, how: 'github' });
  assert.deepEqual(odd.log, ['web https://github.com/acme/app/blob/main/docs/gone.md']);
});

test('a path that climbs out is never given to git', async () => {
  const { o, log } = withGit({ files: { main: { '../x': 'no' } }, branches: [] });
  assert.equal((await callB(o, '../x', [])).ok, false);
  assert.deepEqual(log, []);
});

/** An opener that writes real copies under the test's folder. */
function attached({ err = '' } = {}) {
  const opened: string[] = [];
  const o = new Opener(ORIGIN, {
    worktreeOf: async () => null,
    open: async (p) => {
      opened.push(p);
      return err;
    },
    reveal: (p) => void opened.push(`reveal ${p}`),
    scratch: (name, bytes, how) => scratch(root, { name, bytes, ...how }),
  });
  return { o, opened };
}
const bytes = new TextEncoder().encode('a,b\n1,2\n');

test('an attached file opens from a read-only copy under its own name, inside a folder made for it', async () => {
  const { o, opened } = attached();
  for (const [name, kept] of [
    ['usage.csv', 'usage.csv'],
    ['사용량 (1).pdf', '사용량 (1).pdf'],
    ['../../up.txt', '.._.._up.txt'],
  ] as const) {
    assert.deepEqual(await o.openFile(top, { name, bytes }), { ok: true });
    const file = opened.pop()!;
    assert.equal(path.basename(file), kept);
    assert.equal(path.dirname(path.dirname(file)), root);
    assert.deepEqual(new Uint8Array(fs.readFileSync(file)), bytes);
    assert.equal(fs.statSync(file).mode & 0o777, 0o444);
    if (process.platform === 'darwin')
      assert.match(execFileSync('/usr/bin/xattr', ['-p', 'com.apple.quarantine', file], { encoding: 'utf8' }), /;Handline;/);
  }
});

test('an attached file that can run is neither opened nor revealed, and the page is told so before it asks', async () => {
  const { o, opened } = attached();
  const api = makeApi({ invoke: async () => ({ ok: false }), on: () => undefined });
  const runs = ['setup.sh', 'Setup.COMMAND', 'page.html', 'logo.svg', 'a.csv.app', 'disk.img', 'Main.class', 'saved.webarchive'];
  const mounts = ['share.afploc', 'share.smbloc', 'site.ftploc', 'disk.nfsloc', 'any.inetloc', 'repo.code-workspace'];
  for (const name of [...runs, ...mounts]) {
    assert.equal((await o.openFile(top, { name, bytes })).ok, false, name);
    assert.equal(api.opensFile!(name), false, name);
  }
  assert.deepEqual(opened, []);
  for (const name of ['usage.csv', 'a.sh.pdf', 'sh', 'README']) assert.equal(api.opensFile!(name), true, name);
});

test('an attached file no app opens answers unavailable; a call from elsewhere or with other arguments is refused', async () => {
  const { o, opened } = attached({ err: 'no app' });
  assert.deepEqual(await o.openFile(top, { name: 'x.dat', bytes }), { ok: false, code: 'unavailable', message: 'no app' });
  opened.length = 0;
  const elsewhere: Sender = { senderFrame: { url: 'https://example.com/', parent: null } };
  assert.equal((await o.openFile(elsewhere, { name: 'x.csv', bytes })).ok, false);
  for (const arg of [
    null,
    'x',
    {},
    { name: 'x.csv' },
    { name: '', bytes },
    { name: 'x.csv', bytes: 'text' },
    { name: 'x.csv', bytes, more: 1 },
  ])
    assert.equal((await o.openFile(top, arg)).ok, false);
  assert.deepEqual(opened, []);
});
