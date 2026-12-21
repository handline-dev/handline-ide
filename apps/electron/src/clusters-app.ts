// The joined clusters in Electron terms (clusters.ts holds the logic a test drives): each engine kept as owner.ts keeps a daemon,
// `hl device join` run on its home, the shell's connection to each master, and the page's calls.
import { execFile } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { app, ipcMain, shell } from 'electron';
import { DaemonClient } from '@handline/client';
import { unixSocketTransport } from '@handline/client-node';
import { CHANNELS, fromWindow } from '#src/bridge.ts';
import type { ShellCluster } from '@handline/app-core/shared';
import type { VersionInstall } from '#src/pkg-update.ts';
import { Clusters } from '#src/clusters.ts';
import { engineEnv } from '#src/engine-cmd.ts';
import type { UpdateFlow } from '#src/update-flow.ts';
import { Follow } from '#src/pkg-follow.ts';
import { packagedRelease } from '#src/pkg-update-app.ts';
import { versionPage } from '#src/update-channel.ts';
import type { ChannelPick } from '#src/channel-pick.ts';
import type { SettingsFile } from '#src/mode.ts';
import { engineDaemon, readFounderKey, type LoginPath } from '#src/own.ts';
import { freePort } from '#src/free-port.ts';
import { protectedDir } from '#src/pair.ts';
import { joinedOf, ledOf, masterNodeAt, masterTransport, removedOf } from '#src/joined.ts';
import { ownJoinApp, type OwnAround } from '#src/own-join-app.ts';
import { ShellNotes } from '#src/notes.ts';
import { keepMachines } from '#src/preview.ts';
import { browserSignIn, type BrowserCode } from '#src/browser-signin.ts';
import { ClusterCalls } from '#src/cluster-calls.ts';
import { updatingOf } from '#src/app-state.ts';
import { ownServer, signedInAs } from '#src/invite.ts';
import { fakeAccount, serveAccount } from '#src/account-app.ts';

/** `hl device <args>` on an engine's home (join, the one way a machine joins a master, or leave): what it printed; rejects with what hl
 * said. */
const hlDevice = (hl: string, at: { home: string; timeout?: number; path?: string }, args: string[]): Promise<string> =>
  new Promise((resolve, reject) =>
    execFile(
      hl,
      ['device', ...args],
      { env: engineEnv(at.home, at.path), timeout: at.timeout ?? 30_000, encoding: 'utf8' },
      (err, out, errOut) =>
        err
          ? reject(
              new Error(
                (errOut || err.message)
                  .trim()
                  .split('\n')
                  .pop()!
                  .replace(/^(?:join|sign-in|leave) refused: /, ''),
              ),
            )
          : resolve(out),
    ),
  );

/** hl's joins on an engine's home: a link's, an invite's as a named person, and an invite's sign-in alone (the email it printed); and the
 * leave of an invite's membership, which asks the account server again for up to a minute. */
const hlJoins = (hl: string) => ({
  join: (link: string, home: string, name?: string) =>
    hlDevice(hl, { home }, ['join', link, ...(name ? ['--name', name] : [])]).then(() => undefined),
  signIn: async (link: string, home: string, got?: BrowserCode) => {
    const code = got ? ['--code', got.code, '--code-verifier', got.verifier] : [];
    const email = signedInAs(await hlDevice(hl, { home }, ['join', link, '--sign-in-only', ...code]));
    if (!email) throw new Error('the sign-in named no account');
    return email;
  },
  leave: (home: string) => hlDevice(hl, { home, timeout: 90_000 }, ['leave']).then(() => undefined),
});

/** node.promote on an engine's socket, as its founder: the engine starts again as master once it has answered. */
async function promoteEngine(home: string): Promise<{ number: number; handed_over: boolean }> {
  const c = new DaemonClient({
    client: 'electron',
    connect: (s) => unixSocketTransport(path.join(home, 'daemon.sock'), s),
    key: () => readFounderKey(home),
    reconnect: false,
  });
  try {
    await c.start();
    return await c.call('node.promote', {});
  } finally {
    c.close();
  }
}

export function serveClusters(o: {
  origin: string;
  /** This Mac's own home. */
  home: string;
  /** The host this Mac's daemon listens on: each engine listens there on a port of its own. */
  listenHost: string;
  settings: SettingsFile;
  /** The hl this app carries (a checkout's go/hl). */
  hl: string;
  env: (k: string) => string | undefined;
  root: string;
  loginPath: () => Promise<LoginPath>;
  send: (v: unknown) => void;
  /** This app's version, its update, and whether a Handline window is open: a master has it install its release. */
  app: AppAround;
  /** This Mac's own daemon, for a join that takes its home. */
  own: OwnAround;
  /** Asks the page shown now to take the shell's notes. */
  tellNotes: () => void;
}): { clusters: Clusters; follow: Follow; resumeAccount: () => void } {
  const notes = new ShellNotes(o.tellNotes);
  ipcMain.handle(CHANNELS.takeNotes, (e) =>
    fromWindow(e, o.origin) ? { ok: true, notes: notes.take() } : { ok: false, code: 'bad_request', message: 'not from the app window' },
  );
  const hl = hlJoins(o.hl);
  const own = ownJoinApp({ home: o.home, join: (link, home) => hl.join(link, home), own: o.own, notes });
  const note = (text: string) => {
    notes.keep(text);
    notes.tell();
  };
  const listed = () => [...own.listed(), ...clusters.list()]; // the page's own cluster first, '' when its home joined one
  const clusters: Clusters = new Clusters({
    own,
    home: o.home,
    file: o.settings,
    masterNode: (link) => {
      const u = new URL(link);
      return masterNodeAt(u.searchParams.get('host') ?? '', u.searchParams.get('fp') ?? '');
    },
    join: hl.join,
    signIn: hl.signIn,
    leaveMembership: hl.leave,
    logoutLocalAccounts: async (home) => {
      const login = await o.loginPath();
      await hlDevice(o.hl, { home, timeout: 300_000, path: login.path }, ['logout-local-accounts']);
    },
    browserCode: (server, provider, wait) => browserSignIn({ server, provider, open: (url) => shell.openExternal(url), wait }),
    joined: (home, port) => joinedOf(os.homedir(), home) ?? (port ? ledOf(os.homedir(), home, `127.0.0.1:${port}`) : null),
    store: (home) => protectedDir(os.homedir(), home),
    removed: (home) => removedOf(os.homedir(), home),
    note,
    engine: (home, port) =>
      engineDaemon({
        env: o.env,
        root: o.root,
        home,
        listen: port ? `${o.listenHost}:${port}` : undefined,
        ownHome: o.home,
        loginPath: o.loginPath,
      }),
    // The token stays the same as the master moves: the engine made the master keeps the one it joined with as its own device's.
    link: (current, relay) =>
      new DaemonClient({ client: 'electron', connect: (s) => masterTransport(current(), relay)(s), token: current().master.token }),
    port: freePort,
    promote: promoteEngine,
    changed: () => {
      o.send(listed());
      keepMachines(new Set(clusters.list().map((c) => c.id)));
    },
  });
  // tools/app.mjs --fake: the clusters its second fake daemon stands for, listed as joined; Leave drops one, a join adds one.
  const fake = o.env('FAKE_CLUSTERS');
  let fakes: ShellCluster[] = fake ? (JSON.parse(fake) as ShellCluster[]) : [];
  const calls = new ClusterCalls(
    o.origin,
    fake
      ? {
          list: () => fakes,
          // A join lists one more cluster on the same fake master, so the join's last step shows as it does after a real one.
          join: async () => {
            if (!fakes[0]) throw new Error('the test app joins only beside a fake cluster');
            const c = { ...fakes[0], id: randomBytes(4).toString('hex'), name: 'Studio', master: false };
            fakes = [...fakes, c];
            o.send(fakes);
            return c;
          },
          // The fake sign-in answers as a browser sign-in would, after a moment; a fresh sheet starts signed out.
          signIn: async (_link, provider) => {
            if (!provider) return '';
            await new Promise((r) => setTimeout(r, 600));
            return 'mina.k@example.com';
          },
          browserCode: async () => {
            await new Promise((r) => setTimeout(r, 600));
            return { code: 'fake-code', verifier: 'fake-verifier', finish: () => undefined };
          },
          decline: async () => {},
          leave: async (id) => {
            const gone = fakes.find((c) => c.id === id);
            if (gone) note(`Left ${gone.name}`);
            fakes = fakes.filter((c) => c.id !== id);
            o.send(fakes);
          },
          promote: () => Promise.reject(new Error('the test app moves no main computer')),
        }
      : {
          list: listed,
          join: (i) => clusters.join(i),
          signIn: (link, provider) => clusters.signInInvite(link, provider),
          browserCode: (provider) =>
            browserSignIn({ server: ownServer(process.env.HANDLINE_ACCOUNT_SERVER), provider, open: (url) => shell.openExternal(url) }),
          decline: (link) => clusters.declineInvite(link),
          leave: (id) => clusters.leave(id),
          promote: (id) => clusters.promote(id),
        },
  );
  bindClusterCalls(calls);
  const addFake = (cluster: ShellCluster) => {
    fakes = [...fakes, cluster];
    o.send(fakes);
  };
  const resumeAccount = accountForClusters(o, { clusters, listed, fake: fake ? fakeAccount(() => fakes, addFake) : undefined });
  setInterval(() => void clusters.dropRemoved(), REMOVED_MS).unref();
  return { clusters, follow: serveAppUpdate(clusters, o.app), resumeAccount };
}

function bindClusterCalls(calls: ClusterCalls): void {
  ipcMain.handle(CHANNELS.clusters, (e) => calls.list(e));
  ipcMain.handle(CHANNELS.joinCluster, (e, arg) => calls.join(e, arg));
  ipcMain.handle(CHANNELS.inviteSignIn, (e, arg) => calls.signIn(e, arg));
  ipcMain.handle(CHANNELS.browserSignIn, (e, arg) => calls.browserCode(e, arg));
  ipcMain.handle(CHANNELS.browserSignInCancel, (e) => calls.browserCancel(e));
  ipcMain.handle(CHANNELS.browserSignInDone, (e, arg) => calls.browserDone(e, arg));
  ipcMain.handle(CHANNELS.inviteDecline, (e, arg) => calls.decline(e, arg));
  ipcMain.handle(CHANNELS.leaveCluster, (e, arg) => calls.leave(e, arg));
  ipcMain.handle(CHANNELS.promoteCluster, (e, arg) => calls.promote(e, arg));
}

function accountForClusters(
  o: { hl: string; home: string; origin: string; settings: SettingsFile },
  { clusters, listed, fake }: { clusters: Clusters; listed: () => ShellCluster[]; fake: ReturnType<typeof fakeAccount> | undefined },
) {
  return serveAccount({
    hl: o.hl,
    home: o.home,
    origin: o.origin,
    server: ownServer(process.env.HANDLINE_ACCOUNT_SERVER),
    file: o.settings,
    listed,
    adopt: (id) => clusters.adoptAccountTeam(id),
    openOwner: (open) => clusters.openAccountOwner(open),
    ...(fake ? { fake } : {}),
  });
}

const keptPath = () => path.join(app.getPath('userData'), 'updating-to');

/** One version kept in a file across a restart; '' when there is none. */
const keptFile = (file: string) => ({
  read: () => {
    try {
      return fs.readFileSync(file, 'utf8').trim();
    } catch {
      return '';
    }
  },
  write: (version: string) => (version ? fs.writeFileSync(file, version) : fs.rmSync(file, { force: true })),
});

/** Each runner home tells its master what this app runs, has ready, reads and is installing, again at each heartbeat for a home that became a runner
 * meanwhile; while a master asks (node.heartbeat's app_update), this app follows it. Quitting says nothing is ready and no channel. */
function serveAppUpdate(clusters: Clusters, a: AppAround): Follow {
  const tell = () => {
    const own = a.channel.own ?? '';
    const update = updatingOf(a.flow.view);
    clusters.tellApp({
      version: a.version,
      ready: a.flow.readyVersion,
      channel: a.channel.inUse() ?? '',
      own,
      ...(update ? { update } : {}),
    });
  };
  a.flow.onChange(tell);
  a.channel.onChange(tell);
  tell();
  app.on('will-quit', () => clusters.tellApp({ version: a.version, ready: '', channel: '', own: '' }));
  const repo = packagedRelease(app.getAppPath())?.repo;
  const follow = new Follow({
    current: a.version,
    flow: a.flow,
    install: a.install,
    windowOpen: a.windowOpen,
    page: (version) => (repo ? versionPage(repo, version) : ''),
    kept: keptFile(keptPath()),
  });
  const look = () => {
    tell();
    if (a.channel.own) follow.take(clusters.masterAsk()?.ask ?? null);
  };
  look();
  const beats = setInterval(look, BEAT_MS);
  beats.unref();
  app.on('will-quit', () => clearInterval(beats));
  return follow;
}

/** The app around the engines, as serveAppUpdate reads and tells it. */
interface AppAround {
  version: string;
  flow: UpdateFlow;
  channel: ChannelPick;
  windowOpen: () => boolean;
  /** Installs exactly one release (pkg-update.ts installVersion). */
  install: (version: string) => Promise<VersionInstall>;
}

/** How often each engine's home is looked at for its master no longer knowing this Mac's device. */
const REMOVED_MS = 2_000;

/** How often an engine's runner hears from its master (runner.BeatEvery). */
const BEAT_MS = 15_000;
