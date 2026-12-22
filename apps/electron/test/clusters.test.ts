import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import type { ConnectionState } from '@handline/client';
import { browserSignInCancel, BrowserSignInCancelled } from '#src/browser-signin.ts';
import { Clusters, engineHome, type ClusterDeps, type Engine, type MasterLink } from '#src/clusters.ts';
import { engineCmd } from '#src/engine-cmd.ts';
import type { Settings } from '#src/mode.ts';
import type { Joined } from '#src/joined.ts';
import type { OwnJoin } from '#src/own-join.ts';

const roots: string[] = [];
after(() => roots.forEach((d) => fs.rmSync(d, { recursive: true, force: true })));
const FP = 'ab'.repeat(32);
const LINK = `handline://pair?host=mac.local%3A7443&code=c0de&fp=${FP}`;
const INVITE = 'https://handline.dev/join/tk1#from=Sam&cluster=Misty+Lake&as=https%3A%2F%2Faccounts.test';

/** A Mac with its own home, the settings file, and fakes for hl, the engines and the masters. */
function world() {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'clusters-'));
  roots.push(root);
  let kept: Settings = { openAtLogin: true };
  const joinedHomes = new Map<string, Joined>();
  const engines: (Engine & { home: string; port: number | undefined; closed: boolean; finishStart: () => void; turned: () => void })[] = [];
  const promoted: string[] = [];
  let ports = 50100;
  let handover: Promise<void> = Promise.resolve();
  let slow = false;
  const links: (MasterLink & { calls: unknown[]; set: (s: ConnectionState) => void; current: () => Joined; relay: () => string | null })[] =
    [];
  let refuse = '';
  const removed = new Map<string, string[]>();
  const notes: string[] = [];
  const signIns: { home: string; code?: string }[] = [];
  const finished: boolean[] = [];
  const membershipsLeft: string[] = [];
  let codes = 0;
  const d: ClusterDeps = {
    home: path.join(root, 'home'),
    file: { read: () => structuredClone(kept), write: (s) => void (kept = structuredClone(s)) },
    masterNode: async () => 'n-master', // every link here reaches the same master, by whatever address
    signIn: async (link, home, got) => {
      if (refuse) throw new Error(refuse);
      assert.equal(link, INVITE);
      signIns.push({ home, code: got && `${got.code} ${got.verifier}` });
      return 'mina.k@example.com';
    },
    browserCode: async (server, provider) => ({
      code: `${server}|${provider}|${++codes}`,
      verifier: 'v',
      finish: (ok) => void finished.push(ok),
    }),
    leaveMembership: async (home) => void membershipsLeft.push(home),
    logoutLocalAccounts: async (home) => {
      assert.ok(fs.existsSync(home), 'logout runs while the engine home still exists');
      assert.equal(engines.find((engine) => engine.home === home)?.state ?? 'stopped', 'stopped');
    },
    join: async (link, home, name) => {
      if (refuse) throw new Error(refuse);
      assert.equal(link, name === undefined ? LINK : INVITE);
      joinedHomes.set(home, {
        master: { host: 'mac.local:7443', fingerprint: FP, token: 'tok', device: 'dev1' },
        floor: null,
        doors: [{ addr: '10.0.0.2:7443', fp: FP }],
      });
      const store = path.join(root, 'store', path.basename(home));
      fs.mkdirSync(store, { recursive: true });
    },
    joined: (home, port) => {
      const j = joinedHomes.get(home) ?? null;
      // Made the master: reached at its own door, with the token it joined with (ledOf).
      return j && promoted.includes(home) ? { ...j, master: { ...j.master, host: `127.0.0.1:${port}`, fingerprint: null }, led: true } : j;
    },
    port: async () => ports++,
    promote: async (home) => {
      if (!joinedHomes.has(home)) throw new Error('this machine keeps no copy of the board');
      await handover;
      promoted.push(home);
      return { number: 2, handed_over: false };
    },
    store: (home) => path.join(root, 'store', path.basename(home)),
    removed: (home) => (removed.has(home) ? { kept: removed.get(home)!, cluster: '' } : null),
    note: (text) => void notes.push(text),
    engine: (home, port) => {
      let begun: () => void = () => undefined;
      const e = {
        home,
        port,
        state: 'stopped',
        reason: '',
        closed: false,
        // A start ends when the test lets it (slowStart), as a daemon that takes its time to answer.
        start: () => (slow ? new Promise<void>((r) => (begun = r)) : Promise.resolve()).then(() => void (e.state = 'running')),
        stop: async () => void (e.state = 'stopped'),
        close: () => void (e.closed = true),
        finishStart: () => begun(),
        onChange: (f: () => void) => void (e.turned = f),
        turned: () => {},
      };
      engines.push(e);
      return e;
    },
    link: (current, relay) => {
      const fns: ((s: ConnectionState) => void)[] = [];
      current(); // as the real one reads the token when it is made
      const l = {
        current,
        relay,
        state: 'connecting' as ConnectionState,
        hello: null as MasterLink['hello'],
        calls: [] as unknown[],
        start: async () => {
          l.set('open');
          return l.hello!;
        },
        close: () => void (l.state = 'closed'),
        call: (async (method: string, params: unknown) => void l.calls.push([method, params])) as MasterLink['call'],
        onState: (f: (s: ConnectionState) => void) => {
          fns.push(f);
          return () => undefined;
        },
        subscribe: async () => undefined,
        onEvent: () => () => undefined,
        onGap: () => () => undefined,
        set: (s: ConnectionState) => {
          l.state = s;
          if (s === 'open')
            l.hello = {
              capabilities: { cluster_name: 'Blue Harbor', master: { node: 'n-master', number: 1 } },
            } as unknown as MasterLink['hello'];
          fns.forEach((f) => f(s));
        },
      };
      links.push(l);
      return l;
    },
    changed: () => undefined,
  };
  return {
    d,
    signIns,
    finished,
    membershipsLeft,
    kept: () => kept,
    engines,
    links,
    refuse: (why: string) => (refuse = why),
    markRemoved: (home: string, kept: string[] = []) => removed.set(home, kept),
    notes,
    slowStart: () => (slow = true),
    slowHandover: () => {
      let done: () => void = () => undefined;
      handover = new Promise<void>((ok) => (done = ok));
      return () => done();
    },
  };
}

const settle = () => new Promise((r) => setImmediate(r));

test('a join keeps the cluster, starts its engine on a home of its own and names it as its master does', async () => {
  const w = world();
  const c = new Clusters(w.d);
  const got = await c.join({ link: LINK });
  await settle();
  const home = engineHome(w.d.home, got.id);
  assert.equal(path.dirname(home), `${w.d.home}-clusters`);
  assert.deepEqual(
    w.engines.map((e) => [e.home, e.state]),
    [[home, 'running']],
  );
  assert.deepEqual(c.list(), [
    {
      id: got.id,
      name: 'Blue Harbor',
      daemon: 'wss://mac.local:7443/rpc',
      relay: 'ws://127.0.0.1:50100/rpc',
      token: 'tok',
      reachable: true,
      master: false,
    },
  ]);
  assert.deepEqual(w.kept().clusters, [{ id: got.id, name: 'Blue Harbor', port: 50100 }]);
  assert.equal(w.engines[0].port, 50100);
  assert.deepEqual(c.doors(), [
    { addr: 'mac.local:7443', fp: FP },
    { addr: '10.0.0.2:7443', fp: FP },
    { addr: '127.0.0.1:50100', fp: '' },
  ]);
  assert.equal(w.links[0].relay(), '127.0.0.1:50100');
  let told = 0;
  w.d.changed = () => void told++;
  (w.engines[0] as { state: string }).state = 'failed';
  w.engines[0].turned();
  assert.equal(told, 1, 'the page hears that the engine stopped');
  assert.equal(w.links[0].relay(), null);
  assert.equal(c.list()[0].relay, undefined, 'no relay door while the engine does not run');
  assert.equal(c.engine(got.id)?.relay, null);
  w.links[0].set('reconnecting');
  assert.equal(c.list()[0].reachable, false);
});

test('a join to a master this Mac joined already, by another address and without its certificate, is refused before anything is made', async () => {
  const w = world();
  const c = new Clusters(w.d);
  await c.join({ link: LINK });
  await settle();
  const tailnet = 'handline://pair?host=mac.tail1.ts.net%3A7443&code=c0de';
  await assert.rejects(c.join({ link: tailnet }), /^Error: This Mac is already in Blue Harbor$/);
  assert.equal(fs.readdirSync(`${w.d.home}-clusters`).length, 1);
  assert.equal(w.engines.length, 1);
  assert.equal(w.kept().clusters?.length, 1);
});

test("the first join takes this Mac's own home, the page's own cluster; a master it joined is refused; past it an engine is made", async () => {
  const w = world();
  let own: Joined | null = null;
  const asked: string[] = [];
  const join = {
    takes: async () => !own,
    join: async (link: string) => {
      asked.push(`join ${link}`);
      own = {
        master: { host: 'mac.local:7443', fingerprint: FP, token: 'tok', device: 'dev1' },
        floor: { node: 'n-master', number: 1 },
        doors: [],
      };
      return own;
    },
    leave: async () => void asked.push('leave'),
  } as unknown as OwnJoin;
  const c = new Clusters({
    ...w.d,
    own: {
      join,
      joined: () => own,
      obeys: (_host, node) => !!own && own.floor?.node === node,
      client: () => ({ call: async () => ({}) }) as never,
    },
  });
  const [first, twice] = await Promise.allSettled([c.join({ link: LINK }), c.join({ link: LINK })]); // one at a time
  assert.match(String(twice.status === 'rejected' && twice.reason), /already in/);
  const got = first.status === 'fulfilled' ? first.value : null;
  assert.deepEqual(got, {
    id: '',
    name: 'mac.local:7443',
    daemon: 'wss://mac.local:7443/rpc',
    token: 'tok',
    reachable: false,
    master: false,
  });
  assert.deepEqual([w.engines.length, c.list(), asked], [0, [], [`join ${LINK}`]]);
  assert.deepEqual(c.doors()[0], { addr: 'mac.local:7443', fp: FP });
  await assert.rejects(c.join({ link: LINK }), /^Error: This Mac is already in mac.local:7443$/);
  await c.leave('');
  assert.deepEqual(asked.at(-1), 'leave');
  own = { ...own!, floor: { node: 'n-other', number: 1 } };
  const engine = await c.join({ link: LINK });
  assert.notEqual(engine.id, '');
  assert.equal(w.engines.length, 1);
});

test('a refused join leaves nothing behind; a bad link is refused before anything is made', async () => {
  const w = world();
  const c = new Clusters(w.d);
  w.refuse('the code is not valid');
  await assert.rejects(c.join({ link: LINK }), /the code is not valid/);
  await assert.rejects(c.join({ link: 'https://example.com' }));
  assert.deepEqual(fs.existsSync(`${w.d.home}-clusters`) ? fs.readdirSync(`${w.d.home}-clusters`) : [], []);
  assert.equal(w.kept().clusters, undefined);
  assert.deepEqual(c.list(), []);
});

test('leave sets this Mac Off there, revokes its device, stops the engine and removes its home and store', async () => {
  const w = world();
  const c = new Clusters(w.d);
  const { id } = await c.join({ link: LINK });
  await settle();
  const home = engineHome(w.d.home, id);
  fs.writeFileSync(path.join(home, 'node_id'), 'n-mac\n');
  await c.leave(id);
  assert.deepEqual(w.links[0].calls, [
    ['setting.set', { key: 'on', device: 'n-mac', value: false, request_id: `leave-off-${id}` }],
    ['device.revoke', { device: 'dev1', request_id: `leave-revoke-${id}` }],
  ]);
  assert.deepEqual(w.membershipsLeft, [], 'a link join has no membership to end');
  assert.equal(w.engines[0].state, 'stopped');
  assert.equal(w.engines[0].closed, true);
  assert.equal(fs.existsSync(home), false);
  assert.equal(fs.existsSync(w.d.store(home)), false);
  assert.deepEqual(w.kept().clusters, []);
  assert.deepEqual(c.list(), []);
  await assert.rejects(c.leave(id), /not joined/);
});

test('leave keeps the engine home when a vendor logout fails and can retry', async () => {
  const w = world();
  const logout = w.d.logoutLocalAccounts;
  w.d.logoutLocalAccounts = async () => {
    throw new Error('logout failed');
  };
  const c = new Clusters(w.d);
  const { id } = await c.join({ link: LINK });
  const home = engineHome(w.d.home, id);
  await assert.rejects(c.leave(id), /logout failed/);
  assert.equal(fs.existsSync(home), true);
  assert.equal(fs.existsSync(w.d.store(home)), true);
  assert.equal(w.kept().clusters?.length, 1);
  w.d.logoutLocalAccounts = logout;
  await c.leave(id);
  assert.equal(fs.existsSync(home), false);
  assert.deepEqual(w.kept().clusters, []);
});

test('a Leave while the engine still starts waits for it, then stops it; a master that refuses does not keep this Mac', async () => {
  const w = world();
  w.slowStart();
  const c = new Clusters(w.d);
  const { id } = await c.join({ link: LINK });
  await settle();
  w.links[0].call = async () => {
    throw new Error('refused');
  };
  const leaving = c.leave(id);
  assert.deepEqual(c.list(), []); // gone at once: a second Leave finds nothing
  await assert.rejects(c.leave(id), /not joined/);
  w.engines[0].finishStart();
  await leaving;
  assert.equal(w.engines[0].state, 'stopped');
  assert.deepEqual(w.kept().clusters, []);
});

test('a revoke that ends the connection before it answers does not hold Leave up', async () => {
  const w = world();
  const c = new Clusters(w.d);
  const { id } = await c.join({ link: LINK });
  await settle();
  const l = w.links[0];
  let fail: (e: Error) => void = () => undefined;
  const close = l.close;
  l.close = () => {
    close();
    return fail(new Error('client closed'));
  };
  l.call = (async (method: string) => {
    if (method !== 'device.revoke') return;
    // The master drops this device's connection with the revoke; the client keeps the call for a reconnect.
    setImmediate(() => l.set('reconnecting'));
    return new Promise((_, no) => (fail = no));
  }) as MasterLink['call'];
  await c.leave(id);
  assert.equal(w.engines[0].state, 'stopped');
  assert.deepEqual(w.kept().clusters, []);
});

test('a cluster whose master no longer knows this Mac is dropped: engine stopped, home removed unless it holds work not pushed', async () => {
  const w = world();
  let masters = 0;
  w.d.masterNode = async () => `n-master-${masters++}`; // two clusters, two masters: a Mac joins one master once
  const c = new Clusters(w.d);
  const { id } = await c.join({ link: LINK });
  const kept = await c.join({ link: LINK });
  await settle();
  const home = engineHome(w.d.home, id);
  await c.dropRemoved();
  assert.equal(c.list().length, 2);
  w.markRemoved(home);
  w.markRemoved(engineHome(w.d.home, kept.id), ['/w/bob']);
  await c.dropRemoved();
  assert.deepEqual(c.list(), []);
  assert.deepEqual(w.notes.splice(0), ['Removed from Blue Harbor', 'Removed from Blue Harbor · 1 unpushed worktree kept']);
  assert.deepEqual(
    w.engines.map((e) => [e.state, e.closed]),
    [
      ['stopped', true],
      ['stopped', true],
    ],
  );
  assert.equal(fs.existsSync(home), false);
  assert.equal(fs.existsSync(w.d.store(home)), false);
  assert.equal(fs.existsSync(engineHome(w.d.home, kept.id)), true);
  assert.deepEqual(w.kept().clusters, []);
  // Still kept at a launch (the app quit first): dropped there, its engine not started.
  w.d.file.write({ ...w.kept(), clusters: [{ id: kept.id, name: 'Blue Harbor', port: 50101 }] });
  await new Clusters(w.d).start();
  assert.deepEqual(w.notes, ['Removed from Blue Harbor · 1 unpushed worktree kept']);
  assert.equal(w.engines.length, 2);
  assert.deepEqual(w.kept().clusters, []);
});

test('a master that does not answer does not keep this Mac in its cluster', async () => {
  const w = world();
  const c = new Clusters(w.d);
  const { id } = await c.join({ link: LINK });
  await settle();
  w.links[0].set('reconnecting');
  await c.leave(id);
  assert.deepEqual(w.links[0].calls, []);
  assert.deepEqual(c.list(), []);
});

test('after a restart each kept cluster comes back with its engine; one whose home joined nothing is dropped', async () => {
  const w = world();
  const first = new Clusters(w.d);
  const { id } = await first.join({ link: LINK });
  await settle();
  w.d.file.write({
    ...w.kept(),
    clusters: [
      { id, name: 'Blue Harbor' },
      { id: '0000ffff', name: 'Gone', port: 50200 },
    ],
  });
  const again = new Clusters(w.d);
  await again.start();
  await settle();
  assert.deepEqual(
    again.list().map((x) => [x.id, x.name, x.reachable]),
    [[id, 'Blue Harbor', true]],
  );
  assert.deepEqual(
    w.engines.map((e) => e.state),
    ['running', 'running'],
  );
  // Kept without a port (joined before engines listened): it gets one, and its engine listens there.
  assert.deepEqual(w.kept().clusters, [{ id, name: 'Blue Harbor', port: 50101 }]);
  assert.equal(w.engines[1].port, 50101);
});

test("Make this Mac the master makes the cluster's engine its master: reached at its own door, kept as it, and not left", async () => {
  const w = world();
  const c = new Clusters(w.d);
  const { id } = await c.join({ link: LINK });
  await settle();
  assert.deepEqual(await c.promote(id), { number: 2, handed_over: false });
  const [got] = c.list();
  assert.equal(got.master, true);
  assert.equal(got.daemon, 'ws://127.0.0.1:50100/rpc');
  assert.equal(got.relay, undefined);
  assert.equal(got.token, 'tok');
  assert.equal(w.links[0].current().master.host, '127.0.0.1:50100'); // the next connect goes to it
  assert.deepEqual(c.doors()[0], { addr: '127.0.0.1:50100', fp: '' });
  await assert.rejects(c.promote(id), /main computer already/);
  await assert.rejects(c.leave(id), /make another of its devices main first/);
  assert.equal(w.engines[0].state, 'running');
  const again = new Clusters(w.d); // after a restart it is still this cluster's master
  await again.start();
  await settle();
  assert.equal(again.list()[0].master, true);
  await assert.rejects(c.promote('0000ffff'), /not joined/);
});

test('while this Mac is being made the master, Leave and a second promote are refused', async () => {
  const w = world();
  const c = new Clusters(w.d);
  const { id } = await c.join({ link: LINK });
  await settle();
  const finish = w.slowHandover();
  const promoting = c.promote(id);
  await assert.rejects(c.leave(id), /being made/);
  await assert.rejects(c.promote(id), /being made/);
  finish();
  await promoting;
  assert.equal(c.list()[0].master, true);
});

test("an engine logs in with this Mac's own account folders, listens where this Mac's daemon does, on its own port, and serves the addresses chosen in this Mac's own home", () => {
  const o = { env: () => undefined, root: '/app', home: '/u/.handline-clusters/abcd0123', ownHome: '/u/.handline' };
  const cmd = engineCmd({ ...o, listen: '100.64.0.2:50100' }, '/usr/bin');
  assert.equal(cmd.file, '/app/go/handlined');
  assert.deepEqual(cmd.args, ['-home', o.home, '-listen', '100.64.0.2:50100', '-addresses-home', '/u/.handline']);
  assert.equal(cmd.env!.HANDLINE_HOME, o.home);
  assert.equal(cmd.env!.HANDLINE_ACCOUNTS_HOME, '/u/.handline');
  assert.deepEqual(engineCmd({ ...o, listen: undefined }, '/usr/bin').args, ['-home', o.home]); // kept without a port: no door
});

test("each engine's home says what this app runs, has ready, reads and is installing, and gives back what its master asks of it", async () => {
  const w = world();
  const c = new Clusters(w.d);
  c.tellApp({ version: '0.1.16', ready: '', channel: 'stable', own: 'stable' });
  const { id } = await c.join({ link: LINK });
  const home = engineHome(w.d.home, id);
  const appJson = path.join(home, 'app.json');
  const app = () => JSON.parse(fs.readFileSync(appJson, 'utf8'));
  assert.deepEqual(app(), { version: '0.1.16', ready: '', channel: 'stable', own: 'stable' }); // a join after the app said it
  c.tellApp({ version: '0.1.16', ready: '0.1.17', channel: 'nightly', own: 'stable' });
  assert.deepEqual(app(), { version: '0.1.16', ready: '0.1.17', channel: 'nightly', own: 'stable' });
  const update = { phase: 'downloading', fraction: 0.4 } as const;
  c.tellApp({ version: '0.1.16', ready: '', channel: 'nightly', own: 'stable', update });
  assert.deepEqual(app(), { version: '0.1.16', ready: '', channel: 'nightly', own: 'stable', update }, 'an update under way goes up too');
  assert.equal(c.masterAsk(), null);
  const asked = { version: '0.1.17', install: 'idle' };
  fs.writeFileSync(path.join(home, 'app-update.json'), JSON.stringify(asked));
  assert.deepEqual(c.masterAsk()?.ask, asked);
  fs.writeFileSync(path.join(home, 'app-update.json'), JSON.stringify({ version: '0.1.17', install: 'soon' }));
  assert.deepEqual(c.masterAsk()?.ask, { version: '0.1.17', install: '' });
  fs.writeFileSync(path.join(home, 'app-update.json'), '{nope');
  assert.equal(c.masterAsk(), null);
});

test("the own home, once joined, says what this app runs and gives back what its master asks, with the shell's own connection", async () => {
  const w = world();
  fs.mkdirSync(w.d.home, { recursive: true });
  let own: Joined | null = null;
  const join = {
    takes: async () => !own,
    join: async () => {
      own = { master: { host: 'mac.local:7443', fingerprint: FP, token: 'tok', device: 'dev1' }, floor: null, doors: [] };
      return own;
    },
    leave: async () => void (own = null),
  } as unknown as OwnJoin;
  const client = { call: async () => ({}) } as unknown as Pick<MasterLink, 'call'>;
  const c = new Clusters({ ...w.d, own: { join, joined: () => own, obeys: () => false, client: () => client } });
  const appJson = path.join(w.d.home, 'app.json');
  c.tellApp({ version: '0.1.16', ready: '', channel: 'stable', own: 'stable' });
  assert.equal(fs.existsSync(appJson), false); // not joined: its daemon is a master, which reads none
  await c.join({ link: LINK });
  assert.equal(w.engines.length, 0);
  const app = () => JSON.parse(fs.readFileSync(appJson, 'utf8'));
  assert.deepEqual(app(), { version: '0.1.16', ready: '', channel: 'stable', own: 'stable' }); // a join after the app said it
  c.tellApp({ version: '0.1.16', ready: '0.1.17', channel: 'stable', own: 'stable' });
  assert.deepEqual(app(), { version: '0.1.16', ready: '0.1.17', channel: 'stable', own: 'stable' });
  assert.equal(c.masterAsk(), null);
  const asked = { version: '0.1.17', install: 'now' };
  fs.writeFileSync(path.join(w.d.home, 'app-update.json'), JSON.stringify(asked));
  const m = c.masterAsk();
  assert.deepEqual(m?.ask, asked);
  assert.equal(m?.link, client);
  await c.leave('');
  assert.deepEqual([fs.existsSync(appJson), c.masterAsk()], [false, null]);
  fs.writeFileSync(path.join(w.d.home, 'app-update.json'), JSON.stringify(asked)); // a runner that outlived the leave kept one
  await c.join({ link: LINK });
  assert.equal(c.masterAsk(), null); // the last master's ask is not the new one's
  assert.deepEqual(app(), { version: '0.1.16', ready: '0.1.17', channel: 'stable', own: 'stable' });
});

test("an invite signs in on a home of its own, found again by its ticket, and joins there with the name, never on this Mac's own home", async () => {
  const w = world();
  const c = new Clusters(w.d);
  assert.equal(await c.signInInvite(INVITE), '', 'nothing kept and no provider: nothing is made');
  assert.equal(w.signIns.length, 0);
  await assert.rejects(c.join({ link: INVITE, name: 'Mina K' }), /Sign in first/);
  const [a, b] = await Promise.all([c.signInInvite(INVITE, 'github'), c.signInInvite(INVITE, 'google')]);
  assert.deepEqual([a, b], ['mina.k@example.com', 'mina.k@example.com']);
  assert.equal(w.signIns.length, 1, 'a second press waits on the sign-in under way');
  await assert.rejects(c.join({ link: INVITE }), /Name needed/);
  const home = w.signIns[0].home;
  assert.equal(path.dirname(home), `${w.d.home}-clusters`);
  assert.equal(w.signIns[0].code, 'https://accounts.test|github|1 v');
  assert.deepEqual(w.finished, [true], 'the browser is told the code signed in');
  assert.equal(await c.signInInvite(INVITE), 'mina.k@example.com', 'the sheet opened again finds the kept sign-in');
  assert.deepEqual(w.signIns[1], { home, code: undefined });
  const checkKept = w.d.signIn;
  w.d.signIn = async () => {
    throw new Error('the kept sign-in could not be checked');
  };
  const waiting = c.signInInvite(INVITE, 'github');
  browserSignInCancel();
  await assert.rejects(waiting, BrowserSignInCancelled);
  assert.equal(fs.existsSync(home), true);
  w.d.signIn = checkKept;
  const got = await c.join({ link: INVITE, name: 'Mina K' });
  assert.equal(engineHome(w.d.home, got.id), home);
  assert.deepEqual(
    w.kept().clusters?.map((k) => k.id),
    [got.id],
  );
  await assert.rejects(c.signInInvite(INVITE, 'google'), /already in that cluster/);
});

test('leaving a cluster joined by an invite takes the person out at its master and ends their membership from here', async () => {
  const w = world();
  const c = new Clusters(w.d);
  await c.signInInvite(INVITE, 'google');
  const got = await c.join({ link: INVITE, name: 'Mina K' });
  await settle();
  const home = engineHome(w.d.home, got.id);
  assert.equal(w.kept().clusters?.[0]?.invited, true);
  await c.leave(got.id);
  assert.deepEqual(w.links[0].calls, [['person.leave', { request_id: `leave-person-${got.id}` }]]);
  assert.deepEqual(w.membershipsLeft, [home]);
  assert.equal(fs.existsSync(home), false);
});

test('a refused invite sign-in leaves no home behind', async () => {
  const w = world();
  const c = new Clusters(w.d);
  w.refuse('invalid_invite');
  await assert.rejects(c.signInInvite(INVITE, 'google'), /invalid_invite/);
  assert.deepEqual(w.finished, [false], 'the browser is shown the error page');
  assert.equal(fs.existsSync(`${w.d.home}-clusters`) && fs.readdirSync(`${w.d.home}-clusters`).length > 0, false);
});

test('a declined invite drops the sign-in kept for it, and a joined one is left alone', async () => {
  const w = world();
  const c = new Clusters(w.d);
  await c.signInInvite(INVITE, 'google');
  const home = w.signIns[0].home;
  await c.declineInvite(INVITE);
  assert.equal(fs.existsSync(home), false);
  await c.signInInvite(INVITE, 'google');
  const got = await c.join({ link: INVITE, name: 'Mina K' });
  await c.declineInvite(INVITE);
  assert.equal(fs.existsSync(engineHome(w.d.home, got.id)), true);
  await assert.rejects(c.declineInvite('https://example.com/nope'), /not an invite link/);
});
