import { DaemonClient, buildPairLink, RpcError, redeemPairing, webSocketTransport, type Open, type Transport } from '@handline/client';
import { codeFrom, type Invite } from '@handline/app-core/devices';
import type { KV } from '@handline/app-core/shared';
import { shell } from '#src/shell.ts';

/** The desktop shell holds this page's token, in memory: none is read from or written to the page's storage, a file on disk. */
const heldByShell = (): boolean => !!shell()?.token;

const key = (url: string) => `token:${url}`;
// The device a token is for, by the address it was paired at; and per cluster (its master's node id) once the cluster named itself, with
// every door it listed, so another address of the same cluster needs no pairing. Only an address the cluster listed reuses its token.
const deviceKey = (url: string) => `device:${url}`;
const clusterKey = (master: string) => `cluster:${master}`;
const doorKey = (url: string) => `cluster-of:${url}`;

const read = (store: KV | null, k: string): string | null => {
  try {
    return store?.getItem(k) || null;
  } catch {
    return null;
  }
};
const write = (store: KV | null, k: string, v: string) => {
  try {
    store?.setItem(k, v);
  } catch {
    /* blocked: kept for this run only */
  }
};
type Held = { token: string; device: string | null; doors: string[] };
const heldBy = (store: KV | null, master: string | null): Held | null => {
  const held = master ? read(store, clusterKey(master)) : null;
  try {
    const h = held ? (JSON.parse(held) as Partial<Held>) : null;
    return h && typeof h.token === 'string'
      ? { token: h.token, device: typeof h.device === 'string' ? h.device : null, doors: Array.isArray(h.doors) ? h.doors : [] }
      : null;
  } catch {
    return null;
  }
};
/** What the cluster holds for `url`, only while its last door list names `url`: a door it dropped gets nothing. */
const clusterOf = (store: KV | null, url: string): Held | null => {
  const door = read(store, doorKey(url));
  const h = heldBy(store, door);
  return h?.doors.includes(url) ? h : null;
};

/** A connected cluster named its master and doors: what this address holds is kept for the cluster with that door list, replacing the
 *  last one, and each door points to it. The desktop app's record has no token. */
export function rememberCluster({ store, url, master, doors }: { store: KV | null; url: string; master: string; doors: string[] }): void {
  const was = clusterOf(store, url);
  const token = heldByShell() ? '' : (read(store, key(url)) ?? was?.token);
  if (!token && !heldByShell()) return;
  const list = [...new Set([url, ...doors])];
  write(store, clusterKey(master), JSON.stringify({ token, device: read(store, deviceKey(url)) ?? was?.device ?? null, doors: list }));
  for (const d of list) write(store, doorKey(d), master);
}

/** The device this client held for the daemon at `url` (its address's, else its cluster's), sent when it pairs again. */
export const heldDevice = (store: KV | null, url: string): string | null =>
  read(store, deviceKey(url)) ?? clusterOf(store, url)?.device ?? null;

/** The network listener serves its socket at /rpc; the Python daemon's own port has no path and takes no token. */
export const needsToken = (url: string): boolean => {
  try {
    return new URL(url).pathname === '/rpc';
  } catch {
    return false;
  }
};

/** The token for `url`: the shell's in the desktop app; in a browser its own, else its cluster's when the cluster listed this address as one of its doors. */
export function loadToken(store: KV | null, url: string): string | null {
  const held = shell()?.token;
  if (held) return held();
  return read(store, key(url)) ?? (clusterOf(store, url)?.token || null);
}

/** The link Open in the Handline app opens: the same listener (`host` is host:port) and code, for the Mac app. */
/** Where a device gets Handline. */
export const DOWNLOAD = 'https://handline.dev/download';

export const appLink = (host: string, i: Invite): string =>
  buildPairLink({ host, code: i.code, fp: i.fp, ...(i.signer ? { signer: i.signer } : {}), ...(i.more ? { more: i.more } : {}) });

/** What the device list calls this browser: the browser on the system, so the person can tell which one to revoke. */
export function deviceName(agent: string = navigator.userAgent): string {
  const browser = /Edg\//.test(agent)
    ? 'Edge'
    : /Firefox\//.test(agent)
      ? 'Firefox'
      : /Chrome\//.test(agent)
        ? 'Chrome'
        : /Safari\//.test(agent)
          ? 'Safari'
          : 'Browser';
  const system = /iPhone|iPad/.test(agent)
    ? 'iPhone'
    : /Android/.test(agent)
      ? 'Android'
      : /Mac OS/.test(agent)
        ? 'Mac'
        : /Windows/.test(agent)
          ? 'Windows'
          : /Linux/.test(agent)
            ? 'Linux'
            : '';
  return system ? `${browser} on ${system}` : browser;
}

/** Trades the pasted code for a device token and keeps it for this listener. Throws the daemon's own sentence on a refusal. */
export async function pairWith({
  url,
  pasted,
  store,
  open = webSocketTransport,
  name = 'Handline desktop',
}: {
  url: string;
  pasted: string;
  store: KV | null;
  open?: (url: string) => Promise<Transport>;
  name?: string;
}): Promise<string> {
  const { token, device } = await redeemPairing({
    connect: () => open(url),
    code: codeFrom(pasted),
    deviceName: name,
    timeoutMs: undefined,
    replaces: heldDevice(store, url) ?? undefined,
  });
  write(store, key(url), token);
  write(store, deviceKey(url), device);
  return token;
}

/** A refused token goes, its address's and its cluster's when the cluster holds that same token; the device id stays, so pairing again
 *  replaces that device. */
export function forgetToken(store: KV | null, url: string): void {
  if (heldByShell()) return;
  const refused = loadToken(store, url);
  const held = clusterOf(store, url);
  write(store, key(url), ''); // KV has no remove; an empty value reads as none
  if (held && held.token === refused) write(store, clusterKey(read(store, doorKey(url))!), JSON.stringify({ ...held, token: '' }));
  if (held?.device && !read(store, deviceKey(url))) write(store, deviceKey(url), held.device);
}

/** What the listener says of this token when it no longer knows it: only its fixed `unpaired` refusal counts, with who removed the device and
 * when (Unix seconds) if it says; null while it knows the token or cannot be reached. */
export async function tokenRefusal(url: string, token: string, open: Open): Promise<{ removed: boolean; by?: string; at?: number } | null> {
  const c = new DaemonClient({ client: 'web-pc', token, connect: (s) => open(url, s) });
  try {
    await c.start();
    return null;
  } catch (e) {
    if (!(e instanceof RpcError) || e.gate !== 'unpaired') return null;
    const { removed, by, at } = e.data ?? {};
    return {
      removed: removed === true,
      by: typeof by === 'string' && by ? by : undefined,
      at: typeof at === 'number' && at > 0 ? at : undefined,
    };
  } finally {
    c.close();
  }
}
