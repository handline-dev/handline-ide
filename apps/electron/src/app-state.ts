// This app on its own daemon's connection: app.state says what it runs, has ready and reads; app.update installs the ready version
// once its answer is written (a failed install is the update's own notice), and of a version not ready here installs the channel's
// newest at once, as the Updates block's Update does; app.set_channel is setting.set of this Mac's channel.
import type { UpdateLooked } from '@handline/app-core';
import type { DaemonClient } from '@handline/client';
import type { UpdateFlow } from '#src/update-flow.ts';
import { askedChannel, type ChannelPick } from '#src/channel-pick.ts';

/** Serves the app's state, app.update and app.set_channel on client, which it returns. */
export function serveAppState(
  client: DaemonClient,
  a: { version: string; flow: UpdateFlow; channel: ChannelPick; look: () => Promise<UpdateLooked | null> },
): DaemonClient {
  let told: string | null = null;
  const tell = (again: boolean) => {
    const state = { version: a.version, ready: a.flow.readyVersion, channel: a.channel.inUse() ?? '', own: a.channel.own ?? '' };
    const key = JSON.stringify(state);
    if (!again && key === told) return; // a download's progress changes nothing here
    told = key;
    client.call('app.state', state).catch(() => undefined); // refused on a master this Mac only lends to
  };
  a.flow.onChange(() => tell(false));
  a.channel.onChange(() => tell(false));
  client.served.set('app.set_channel', (p) => {
    const c = askedChannel((p as { channel?: unknown } | null)?.channel);
    if (c === undefined) throw new Error("channel is stable, nightly or canary, or null for the build's own");
    if (!a.channel.own) throw new Error('this build reads no updates');
    a.channel.set(c);
    return { channel: a.channel.inUse() };
  });
  client.onState((s) => s === 'open' && tell(true));
  client.served.set('app.update', async (p, after) => {
    const version = (p as { version?: unknown }).version;
    const ready = a.flow.readyVersion;
    if (typeof version !== 'string' || !version) throw new Error('version is the version to install');
    if (version !== ready) {
      if (!a.channel.own) throw new Error('this build reads no updates');
      const found = await a.look();
      if (found === 'installing') return { installing: true };
      if (found === 'none') throw new Error(`no newer version than ${a.version} on its channel yet`);
      throw new Error(found === 'failed' ? 'its update channel could not be read' : 'its update check has not started yet');
    }
    if (a.flow.view.phase !== 'ready' && a.flow.view.phase !== 'later') throw new Error(`the update is ${a.flow.view.phase} now`);
    after(() => a.flow.act('restart'));
    return {};
  });
  return client;
}
