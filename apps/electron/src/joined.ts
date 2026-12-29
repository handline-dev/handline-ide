// A home that joined a master, as a cluster engine's does (clusters.ts; docs/several-machines.md section 4): what it keeps of its masters,
// and the shell's connection to the master it obeys, with the device token it joined with. Only a master listens.
import fs from 'node:fs';
import path from 'node:path';
import {
  ASK_MS,
  DIRECT_MS,
  DaemonClient,
  RpcError,
  highestMaster,
  listenerUrl,
  masterOf,
  webSocketTransport,
  type MasterSays,
  type Transport,
} from '@handline/client';
import { pinnedWebSocketTransport } from '@handline/client-node';
import { doorsOf, type Door, type Master } from '#src/mode.ts';
import { protectedDir } from '#src/pair.ts';

/** What a runner's home keeps of its masters: the one it obeys (its credential, with this machine's device token there) and the
 * owner's other machines, as its last heartbeat's answer listed them (master-doors.json). */
export interface Joined {
  master: Master;
  /** The master number it obeys: an app goes to none below it. */
  floor: MasterSays | null;
  doors: Door[];
  /** The other addresses of `master`'s own door, when its list has more than one; they are in `doors` too. */
  also?: Door[];
  /** The home was made that cluster's master: `master` is its own door on this machine (ledOf). */
  led?: true;
}

const readJson = (file: string): unknown => {
  try {
    return JSON.parse(fs.readFileSync(file, 'utf8'));
  } catch {
    return null;
  }
};

/** The address each credential's master last answered at, by its token: the daemon's list puts no working one first. */
const answered = new Map<string, string>();
let ledElsewhere: () => void = () => {};

/** `f` runs when another of the master's addresses than the one it was led by has answered: what was loaded at that one moves. */
export const onAnotherAddress = (f: () => void): void => {
  ledElsewhere = f;
};

/** The master this home joined, null when it joined none (a master's home, or one that never lent itself). */
export function joinedOf(userHome: string, home: string): Joined | null {
  const dir = protectedDir(userHome, home);
  const m = readJson(path.join(dir, 'master', 'credential')) as Record<string, unknown> | null;
  if (!m || typeof m.token !== 'string' || !m.token || typeof m.device !== 'string') return null;
  // The daemon keeps a list of doors (addrs); a credential kept before that holds one (master). All of them are the master's.
  const addrs = (Array.isArray(m.addrs) ? m.addrs : [m.master]).filter((a) => a !== '' && a !== undefined);
  // Lower case, as a URL's host comes back: a Mac's own name.local is often capitalised.
  const own = addrs.flatMap((addr) => doorsOf([{ addr: typeof addr === 'string' ? addr.toLowerCase() : addr, fp: m.fp }]) ?? []);
  const door = own.find((d) => d.addr === answered.get(m.token as string)) ?? own[0];
  if (!door && !(addrs.length === 0 && Array.isArray(m.keys) && m.keys.length)) return null;
  return {
    master: { host: door?.addr ?? '', fingerprint: door?.fp || null, token: m.token, device: m.device },
    floor: typeof m.node === 'string' && m.node && typeof m.number === 'number' ? { node: m.node, number: m.number } : null,
    doors: [...own.filter((d) => d !== door), ...othersOf(home)],
    ...(own.length > 1 ? { also: own.filter((d) => d !== door) } : {}),
  };
}

/** The engine home's own node id (node_id), '' before it has one. */
export function nodeIdOf(home: string): string {
  try {
    return fs.readFileSync(path.join(home, 'node_id'), 'utf8').trim();
  } catch {
    return '';
  }
}

export interface Removed {
  /** The worktrees whose work it could not push. */
  kept: string[];
  /** The cluster's name as its master last said it; '' when it never heard one. */
  cluster: string;
  /** The remover and the master's removal time, when the refusal identified both. */
  by?: string;
  at?: number;
}

const removedPath = (userHome: string, home: string) => path.join(protectedDir(userHome, home), 'master', 'removed');

/** The mark a runner leaves in its home once its master no longer knows its device (joined.go Removed); null for none. */
export function removedOf(userHome: string, home: string): Removed | null {
  const r = readJson(removedPath(userHome, home)) as { kept?: unknown; cluster?: unknown; by?: unknown; at?: unknown } | null;
  if (!r) return null;
  const { at, by } = r;
  const validTime = typeof at === 'number' && Number.isSafeInteger(at) && at > 0;
  const details = validTime && typeof by === 'string' && by.trim() ? { by, at } : {};
  return {
    kept: Array.isArray(r.kept) ? r.kept.filter((k): k is string => typeof k === 'string') : [],
    cluster: typeof r.cluster === 'string' ? r.cluster : '',
    ...details,
  };
}

/** Clears the mark once the app has said it: a home back on its own board keeps it until then. */
export const clearRemoved = (userHome: string, home: string): void => fs.rmSync(removedPath(userHome, home), { force: true });

/** The owner's other machines as the home's last heartbeat's answer listed them (master-doors.json), without itself. */
function othersOf(home: string): Door[] {
  const self = nodeIdOf(home);
  const listed = readJson(path.join(home, 'master-doors.json'));
  const others = (Array.isArray(listed) ? listed : []) as { node?: unknown }[];
  return others.filter((d) => !self || d.node !== self).flatMap((d) => doorsOf([d]) ?? []);
}

/** A home made its cluster's master (node.promote): reached at `door` on this machine with its own device's token, the one it joined
 * with, kept where a master keeps it; null for a home that was not. A master outranked joins again, and joinedOf reads it then. */
export function ledOf(userHome: string, home: string, door: string): Joined | null {
  const o = ownOf(userHome, home);
  return o && { master: { host: door, fingerprint: null, ...o }, floor: null, doors: othersOf(home), led: true };
}

/** The master's own device on this machine, as the daemon keeps it (joined.go Own): the device of this Mac's row, its token; null
 * when the home keeps none (a runner, or a master with no network door). */
export function ownOf(userHome: string, home: string): { token: string; device: string } | null {
  const dir = protectedDir(userHome, home);
  const o = readJson(path.join(dir, 'master', 'own')) as Record<string, unknown> | null;
  if (!o || typeof o.token !== 'string' || !o.token || typeof o.device !== 'string') return null;
  return { token: o.token, device: o.device };
}

const open = (url: string, fp: string, signal?: AbortSignal): Promise<Transport> =>
  fp ? pinnedWebSocketTransport(url, fp, signal) : webSocketTransport(url, signal);

/** Says hello at the master it obeys and at each of the owner's machines at once, each certificate pinned, and answers the one that
 * is master with the highest number, not below the one obeyed; when none answers so, the one behind `relay`, the home's relay door
 * (its daemon's loopback port, docs/relay.md); null when that is not one either. */
export async function findMaster(
  j: Joined,
  {
    relay = () => null,
    ask = highestMaster,
    signal,
  }: { relay?: () => string | null; ask?: typeof highestMaster; signal?: AbortSignal } = {},
): Promise<Master | null> {
  const doors = j.master.host ? [{ addr: j.master.host, fp: j.master.fingerprint ?? '' }, ...j.doors] : j.doors;
  const direct = await askAt(j, doors, {
    ask,
    askMs: relay() ? DIRECT_MS : ASK_MS - DIRECT_MS, // the look and the open after it fit in one try of the connection (TRY_MS)
    signal,
  });
  const door = direct ? null : relay(); // asked now: the direct doors took a while
  return direct ?? (door ? askAt(j, [{ addr: door, fp: '' }], { ask, askMs: DIRECT_MS, signal }) : null);
}

async function askAt(
  j: Joined,
  doors: Door[],
  { ask, askMs, signal }: { ask: typeof highestMaster; askMs: number; signal?: AbortSignal },
): Promise<Master | null> {
  if (!doors.length) return null;
  const fps = new Map<string, string>();
  // The first one kept: the credential's certificate is not replaced by what the home lists for the same address.
  for (const d of doors) {
    const url = listenerUrl(d.addr, { pinned: d.fp !== '' });
    if (!fps.has(url)) fps.set(url, d.fp);
  }
  const mine = [j.master.host, ...(j.also ?? []).map((d) => d.addr)];
  const masters = new Set(mine.map((addr) => [...fps.keys()].find((url) => new URL(url).host === addr)));
  const best = await ask({
    urls: [...fps.keys()],
    open: (url, s) => open(url, fps.get(url) ?? '', s),
    token: j.master.token,
    client: 'electron',
    floor: j.floor,
    askMs,
    signal,
    groupOf: (url) => (masters.has(url) ? 'master' : url),
  });
  if (!best) return null;
  const fp = fps.get(best.url) ?? '';
  const host = new URL(best.url).host;
  if (masters.has(best.url)) {
    answered.set(j.master.token, host);
    if (host !== j.master.host) ledElsewhere();
  }
  return { ...j.master, host, fingerprint: fp || null };
}

/** The node of the master at any of `hosts` (a join link's), as its hello names it; '' when none answers in time or names one. */
export async function masterNodeAt(hosts: string[], fp: string, askMs = ASK_MS): Promise<string> {
  const asked = hosts.map(async (host) => (await nodeAt(host, fp, askMs)) || Promise.reject(new Error('none')));
  return Promise.any(asked).catch(() => '');
}

async function nodeAt(host: string, fp: string, askMs: number): Promise<string> {
  const c = new DaemonClient({
    client: 'electron',
    connect: (s) => open(listenerUrl(host, { pinned: fp !== '' }), fp, s),
    reconnect: false,
  });
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    const hello = await Promise.race([
      c.start(),
      new Promise<never>((_, no) => (timer = setTimeout(() => no(new Error('no answer')), askMs))),
    ]);
    return masterOf(hello)?.node ?? '';
  } catch {
    return '';
  } finally {
    clearTimeout(timer);
    c.close();
  }
}

/** Whether the master this home joined refuses its device: it was removed there. False when the master does not answer. */
export async function refusedBy(j: Joined, { askMs = ASK_MS, dial = open } = {}): Promise<boolean> {
  if (!j.master.host) return false;
  const doors = [{ addr: j.master.host, fp: j.master.fingerprint ?? '' }, ...(j.also ?? [])];
  const said = await Promise.all(doors.map((d) => refusedAt({ ...d, token: j.master.token }, askMs, dial)));
  return said.some(Boolean);
}

async function refusedAt({ addr, fp, token }: Door & { token: string }, askMs: number, dial: typeof open): Promise<boolean> {
  const url = listenerUrl(addr, { pinned: fp !== '' });
  const c = new DaemonClient({ client: 'electron', connect: (s) => dial(url, fp, s), token, reconnect: false });
  const timer = setTimeout(() => c.close(), askMs);
  try {
    await c.start();
    return false;
  } catch (e) {
    return e instanceof RpcError && e.gate === 'unpaired';
  } finally {
    clearTimeout(timer);
    c.close();
  }
}

/** The shell's own connection to the master: each connect looks for it again, so it follows the master when it moves. `relay`
 * is the home's relay door then, null while its daemon does not run. */
export const masterTransport =
  (j: Joined, relay: () => string | null) =>
  async (signal?: AbortSignal): Promise<Transport> => {
    const m = await findMaster(j, { relay, signal });
    if (!m) throw new Error('The main computer does not answer');
    return open(listenerUrl(m.host, { pinned: m.fingerprint !== null }), m.fingerprint ?? '', signal);
  };

/** The shell's connection for this Mac's own home: its daemon on `local` as the founder (its key), or, once that daemon is a runner (its
 * cluster's master moved to another Mac), the master it obeys with this Mac's device token there. Each connect looks again, and its
 * hello says what that connect chose. */
export function ownConnection(o: {
  userHome: string;
  home: string;
  local: (signal?: AbortSignal) => Promise<Transport>;
  key: () => string | null;
  founder: boolean;
  /** The home's relay door (masterTransport). */
  relay: () => string | null;
  remote?: typeof masterTransport;
}) {
  const remote = o.remote ?? masterTransport;
  let chosen: Joined | null = null;
  return {
    connect: (signal?: AbortSignal): Promise<Transport> => {
      chosen = joinedOf(o.userHome, o.home);
      return chosen ? remote(chosen, o.relay)(signal) : o.local(signal);
    },
    key: () => (chosen ? null : o.key()),
    token: () => chosen?.master.token,
    founder: () => !chosen && o.founder,
  };
}
