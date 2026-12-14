// This app on its own daemon's connection: app.state says what it runs, the newer version its channel has and the channel it reads;
// app.update installs the offered version once its answer is written, any other release by its version at once, and with idle (Auto)
// only while no window is open; app.set_channel is setting.set of this Mac's channel.
import type { UpdateLooked } from '@handline/app-core/shared';
import type { DaemonClient } from '@handline/client';
import { downloadPct, pctToTell, type UpdateFlow } from '#src/update-flow.ts';
import { askedChannel, type ChannelPick } from '#src/channel-pick.ts';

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
    install: (version: string) => Promise<UpdateLooked>;
    /** Installs the offered release when it is version, bypassing the cluster press its button makes; false when it is not. */
    installOffered: (version: string) => boolean;
    windowOpen: () => boolean;
  },
): DaemonClient {
  let told: string | null = null;
  let progress: number | undefined;
  const tell = (again: boolean) => {
    const ready = a.flow.readyVersion || a.known();
    progress = pctToTell(progress, downloadPct(a.flow.view));
    const state = { version: a.version, ready, channel: a.channel.inUse() ?? '', own: a.channel.own ?? '', progress };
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
    if (idle === true && a.windowOpen()) throw new Error('a window is open');
    if (version !== a.flow.readyVersion) {
      if (!a.channel.own) throw new Error('this build reads no updates');
      const r = await a.install(version);
      if (r === 'installing') return {};
      throw new Error(r === 'none' ? `it runs ${version} already` : `the release of ${version} could not be read`);
    }
    if (a.flow.view.phase !== 'ready' && a.flow.view.phase !== 'later') throw new Error(`the update is ${a.flow.view.phase} now`);
    after(() => a.installOffered(version));
    return {};
  });
  return client;
}
