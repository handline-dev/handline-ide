// This app on its own daemon's connection: it says what it runs and has ready (app.state), and installs the ready version when the
// daemon asks (app.update, the Cluster page's Update of this Mac). Its answer, that it starts installing, goes first; a failed install
// is the update's own notice, and app.state then says nothing is ready.
import type { DaemonClient } from '@handline/client';
import type { UpdateFlow } from '#src/update-flow.ts';

/** How long after its answer the app starts again, so the answer leaves before the restart. */
const RESTART_AFTER_MS = 500;

/** Serves the app's state and app.update on client, which it returns. */
export function serveAppState(client: DaemonClient, a: { version: string; flow: UpdateFlow }): DaemonClient {
  let told: string | null = null;
  const tell = (again: boolean) => {
    const ready = a.flow.readyVersion;
    if (!again && ready === told) return; // a download's progress changes nothing here
    told = ready;
    client.call('app.state', { version: a.version, ready }).catch(() => undefined); // refused on a master this Mac only lends to
  };
  a.flow.onChange(() => tell(false));
  client.onState((s) => s === 'open' && tell(true));
  client.served.set('app.update', (p) => {
    const version = (p as { version?: unknown }).version;
    const ready = a.flow.readyVersion;
    if (!ready || version !== ready) throw new Error(`${String(version)} is not the version ready here (${ready || 'none'})`);
    if (a.flow.view.phase !== 'ready' && a.flow.view.phase !== 'later') throw new Error(`the update is ${a.flow.view.phase} now`);
    setTimeout(() => a.flow.act('restart'), RESTART_AFTER_MS);
    return {};
  });
  return client;
}
