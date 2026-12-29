// The installed app's update in Electron terms: the network, the files and the restart behind PkgPorts (pkg-update.ts).
import type { UpdateLooked } from '@handline/app-core/shared';
import fs from 'node:fs';
import path from 'node:path';
import { app, ipcMain } from 'electron';
import { CHANNELS } from '#src/bridge.ts';
import { UpdateChannelCalls } from '#src/update-calls.ts';
import { downloadTo, sha512Of, unpackApp } from '#src/pkg-files.ts';
import { SelfUpdater, type PkgPorts, type VersionInstall } from '#src/pkg-update.ts';
import { leftovers, rmBundle, STAGING, swapBundle } from '#src/swap.ts';
import { isMisplaced, moveToApplications, takeUpdateAfterMove } from '#src/app-place.ts';
import type { UpdateFlow } from '#src/update-flow.ts';
import { quitQuietly } from '#src/ask.ts';
import { keepWindowLook } from '#src/relaunch-window.ts';
import { findRelease, findVersion, isChannel, ymlFile, type UpdateChannel } from '#src/update-channel.ts';
import type { ChannelPick } from '#src/channel-pick.ts';
import type { AutoUpdate } from '#src/auto-update.ts';
import type { State } from '#src/pkg-install.ts';
import type { Follow } from '#src/pkg-follow.ts';

/** The update channel this build was made for; null for a build that reads no updates. */
export const builtChannel = (): UpdateChannel | null => packagedRelease(app.getAppPath())?.channel ?? null;

/** The installed Handline.app: three folders above the executable (Contents/MacOS/Handline). */
const installedApp = () => path.resolve(app.getPath('exe'), '../../..');

/** The repo and channel a release build was made for, written into its package.json by electron-builder (electron-builder.config.mjs); null for any other build. */
export function packagedRelease(appPath: string): { repo: string; channel: UpdateChannel } | null {
  try {
    const text = fs.readFileSync(path.join(appPath, 'package.json'), 'utf8');
    const p = JSON.parse(text) as { handlineRepo?: unknown; handlineChannel?: unknown };
    return typeof p.handlineRepo === 'string' && p.handlineRepo && isChannel(p.handlineChannel)
      ? { repo: p.handlineRepo, channel: p.handlineChannel }
      : null;
  } catch {
    return null;
  }
}

/** Metadata requests must answer before the daemon's app.update deadline. */
async function getMetadata(url: string, method: 'GET' | 'HEAD' = 'GET'): Promise<Response> {
  let response: Response;
  try {
    response = await fetch(url, { method, signal: AbortSignal.timeout(12_000) });
  } catch {
    throw new Error('could not connect to GitHub for the update');
  }
  if (!response.ok && !(method === 'HEAD' && response.status === 404))
    throw new Error(`GitHub returned HTTP ${response.status} for the update`);
  return response;
}

/** Removes what an earlier swap left beside the app. */
export function sweepSwap(): void {
  const parent = path.dirname(installedApp());
  try {
    for (const p of leftovers(parent, fs.readdirSync(parent), path.basename(installedApp()))) rmBundle(p);
  } catch {
    /* the folder cannot be listed: nothing to remove */
  }
}

function ports(o: { idle: () => Promise<boolean> }): PkgPorts {
  return {
    current: () => app.getVersion(),
    arch: () => (process.arch === 'x64' ? 'x64' : 'arm64'),
    text: async (url) => (await getMetadata(url)).text(),
    download: (url, progress) => downloadTo(app.getPath('temp'), url, { progress }),
    sha512: sha512Of,
    discard: (zip) => fs.rmSync(zip, { force: true }),
    stage: (zip) => {
      const app = installedApp();
      const staging = path.join(path.dirname(app), STAGING);
      return unpackApp(zip, staging, path.basename(app));
    },
    idle: o.idle,
    misplaced: isMisplaced,
    move: () => moveToApplications(true),
    // The daemon keeps running through the swap; the relaunched app restarts it on the new bundle's handlined, a build of its own.
    swapAndRestart: async (staged) => {
      swapBundle(installedApp(), staged);
      keepWindowLook();
      app.relaunch();
      quitQuietly(app);
    },
  };
}

/** Looks for a newer build once a minute after launch, then every half hour and at each pick of a channel, until quit, on the
 * release of the channel picked, else the build's own; none while this Mac follows a master. `known` is the newer version the last
 * check found, offered or not; `install` installs one release by its version. */
export function startPkgUpdate(o: {
  flow: UpdateFlow;
  idle: () => Promise<boolean>;
  channel: ChannelPick;
  ahead: () => boolean;
  /** While this Mac follows a master, a person's look installs the master's release here. */
  follow: Pick<Follow, 'following' | 'press'>;
}): {
  look: () => void;
  /** A person's look: what it found, null for a build with no release to read. */
  check: () => Promise<UpdateLooked | null>;
  aheadOff: () => void;
  channel: () => UpdateChannel | null;
  source: () => string | null;
  repo: string | null;
  known: () => string;
  onKnown: (f: () => void) => void;
  install: (version: string, may?: () => boolean) => Promise<VersionInstall>;
  installing: { state: () => State; drop: () => void; pressed: () => void };
  following: () => boolean;
} {
  const pkg = packagedRelease(app.getAppPath());
  if (!pkg)
    return {
      look: () => undefined,
      check: async () => null,
      aheadOff: () => undefined,
      channel: () => null,
      source: () => null,
      repo: null,
      known: () => '',
      onKnown: () => undefined,
      install: async () => ({ error: 'this build reads no updates' }),
      installing: { state: () => ({ at: 'none' }), drop: () => undefined, pressed: () => undefined },
      following: () => false,
    };
  sweepSwap();
  const built = pkg.channel;
  const channel = () => o.channel.picked() ?? built;
  const arch = process.arch === 'x64' ? 'x64' : 'arm64';
  const moved = takeUpdateAfterMove();
  const updater = new SelfUpdater({
    ports: ports(o),
    flow: o.flow,
    where: () => ({ channel: channel(), switched: channel() !== built }),
    find: async (c) => {
      if (!isChannel(c)) return null;
      const base = await findRelease({ repo: pkg.repo, channel: c, json: async (url) => (await getMetadata(url)).json() });
      return base ? { base, file: ymlFile(c, arch) } : null;
    },
    findVersion: (version) => findVersion({ repo: pkg.repo, version, arch, exists: async (url) => (await getMetadata(url, 'HEAD')).ok }),
    following: () => o.follow.following(),
    auto: moved,
    aheadOn: o.ahead,
  });
  const look = () => void updater.check();
  o.channel.onChange(look);
  const first = setTimeout(look, moved ? 0 : 60_000);
  const every = setInterval(look, 30 * 60_000);
  app.on('quit', () => {
    clearTimeout(first);
    clearInterval(every);
  });
  return {
    look,
    check: () => (o.follow.following() ? o.follow.press() : updater.lookNow()),
    aheadOff: () => updater.aheadOff(),
    channel,
    source: () => updater.source() || `https://github.com/${pkg.repo}/releases`,
    repo: pkg.repo,
    known: () => updater.known,
    onKnown: (f) => updater.onKnown(f),
    install: (version, may) => updater.installVersion(version, may),
    installing: { state: () => updater.install.state, drop: () => updater.install.drop(), pressed: () => updater.install.pressed() },
    following: () => o.follow.following(),
  };
}

/** Settings' Updates channel: which release the app reads, and picking another. */
export function handleUpdateChannel({
  origin,
  pkg,
  channel,
  ahead,
  auto,
}: {
  origin: string;
  pkg: {
    channel: () => UpdateChannel | null;
    source: () => string | null;
    repo: string | null;
    look: () => void;
    aheadOff: () => void;
    following: () => boolean;
  };
  channel: ChannelPick;
  ahead: { get: () => boolean; set: (on: boolean) => void };
  auto: AutoUpdate;
}): void {
  const look = pkg.look;
  const u = new UpdateChannelCalls(origin, {
    get: pkg.channel,
    version: () => (app.isPackaged ? app.getVersion() : null),
    following: pkg.following,
    source: pkg.source,
    repo: pkg.repo,
    set: (c) => channel.set(c), // the pick's change looks again
    automatic: () => auto.on(),
    setAutomatic: (on) => auto.set(on),
    ahead: ahead.get,
    setAhead: (on) => {
      ahead.set(on);
      if (on) look();
      else pkg.aheadOff();
    },
  });
  ipcMain.handle(CHANNELS.updateChannel, (e) => u.get(e));
  ipcMain.handle(CHANNELS.setUpdateChannel, (e, arg) => u.set(e, arg));
  ipcMain.handle(CHANNELS.setDownloadAhead, (e, arg) => u.setAhead(e, arg));
  ipcMain.handle(CHANNELS.setAutomaticUpdate, (e, arg) => u.setAutomatic(e, arg));
}

type ReleaseCalls = Pick<ReturnType<typeof startPkgUpdate>, 'known' | 'onKnown' | 'install' | 'installing'>;

/** The release updater's calls before it starts, once the window is up: nothing known until then, and an install waits for it. */
export function lateRelease(): ReleaseCalls & { start: (pkg: ReleaseCalls) => void } {
  let pkg: ReleaseCalls | null = null;
  let started: (p: ReleaseCalls) => void = () => undefined;
  const ready = new Promise<ReleaseCalls>((resolve) => (started = resolve));
  const subs: (() => void)[] = [];
  return {
    known: () => pkg?.known() ?? '',
    onKnown: (f) => void subs.push(f),
    install: async (v, may) => (await ready).install(v, may), // a master's ask taken before the start waits for it
    installing: {
      state: () => pkg?.installing.state() ?? { at: 'none' },
      drop: () => pkg?.installing.drop(),
      pressed: () => pkg?.installing.pressed(),
    },
    start: (p) => {
      pkg = p;
      p.onKnown(() => subs.forEach((f) => f()));
      started(p);
    },
  };
}
