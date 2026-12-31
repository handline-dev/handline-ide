// This app on its own daemon's connection: app.state says what it runs, the newer version its channel has, the channel it reads and
// the update it is running; app.update installs the offered version once its answer is written, any other release by its version at
// once, and with idle (Auto) only while an update may start by itself (auto-update.ts); app.set_channel is setting.set of this Mac's channel.
import type { DaemonClient } from '@handline/client';
import fs from 'node:fs';
import path from 'node:path';
import type { UpdateFlow, UpdateView } from '#src/update-flow.ts';
import { askedChannel, type ChannelPick } from '#src/channel-pick.ts';
import type { VersionInstall } from '#src/pkg-update.ts';

/** How finely a phase's fraction is told: the daemon hears one of this many steps, not every byte. */
const FRACTION_STEPS = 20;

/** An update under way, as app.state and a runner home's app.json tell it. */
export type AppUpdating = { phase: 'preparing' | 'downloading' | 'installing' | 'restarting'; fraction?: number };

/** What an engine's heartbeat tells its master about the app, from app.json in its home. */
export interface AppState {
  version: string;
  ready: string;
  channel: string;
  own: string;
  update?: AppUpdating;
  /** Whether the runner may take the master's build by itself now (auto-update.ts). */
  may_install: boolean;
}

/** Replaces app.json whole so a heartbeat always reads a complete state. */
export function writeApp(home: string, state: AppState): boolean {
  const file = path.join(home, 'app.json');
  try {
    const { version, ready, channel, own, update, may_install } = state;
    fs.writeFileSync(`${file}.tmp`, JSON.stringify({ version, ready, channel, own, update, may_install }), { mode: 0o600 });
    fs.renameSync(`${file}.tmp`, file);
    return true;
  } catch (error) {
    console.error(`clusters: ${file} not written:`, error);
    return false;
  }
}

/** The update app.state tells from what the status bar shows, undefined when none runs: a download's check is installing. Restarting
 * says the whole share, so a page that knows no such phase reads the download as done. */
export function updatingOf(view: UpdateView): AppUpdating | undefined {
  if (view.phase !== 'preparing') return undefined;
  if (view.step === 'Checking') return { phase: 'installing' };
  if (view.step === 'Restarting') return { phase: 'restarting', fraction: 1 };
  const fraction = Math.min(1, Math.max(0, Math.floor(view.fraction * FRACTION_STEPS) / FRACTION_STEPS));
  return { phase: view.step === 'Downloading' ? 'downloading' : 'preparing', fraction };
}

/** Serves the app's state, app.update and app.set_channel on client, which it returns. */
export function serveAppState(
  client: DaemonClient,
  a: {
    version: string;
    flow: UpdateFlow;
    channel: ChannelPick;
    /** The newer version the channel's last check found, offered or not. */
    known: () => string;
    onKnown: (f: () => void) => void;
    install: (version: string, may?: () => boolean) => Promise<VersionInstall>;
    /** Why no update may start by itself now, null when one may (auto-update.ts). */
    held: () => string | null;
  },
): DaemonClient {
  let told: string | null = null;
  const tell = (again: boolean) => {
    const ready = a.flow.readyVersion || a.known();
    const update = updatingOf(a.flow.view);
    const state = { version: a.version, ready, channel: a.channel.inUse() ?? '', own: a.channel.own ?? '', ...(update ? { update } : {}) };
    const key = JSON.stringify(state);
    if (!again && key === told) return;
    told = key;
    client.call('app.state', state).catch(() => undefined); // refused on a master this Mac only lends to
  };
  a.flow.onChange(() => tell(false));
  a.channel.onChange(() => tell(false));
  a.onKnown(() => tell(false));
  client.served.set('app.set_channel', (p) => {
    const c = askedChannel((p as { channel?: unknown } | null)?.channel);
    if (c === undefined) throw new Error("channel is stable, nightly or canary, or null for the build's own");
    if (!a.channel.own) throw new Error('this build reads no updates');
    a.channel.set(c);
    return { channel: a.channel.inUse() };
  });
  client.onState((s) => s === 'open' && tell(true));
  client.served.set('app.update', async (p, after) => {
    const { version, idle } = p as { version?: unknown; idle?: unknown };
    if (typeof version !== 'string' || !version) throw new Error('version is the version to install');
    const held = idle === true ? a.held() : null;
    if (held) throw new Error(held);
    // An idle ask installs the offered one by its number too, so it can still be held at the restart.
    if (version !== a.flow.readyVersion || (idle === true && a.channel.own)) {
      if (!a.channel.own) throw new Error('this build reads no updates');
      const r = await a.install(version, idle === true ? () => !a.held() : undefined);
      if (r === 'installing') return {};
      throw new Error(r === 'none' ? `it runs ${version} already` : r.error);
    }
    if (a.flow.view.phase !== 'ready' && a.flow.view.phase !== 'later') throw new Error(`the update is ${a.flow.view.phase} now`);
    after(() => a.flow.act('restart')); // the offer's own button, whoever made the offer
    return {};
  });
  return client;
}
