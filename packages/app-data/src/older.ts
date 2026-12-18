// A call that fails because the app and its daemon are different builds and one of them lacks it: one place tells it apart, so no
// screen shows the daemon's own words for it, and the app says which side is older.
import { sameBuild } from '@handline/app-core/shared';
import { RpcError, type DaemonClient, type HelloResult } from '@handline/client';

/** The build the app itself is: its git sha and its release version, each null when it has none. */
export type AppBuild = { sha: string | null; version: string | null };
let app: AppBuild = { sha: null, version: null };
/** Set once the shell says what the app is; a page outside the desktop shell leaves both null. */
export const setAppBuild = (b: AppBuild) => void (app = b);

/** The daemon does not serve the method, or does not know the setting key (an older daemon says it only with field `key`). */
export function lacksCall(e: unknown, hello: Pick<HelloResult, 'methods'>): boolean {
  if (!(e instanceof RpcError) || e.code !== 'bad_request') return false;
  const d = e.data ?? {};
  if (d.method || d.field === 'method' || d.unknown === 'setting') return true;
  if (e.method && !hello.methods.some((m) => m.name === e.method)) return true;
  return e.method === 'setting.set' && d.field === 'key';
}

const release = (v: string | null | undefined): number[] | null => {
  const m = /^(\d+)\.(\d+)\.(\d+)/.exec(v ?? '');
  return m ? m.slice(1).map(Number) : null;
};

/** Which side is older when both say a release version; else the daemon, which lacked what the app asked for. */
export function olderSide(daemon: string, appVersion: string | null): 'daemon' | 'app' {
  const d = release(daemon);
  const a = release(appVersion);
  if (!d || !a) return 'daemon';
  const i = d.findIndex((n, k) => n !== a[k]);
  return i >= 0 && d[i] > a[i] ? 'app' : 'daemon';
}

/** The older side when `e` is a call one build lacks and the builds differ; null for any other failure, which shows as it is. */
export function olderCall(e: unknown, hello: HelloResult | null, own: AppBuild = app): 'daemon' | 'app' | null {
  if (!hello || !lacksCall(e, hello)) return null;
  const differ = own.sha ? !sameBuild(hello.daemon, own.sha) : !!own.version && !hello.daemon.startsWith(`${own.version}+`);
  return differ ? olderSide(hello.daemon, own.version) : null;
}

/** `what`: the write's label ("Change setting"), so the line says what did not happen. */
type Told = { side: 'daemon' | 'app'; client: DaemonClient; what: string };
const listeners = new Set<(t: Told) => void>();
/** The screen that says an older build (one toast with Update) listens here. */
export function onOlder(fn: (t: Told) => void): () => void {
  listeners.add(fn);
  return () => void listeners.delete(fn);
}
export const tellOlder = (t: Told) => listeners.forEach((fn) => fn(t));

/** The daemon's machine by name, and the master's device id, which device.update takes (the master updates first). */
export async function olderWhere(client: DaemonClient): Promise<{ name: string; master: string | null }> {
  const [status, list] = await Promise.all([
    client.call('node.status', {}).catch(() => null),
    client.call('devices.list', {}).catch(() => null),
  ]);
  return {
    name: status?.nodes.find((n) => n.self)?.name ?? 'The main computer',
    master: list?.devices.find((d) => d.master)?.id ?? null,
  };
}

/** Updates the master's Handline, as its Update button asks. */
export const updateMaster = (client: DaemonClient, master: string) => client.call('device.update', { device: master });
