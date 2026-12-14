import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { RpcError } from '@handline/client';
import type { Joined, Removed } from '#src/joined.ts';
import { OwnJoin, type OwnJoinDeps } from '#src/own-join.ts';

const roots: string[] = [];
after(() => roots.forEach((d) => fs.rmSync(d, { recursive: true, force: true })));

const MASTER: Joined = { master: { host: 'mac.local:7443', fingerprint: null, token: 'tok', device: 'dev1' }, floor: null, doors: [] };

/** This Mac's own home with two workspaces, and a master that keeps what it is asked to make. */
function world(o: { refuse?: string; stays?: boolean } = {}) {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'own-join-'));
  roots.push(home);
  fs.writeFileSync(path.join(home, 'node_id'), 'n-mac\n');
  let joined: Joined | null = null;
  const there: { name: string; machine: string; folders: string[] }[] = [];
  const calls: [string, Record<string, unknown>][] = [];
  const said: string[] = [];
  const notes: string[] = [];
  let mark: Removed | null = null;
  let down = false;
  const pending = path.join(home, 'app', 'join-workspaces.json');
  fs.mkdirSync(path.dirname(pending));
  const d: OwnJoinDeps = {
    home,
    pending,
    joined: () => joined,
    workspaces: async () => [
      { name: 'site', folder: '/src/site' },
      { name: 'app', folder: '/src/app' },
    ],
    leadsOthers: async () => false,
    join: async (_link, h) => {
      assert.equal(h, home);
      if (o.refuse) throw new Error(o.refuse);
      joined = MASTER;
    },
    restart: async () => void said.push('restart'),
    once: async (_j, calls) => {
      if (down) throw new Error('The master does not answer');
      await calls(d.call);
    },
    call: async (method, params) => {
      if (down) throw new RpcError('transport', 'no master answers');
      calls.push([method, params]);
      if (method === 'workspaces.list') return { workspaces: structuredClone(there) };
      if (method === 'workspace.create') {
        if (there.some((t) => t.name === params.name)) throw new RpcError('bad_request', 'name taken', { field: 'name' });
        there.push({ name: (params.name as string) ?? 'derived', machine: params.machine as string, folders: [params.folder as string] });
      }
      return {};
    },
    forget: () => {
      joined = null;
      said.push('forget');
    },
    changed: () => {
      said.push('changed');
      return o.stays !== true;
    },
    clusterName: () => 'Blue Harbor',
    note: (text) => void notes.push(text),
    tell: () => void said.push('tell'),
    removed: () => mark,
    clearRemoved: () => (mark = null),
    log: (line) => void said.push(line),
  };
  return {
    d,
    home,
    pending,
    there,
    calls,
    said,
    notes,
    down: (v: boolean) => (down = v),
    remove: (m: Removed) => (mark = m),
    mark: () => mark,
  };
}

const creates = (w: ReturnType<typeof world>) => w.calls.filter(([m]) => m === 'workspace.create').map(([, p]) => p);

test('the first join takes the own home: its workspaces go to the cluster on this Mac once, and a second run adds nothing', async () => {
  const w = world();
  const j = new OwnJoin(w.d);
  assert.equal(await j.takes(), true);
  await j.join('handline://pair?host=mac.local%3A7443&code=c0de');
  await j.copy();
  assert.deepEqual(w.said.slice(0, 2), ['changed', 'restart']);
  assert.deepEqual(
    creates(w).map((p) => [p.name, p.folder, p.machine]),
    [
      ['site', '/src/site', 'n-mac'],
      ['app', '/src/app', 'n-mac'],
    ],
  );
  assert.equal(fs.existsSync(w.pending), false);
  assert.equal(await j.takes(), false, 'a joined home makes an engine for the next cluster');
  fs.writeFileSync(w.pending, JSON.stringify([{ name: 'site', folder: '/src/site' }]));
  await j.copy();
  assert.equal(creates(w).length, 2, 'a folder the cluster has on this Mac is not added again');
});

test('a quit before the workspaces were added finishes at the next launch, and a name the cluster has gives way', async () => {
  const w = world();
  w.there.push({ name: 'site', machine: 'n-master', folders: ['/srv/site'] });
  w.down(true);
  const j = new OwnJoin(w.d);
  await j.join('link');
  const pending = fs.readFileSync(w.pending, 'utf8');
  assert.deepEqual(JSON.parse(pending), [
    { name: 'site', folder: '/src/site' },
    { name: 'app', folder: '/src/app' },
  ]);
  w.down(false);
  await new OwnJoin(w.d).copy();
  assert.deepEqual(
    creates(w).map((p) => [p.name, p.folder]),
    [
      ['site', '/src/site'],
      [undefined, '/src/site'],
      ['app', '/src/app'],
    ],
  );
  assert.equal(fs.existsSync(w.pending), false);
});

test('a refused join keeps nothing, and a Mac that leads others or joined already makes an engine', async () => {
  const w = world({ refuse: 'the code expired' });
  const j = new OwnJoin(w.d);
  await assert.rejects(j.join('link'), /the code expired/);
  assert.equal(fs.existsSync(w.pending), false);
  assert.deepEqual(w.said, []);
  assert.equal(await new OwnJoin({ ...w.d, leadsOthers: async () => true }).takes(), false);
});

test('leaving: Off and the device revoked at the master, then only the credential goes and the daemon starts again', async () => {
  const w = world();
  const j = new OwnJoin(w.d);
  await j.join('link');
  await j.copy();
  w.said.length = 0;
  w.calls.length = 0;
  await j.leave();
  assert.deepEqual(
    w.calls.map(([m]) => m),
    ['setting.set', 'device.revoke'],
  );
  assert.deepEqual(w.calls[1]?.[1].device, 'dev1');
  assert.deepEqual(w.said, ['forget', 'restart', 'changed']);
  assert.deepEqual(w.notes, ['Joined mac.local:7443', 'Left Blue Harbor']);
  await assert.rejects(j.leave(), /has not joined/);
});

test('a master that does not answer does not keep this Mac: Leave goes on without it', async () => {
  const w = world();
  const j = new OwnJoin(w.d);
  await j.join('link');
  await j.copy();
  w.down(true);
  w.said.length = 0;
  await j.leave();
  assert.deepEqual(w.said, ['forget', 'restart', 'changed']);
});

test('a removal of the own home is said once on the board it lands on, with the worktrees kept, and its mark cleared', async () => {
  const w = world();
  const j = new OwnJoin(w.d);
  j.connected();
  assert.deepEqual(w.notes, []);
  w.remove({ cluster: 'Blue Harbor', kept: ['/w/a', '/w/b'] });
  j.connected();
  assert.deepEqual(w.notes, ['Removed from Blue Harbor · 2 unpushed worktrees kept']);
  assert.equal(w.mark(), null);
  assert.deepEqual(w.said, ['changed', 'changed']);
  j.connected();
  assert.equal(w.notes.length, 1);
});

test('a note whose board does not load again is given to the page shown now', async () => {
  const w = world({ stays: true });
  w.remove({ cluster: '', kept: [] });
  new OwnJoin(w.d).connected();
  assert.deepEqual(w.notes, ['Removed from the cluster']);
  assert.deepEqual(w.said, ['changed', 'tell']);
});
