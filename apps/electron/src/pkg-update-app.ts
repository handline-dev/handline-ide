// The installed app's update in Electron terms: the network, the files and the restart behind PkgPorts (pkg-update.ts).
import type { UpdateLooked } from '@handline/app-core';
import fs from 'node:fs';
import path from 'node:path';
import { app, ipcMain } from 'electron';
import { CHANNELS, UpdateChannelCalls } from '#src/bridge.ts';
import { downloadTo, sha512Of, unpackApp } from '#src/pkg-files.ts';
import { SelfUpdater, type PkgPorts } from '#src/pkg-update.ts';
import { leftovers, rmBundle, STAGING, swapBundle } from '#src/swap.ts';
import { isMisplaced, moveToApplications, takeUpdateAfterMove } from '#src/app-place.ts';
import type { UpdateFlow } from '#src/update-flow.ts';
import { quitQuietly } from '#src/ask.ts';
import { findRelease, isChannel, ymlFile, type UpdateChannel } from '#src/update-channel.ts';
import type { ChannelPick } from '#src/channel-pick.ts';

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

/** A GitHub API answer; null for a 404 (no such release yet). */
async function apiJson(url: string): Promise<unknown> {
  const r = await fetch(url, { headers: { accept: 'application/vnd.github+json' } });
  if (r.status === 404) return null;
  if (!r.ok) throw new Error(`${url}: ${r.status}`);
  return r.json();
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
    text: async (url) => {
      const r = await fetch(url);
      if (!r.ok) throw new Error(`${url}: ${r.status}`);
      return r.text();
    },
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
      app.relaunch();
      quitQuietly(app);
    },
  };
}

/** Looks for a newer build once a minute after launch, then every half hour and at each pick of a channel, until quit, on the
 * release of the channel picked, else the build's own. `channel` is the one in use and `source` the release last read, null for a build with no update address (a checkout); `look` checks at once. */
export function startPkgUpdate(o: { flow: UpdateFlow; idle: () => Promise<boolean>; channel: ChannelPick; ahead: () => boolean }): {
  look: () => void;
  /** A person's look: what it found, null for a build with no release to read. */
  check: () => Promise<UpdateLooked | null>;
  aheadOff: () => void;
  channel: () => UpdateChannel | null;
  source: () => string | null;
} {
  const pkg = packagedRelease(app.getAppPath());
  if (!pkg) return { look: () => undefined, check: async () => null, aheadOff: () => undefined, channel: () => null, source: () => null };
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
      const base = await findRelease({ repo: pkg.repo, channel: c, arch, json: apiJson });
      return base ? { base, file: ymlFile(c, arch) } : null;
    },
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
    check: () => updater.lookNow(),
    aheadOff: () => updater.aheadOff(),
    channel,
    source: () => updater.source() || `https://github.com/${pkg.repo}/releases`,
  };
}

/** Settings' Updates channel: which release the app reads, and picking another. */
export function handleUpdateChannel({
  origin,
  pkg,
  channel,
  ahead,
}: {
  origin: string;
  pkg: { channel: () => UpdateChannel | null; source: () => string | null; look: () => void; aheadOff: () => void };
  channel: ChannelPick;
  ahead: { get: () => boolean; set: (on: boolean) => void };
}): void {
  const look = pkg.look;
  const u = new UpdateChannelCalls(origin, {
    get: pkg.channel,
    version: () => (app.isPackaged ? app.getVersion() : null),
    source: pkg.source,
    set: (c) => channel.set(c), // the pick's change looks again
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
}
