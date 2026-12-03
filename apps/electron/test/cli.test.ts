import { afterEach, test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { bundleAt } from '#src/bundle.ts';
import { cliState, keepCliLinked, linkCli, type KeepCli } from '#src/cli.ts';

const made: string[] = [];
const scratch = () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hl-cli-'));
  made.push(dir);
  return dir;
};
afterEach(() => {
  for (const dir of made.splice(0)) fs.rmSync(dir, { recursive: true, force: true });
});

test('linking puts hl on the path, moves an old link, and never replaces a real file', () => {
  const dir = path.join(scratch(), 'bin');
  const bundled = path.join(scratch(), 'hl');
  fs.writeFileSync(bundled, '#!/bin/sh\n');
  assert.deepEqual(cliState(bundled, dir), { bundled: true, linked: false, link: path.join(dir, 'hl') });
  linkCli(bundled, dir);
  assert.equal(cliState(bundled, dir).linked, true);
  const moved = path.join(scratch(), 'hl');
  fs.writeFileSync(moved, '');
  linkCli(moved, dir);
  assert.equal(cliState(bundled, dir).linked, false);
  assert.equal(cliState(moved, dir).linked, true);
  fs.unlinkSync(path.join(dir, 'hl'));
  fs.writeFileSync(path.join(dir, 'hl'), 'mine');
  assert.throws(() => linkCli(bundled, dir), /already a file/);
  assert.equal(fs.readFileSync(path.join(dir, 'hl'), 'utf8'), 'mine');
});

test('an app run from a checkout has no hl to link', () => {
  assert.deepEqual(cliState(null, '/x'), { bundled: false, linked: false, link: '/x/hl' });
});

/** An installed app running its own daemon, with `dir/hl` linked to a checkout's hl. */
function installed(): KeepCli {
  const resources = scratch();
  const bundle = bundleAt(resources, { packaged: true })!;
  const dir = path.join(scratch(), 'bin');
  linkCli(path.join(scratch(), 'hl'), dir);
  return { bundle, handlined: bundle.handlined, ownHome: true, daemon: '0.1.270+abc123456789', app: 'abc123456789', dir };
}

test("the bundle's daemon takes a foreign or missing hl link over, once", () => {
  const o = installed();
  assert.match(keepCliLinked(o)!, /^relinked /);
  assert.equal(cliState(o.bundle!.hl, o.dir).linked, true);
  assert.equal(keepCliLinked(o), null);
  fs.unlinkSync(path.join(o.dir, 'hl'));
  assert.match(keepCliLinked(o)!, /^relinked /);
});

test('a dev setup with a daemon of its own keeps its hl', () => {
  const o = installed();
  const dev: Partial<KeepCli>[] = [
    { bundle: null },
    { handlined: '/checkout/go/handlined' },
    { ownHome: false },
    { daemon: null },
    { daemon: 'unknown' },
    { daemon: 'fedcba987654' },
    { app: null },
  ];
  for (const other of dev) assert.equal(keepCliLinked({ ...o, ...other }), null, JSON.stringify(other));
  assert.equal(cliState(o.bundle!.hl, o.dir).linked, false);
});

test('a real file at the link is left, and the line says why', () => {
  const o = installed();
  fs.unlinkSync(path.join(o.dir, 'hl'));
  fs.writeFileSync(path.join(o.dir, 'hl'), 'mine');
  assert.match(keepCliLinked(o)!, /^hl was not relinked: .*already a file/);
  assert.equal(fs.readFileSync(path.join(o.dir, 'hl'), 'utf8'), 'mine');
});
