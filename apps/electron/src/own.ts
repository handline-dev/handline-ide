// What keeps this Mac's daemon running for the app, in Electron terms: the daemon started on its own, the tray, its two questions, and
// the device token the app pairs for itself. The logic is in owner.ts, tray.ts, ask.ts and pair.ts, which a test drives; this file only
// connects them to Electron.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { app, BrowserWindow, clipboard, dialog, ipcMain, Menu, nativeImage, Tray } from 'electron';
import { type ShellDaemon } from '@handline/app-core/shared';
import { masterOf, PROTOCOL, type HelloResult } from '@handline/client';
import { unixSocketTransport } from '@handline/client-node';
import { CHANNELS, fromWindow } from '#src/bridge.ts';
import { Link, type Settings } from '#src/mode.ts';
import type { Engine } from '#src/clusters.ts';
import { engineCmd, type EngineOpts } from '#src/engine-cmd.ts';
import { commands, daemonPath, Owner, pathTimedOut, resolveClaude, type Cmd } from '#src/owner.ts';
import { joinedOf, ownOf, removedOf } from '#src/joined.ts';
import { LatePair, spawnDetached } from '#src/own-spawn.ts';
import { answers, lockHolder, stopLeftovers } from '#src/leftovers.ts';
import { deviceTokenFile, ensureToken, founderKeyFile, once, TokenFile, type PairDeps } from '#src/pair.ts';
import { grant, ownOrPair, tokenAgain, type TokenAgain } from '#src/grant.ts';
import { onTailnet } from '#src/tailnet.ts';
import { type Ask } from '#src/ask.ts';
import {
  trayIcon as iconFor,
  trayMenu,
  type TrayActions,
  type TrayFollow,
  type TrayIcon,
  type TrayUpdate,
  type TrayView,
  trayImageFile,
} from '#src/tray.ts';

/** The menu bar icon; a run that does not draw one gets a stand-in that draws nothing. */
function makeTray(draws: boolean): Tray {
  if (!draws) return { setImage: () => {}, on: () => {}, popUpContextMenu: () => {} } as unknown as Tray;
  const tray = new Tray(trayImage('plain'));
  tray.setToolTip('Handline');
  return tray;
}

function trayImage(kind: TrayIcon): Electron.NativeImage {
  const file = path.join(import.meta.dirname, '../assets', trayImageFile(kind));
  const img = nativeImage.createFromPath(file);
  img.setTemplateImage(true);
  return img;
}

const daemonLogPath = () => path.join(app.getPath('userData'), 'daemon.log');

/** How the app proves itself to its own daemon's socket. */
const localPairing = (home: string, socket: string): PairDeps => ({
  readKey: () => readFounderKey(home),
  open: () => unixSocketTransport(socket),
  name: 'Handline desktop',
});

const executable = (file: string): boolean => {
  try {
    fs.accessSync(file, fs.constants.X_OK);
    return fs.statSync(file).isFile();
  } catch {
    return false;
  }
};

const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));

/** What the daemon on the socket answers a plain hello; null when it does not answer. */
async function daemonHello(socket: string): Promise<Record<string, unknown> | null> {
  try {
    const r = await once(() => unixSocketTransport(socket), [['hello', { client: 'electron', protocol: PROTOCOL }]]);
    return r.result ?? null;
  } catch {
    return null;
  }
}

/** The build the daemon on the socket says it is. */
async function daemonBuild(socket: string): Promise<string | null> {
  const build = (await daemonHello(socket))?.daemon;
  return typeof build === 'string' ? build : null;
}

/** Whether the daemon on the socket runs a board of its own: a runner names no master in its hello. */
export async function runsBoard(socket: string): Promise<boolean> {
  return masterOf((await daemonHello(socket)) as HelloResult | null) !== null;
}

/** OwnOptions.settle's answer, or why it failed. */
const outcomeOf = (settle: () => Promise<boolean>) =>
  settle().then(
    (came) => ({ came, failure: null }),
    (e: unknown) => ({ came: false, failure: e instanceof Error ? e.message : String(e) }),
  );

/** Every change of the daemon, with its reason, in daemon.log among the daemon's own lines: the tray forgets it. */
function logChanges(owner: Owner, log: number): void {
  owner.onChange(() => {
    if (owner.state === 'running' || owner.state === 'stopped' || owner.state === 'failed')
      fs.writeSync(
        log,
        `${new Date().toISOString()} app: the daemon is ${owner.state}${owner.came && owner.state === 'running' ? ` (${owner.came})` : ''}${owner.reason ? `: ${owner.reason}` : ''}\n`,
      );
  });
}

/** The founder key from the protected store, or null while the daemon has not made it. */
export function readFounderKey(home: string): string | null {
  try {
    return fs.readFileSync(founderKeyFile(os.homedir(), home), 'utf8').trim() || null;
  } catch {
    return null;
  }
}

export interface Own {
  /** The token to hand the open page if it read a stale one, '' when there is none to give, else null; marks it given. */
  freshToken(): string | null;
  /** The device token this app paired for itself with its daemon, null while it has none. */
  token(): string | null;
  /** Why this app could not pair itself with its daemon, null when it did. */
  pairFailure(): string | null;
  /** Another token for the page, whose `refused` one the listener refused (null when it had none), or why not. */
  pairAgain(refused: string | null): Promise<TokenAgain>;
  /** Draws the tray menu again, after something it shows changed. */
  redraw(): void;
  /** The My turn count: the tray's dot and line. */
  setUnread(n: number): void;
  /** Agents mid-turn, for the tray's first line and the two questions; null while not known. */
  setWorking(n: number | null): void;
  working(): number | null;
  /** Brings this Mac's daemon up and pairs; resolves with the address the listener ended up on. */
  ready(): Promise<string | undefined>;
  /** Calls `f` after a pairing made once a daemon that was not up when ready() ended came up. */
  onLatePair(f: () => void): void;
  /** What the tray says about the daemon; its version is set once the shell's own connection says hello. */
  link: Link;
  /** Starts this Mac's daemon again on the app's build (a checkout builds it first); rejects with the reason. */
  restartDaemon(): Promise<void>;
  /** The daemon as the tray shows it, its changes, and a Start. */
  daemon(): ShellDaemon;
  onDaemon(f: () => void): void;
  /** The build of the daemon this app keeps running; null while it keeps none. */
  keptBuild(): Promise<string | null>;
  /** One line of the app's own in daemon.log. */
  note(line: string): void;
  startDaemon(): void;
  /** Stops this Mac's daemon; rejects with the reason when this app does not run it or it did not stop. */
  stopDaemon(): Promise<void>;
  /** Whether this Mac's daemon runs: quitting asks first only then. */
  running(): boolean;
}

/** The login shell's PATH as a daemon start asked it; timedOut when the shell did not answer in time. */
export interface LoginPath {
  path: string | undefined;
  timedOut: boolean;
}

/** The daemon's command with its claude resolved now, on the login shell's PATH: a Dock launch has no shell dirs. */
async function daemonCmd(o: {
  env: (k: string) => string | undefined;
  root: string;
  listen: string | undefined;
  advertise: string | null;
  /** The listener's address and name as the network is now: the Tailscale address can come and go (another macOS user's sign-in takes it) while the app runs. */
  addressNow?: () => Promise<{ listen: string | undefined; advertise: string | null }>;
  web: string | null;
  loginPath: () => Promise<LoginPath>;
}): Promise<Cmd> {
  const { path: login, timedOut } = await o.loginPath();
  const claude = resolveClaude(o.env('CLAUDE'), [login, process.env.PATH], executable);
  const now = (await o.addressNow?.()) ?? { listen: o.listen, advertise: o.advertise };
  return {
    ...commands({ env: o.env, root: o.root, listen: now.listen ?? '127.0.0.1:7443', advertise: now.advertise, claude, web: o.web }),
    path: daemonPath(login, process.env.PATH),
    pathTimedOut: timedOut,
  };
}

/** Electron's message box, in front of the window when there is one. */
export const electronAsk: Ask = (o) => {
  const w = BrowserWindow.getFocusedWindow();
  return w ? dialog.showMessageBox(w, o) : dialog.showMessageBox(o);
};

/** What the tray's items do. */
function trayActions(
  o: { openWindow: () => void; openPage: (screen: 'inbox' | 'settings') => void; current: Settings; setOpenAtLogin: (on: boolean) => void },
  draw: () => void,
): TrayActions {
  return {
    open: o.openWindow,
    inbox: () => o.openPage('inbox'),
    setOpenAtLogin: (on) => {
      o.current.openAtLogin = on;
      o.setOpenAtLogin(on);
      draw();
    },
    quit: () => app.quit(),
    copy: (text) => void clipboard.writeText(text).catch(() => undefined),
  };
}

/** The tray's icon and menu; gives what draws the icon again. No context menu is set: a click builds the menu, and Option held at the
 * click adds the details. */
function trayControls({
  tray,
  owner,
  actions,
  view,
}: {
  tray: Tray;
  owner: Owner;
  actions: TrayActions;
  view: () => Omit<TrayView, 'details'>;
}): () => void {
  const draw = () => {
    const icon = iconFor(owner.state, { ...view(), details: false });
    tray.setImage(trayImage(icon));
  };
  const menu = (details: boolean) => Menu.buildFromTemplate(trayMenu(owner.state, actions, { ...view(), details }));
  tray.on('click', (e) => tray.popUpContextMenu(menu(!!e.altKey)));
  tray.on('right-click', (e) => tray.popUpContextMenu(menu(!!e.altKey)));
  return draw;
}

/** SIGTERM, then SIGKILL for a daemon past its stop limit. */
const signals = {
  stopPid: (pid: number) => process.kill(pid, 'SIGTERM'),
  killPid: (pid: number) => process.kill(pid, 'SIGKILL'),
};

/** A cluster engine's daemon (clusters.ts): a handlined on its own home, kept as this Mac's daemon is (adopted at launch, started again
 * when it exits), of whatever build answers: a runner runs its master's build. `listen` is where it serves once made the master (a
 * runner does not listen). */
export function engineDaemon(o: EngineOpts & { loginPath: () => Promise<LoginPath> }): Engine {
  const logFile = path.join(o.home, 'daemon.log');
  const log = fs.openSync(logFile, 'a');
  const socket = path.join(o.home, 'daemon.sock');
  const owner = new Owner({
    socketUp: () => answers(socket),
    daemonBuild: () => daemonBuild(socket),
    holder: () => lockHolder(o.home),
    ...signals,
    stopLeftovers: async () => undefined,
    spawn: (cmd) => spawnDetached(cmd, { log, logFile }, o.home),
    daemon: async () => o.loginPath().then(({ path: login, timedOut }) => engineCmd(o, daemonPath(login, process.env.PATH), timedOut)),
    wait: sleep,
    now: () => Date.now(),
    build: null,
  });
  return {
    start: () => owner.start(),
    stop: () => owner.stop(),
    close: () => {
      owner.close();
      return fs.closeSync(log);
    },
    get state() {
      return owner.state;
    },
    get reason() {
      return owner.reason;
    },
    onChange: (f) => owner.onChange(f),
  };
}

/** Builds and starts this Mac's daemon again for the page; rejects with why it could not. */
async function restartOwn(
  o: Parameters<typeof daemonCmd>[0] & { buildDaemon?: () => Promise<unknown> },
  owner: Owner,
  mine: boolean,
): Promise<void> {
  if (!mine) throw new Error('this app does not run this Handline service; restart it where it runs');
  await o.buildDaemon?.();
  await owner.restart(() => daemonCmd(o));
  if (owner.state !== 'running') throw new Error(owner.reason);
}

/** Stops this Mac's daemon for the page; rejects with why it could not. */
async function stopOwn(owner: Owner, mine: boolean): Promise<void> {
  if (!mine) throw new Error('this app does not run this Handline service; stop it where it runs');
  await owner.stop();
  if (owner.state !== 'stopped') throw new Error(owner.reason);
}

type OwnOptions = {
  env: (k: string) => string | undefined;
  home: string;
  root: string;
  socket: string;
  /** host:port of the daemon's network listener. */
  listen: string | undefined;
  /** The MagicDNS name:port a phone's pairing link carries, when the listener is on the Tailscale address. */
  advertise: string | null;
  /** The two above as the network is at each daemon start; they are what the app began with. */
  addressNow?: () => Promise<{ listen: string | undefined; advertise: string | null }>;
  /** The built page the daemon serves on every address it is reachable on. */
  web: string | null;
  origin: string;
  openWindow: () => void;
  /** Shows the window on a page that has no id: 'inbox' or 'settings'. */
  openPage: (screen: 'inbox' | 'settings') => void;
  current: Settings;
  /** Open at login, as the tray's checkbox changes it: kept in the settings and handed to the system. */
  setOpenAtLogin: (on: boolean) => void;
  loginPath: () => Promise<LoginPath>;
  /** Waits out a join or a Leave of the home, and follows a join made outside the app; whether the home came to its cluster (OwnJoin.settle). */
  settle: () => Promise<boolean>;
  /** Follow-main mode adds its items to the tray. */
  follow?: () => TrayFollow;
  /** The update flow, for the menu's update lines and the icon. */
  update?: () => TrayUpdate;
  /** Whether this run draws a menu bar icon (drawsTray in background.ts). */
  tray: boolean;
  /** The build the app is (its sha): a daemon of another build is started again at launch. A checkout builds the daemon before Restart
   * daemon starts it again; an installed app has no build step, so its daemon is started again from the bundle it carries. */
  build: string | null;
  buildDaemon?: () => Promise<void>;
};

const joinedToken = (home: string) => joinedOf(os.homedir(), home)?.master.token ?? null;

/** The page's device token: on a home that joined a cluster the one the join kept, as the page's board is the master's (page-board.ts). */
const pageToken = (home: string, own: string | null) => joinedToken(home) ?? own;

/** Own.freshToken: `now` for a page that read another (marked given), '' when neither has one, null when there is nothing to tell. */
function freshOf(given: string | null | undefined, now: string | null, give: (t: string) => string): string | null {
  if (given === undefined) return null;
  if (given === now) return now ? null : '';
  return now ? give(now) : null;
}

/** The app's device token in the protected store, with the one an older app left in its data folder moved there; while the store
 * cannot be written, that old file, so the app keeps its pairing. */
function keptToken(userHome: string, home: string, log: number): TokenFile {
  const data = app.getPath('userData');
  const tokens = new TokenFile(deviceTokenFile(userHome, home, data));
  const old = path.join(data, 'device.json');
  try {
    tokens.adopt(old);
    return tokens;
  } catch (e) {
    const why = e instanceof Error ? e.message : String(e);
    fs.writeSync(log, `${new Date().toISOString()} app: the device token is not in the protected store yet: ${why}\n`);
    return fs.existsSync(old) ? new TokenFile(old) : tokens;
  }
}

/** What `get` gives, or why not, which daemon.log says too. */
async function pairOr(log: number, get: () => Promise<string>): Promise<TokenAgain> {
  try {
    return { token: await get(), failure: null };
  } catch (e) {
    const failure = e instanceof Error ? e.message : String(e);
    fs.writeSync(log, `${new Date().toISOString()} app: pairing failed: ${failure}\n`);
    return { token: null, failure };
  }
}

/** A device of the app's own, paired anew in place of the kept one when `again`. */
const pairNew = (log: number, { d, file, again }: { d: PairDeps; file: TokenFile; again: boolean }): Promise<TokenAgain> =>
  pairOr(log, () => ensureToken({ d, file, wait: sleep, tries: 30, refused: again }));

export function ownDaemon(o: OwnOptions): Own {
  const log = fs.openSync(daemonLogPath(), 'a');
  const userHome = os.homedir();
  // HANDLINE_ATTACH=1: a dev run on a home whose daemon is not this app's to start or stop (hl dev beside the installed app).
  const attachOnly = o.env('ATTACH') === '1';
  const mine = !attachOnly;
  // The window's loopback door: the listen port on 127.0.0.1 (windowDaemon).
  const door = o.listen ? Number(o.listen.slice(o.listen.lastIndexOf(':') + 1)) : null;
  const owner = new Owner({
    socketUp: () => answers(o.socket),
    ...(door !== null && { doorUp: () => answers(door) }),
    daemonBuild: () => daemonBuild(o.socket),
    holder: () => lockHolder(o.home),
    ...signals,
    stopLeftovers: () => stopLeftovers(o.home, o.listen),
    spawn: (cmd) => spawnDetached(cmd, { log, logFile: daemonLogPath() }, o.home),
    joined: () => joinedOf(userHome, o.home) !== null,
    runsBoard: () => runsBoard(o.socket),
    daemon: () => daemonCmd(o),
    wait: sleep,
    now: () => Date.now(),
    build: o.build,
    attachOnly,
  });
  const tray = makeTray(o.tray);
  const link = new Link();
  link.app = o.build;
  link.set('connecting', { address: o.listen ?? null });
  link.onChange(() => draw());
  const restartDaemon = () => restartOwn(o, owner, mine);
  const counts = { working: null as number | null, unread: 0 };
  const actions = trayActions(o, () => draw());
  const draw = trayControls({
    tray,
    owner,
    actions,
    view: () => ({
      ...counts,
      openAtLogin: o.current.openAtLogin,
      link,
      update: o.update?.(),
      follow: o.follow?.(),
    }),
  });
  owner.onChange(draw);
  logChanges(owner, log);
  draw();
  // The key stays in this process; the page gets the device token only, from its own origin's top frame.
  const tokens = keptToken(userHome, o.home, log);
  const filed = tokens.read();
  // Any other is about to be replaced; a joined home pairs with nothing at start, and keeps it for a Leave.
  let token: string | null = filed?.memoryOnly || joinedOf(userHome, o.home) ? (filed?.token ?? null) : null;
  let ownHost: string | null = null;
  let failure: string | null = null;
  let settled = false; // ready() has ended: the token is what it will be, unless the daemon comes up later
  const late = new LatePair(
    owner,
    () => settled && !!o.listen,
    () => (joinedOf(userHome, o.home) ? Promise.resolve(true) : pair(false).then(() => token !== null)),
  );
  late.on(() => link.set('connected', { address: o.listen ?? null }));
  let given: string | null | undefined; // the token the page last read; it reads once per load
  ipcMain.on(CHANNELS.token, (e) => {
    if (!fromWindow(e, o.origin)) return void (e.returnValue = null);
    given = pageToken(o.home, token);
    e.returnValue = grant({ token: given, ownHost, owner, pending: !settled || late.pairing, pairFailure: failure });
  });
  const pairing = localPairing(o.home, o.socket);
  return {
    // '' when neither the page nor the shell has one: the page stops waiting and shows pairing.
    freshToken: () => freshOf(given, pageToken(o.home, token), (t) => (given = t)),
    pairFailure: () => failure,
    async pairAgain(refused) {
      const removed = () => removedOf(userHome, o.home);
      const { came, failure } = await outcomeOf(o.settle);
      if (failure !== null) return { token: null, failure };
      // Refused by a daemon not yet a runner, not by the cluster: the token is good on the board the page goes to.
      const r = await tokenAgain({ refused: came ? null : refused, joined: joinedToken(o.home), own: token, pair, removed });
      if (r.token) given = r.token;
      return r;
    },
    redraw: draw,
    setUnread: (n) => {
      counts.unread = n;
      draw();
    },
    setWorking: (n) => (counts.working = n),
    working: () => counts.working,
    link,
    restartDaemon,
    daemon: () => ({ state: owner.state, reason: owner.reason, canStart: true, pathTimedOut: pathTimedOut(o.home) }),
    onDaemon: (f) => owner.onChange(f),
    keptBuild: async () => (mine && owner.state === 'running' ? daemonBuild(o.socket) : null),
    note: (line) => fs.writeSync(log, `${new Date().toISOString()} app: ${line}\n`),
    startDaemon: () => void owner.start(),
    stopDaemon: () => stopOwn(owner, mine),
    running: () => mine && owner.state === 'running',
    onLatePair: (f) => late.on(f),
    token: () => token,
    async ready() {
      try {
        return await bringUp();
      } finally {
        settled = true;
      }
    },
  };
  async function bringUp() {
    if (!o.listen) return undefined;
    await owner.start();
    ownHost = onTailnet(o.listen) ? o.listen.split(':')[0] : null; // named even when nothing started: the page shows the reason (grant)
    if (owner.state !== 'running') return o.listen;
    const joined = joinedOf(userHome, o.home) !== null;
    if (!joined) await pair(false); // a joined home's page uses the join's token (pageToken)
    late.paired = joined || token !== null;
    link.set('connected', { address: o.listen });
    return o.listen;
  }
  /** `again`: the kept token was refused, so it is not trusted even when the daemon still lists its device. */
  async function pair(again: boolean) {
    const own = ownOf(userHome, o.home)?.token ?? null;
    const r = await ownOrPair({ own, refused: again ? token : null, pair: () => pairNew(log, { d: pairing, file: tokens, again }) });
    // A refused one is kept when pairing again fails: the daemon may only be starting again, as on a Leave, and still know it.
    token = r.token ?? (again ? token : null);
    failure = r.failure;
    return r;
  }
}
