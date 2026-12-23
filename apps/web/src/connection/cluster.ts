// The owner's machines, kept so the page finds the master after it moves (docs/several-machines.md section 4): each machine's door from
// node.status, the master last joined and the highest master number seen. The device token stays the one this browser paired with:
// the board's copy carries it to the new master.
import type { KV } from '@handline/app-core/shared';
import {
  above,
  DIRECT_MS,
  highestMaster,
  isPrivateLinkHost,
  onGiveUp,
  TRY_MS,
  type MasterSays,
  type Node,
  type Open,
  type Transport,
} from '@handline/client';

export type Kept = {
  /** Each machine's door, as a WebSocket url. */
  urls: string[];
  /** The url the page last joined a master at. */
  last: string | null;
  /** The highest master seen, and its machine's name. */
  master: (MasterSays & { name: string }) | null;
  /** How many machines node.status lists; one Mac has two doors (loopback and its Tailscale name) but is one machine. */
  machines?: number;
  /** The cluster's name, as its daemon last said it while connected; a removal names it once the daemon refuses. */
  cluster?: string;
};

const KEY = 'machines';

/** What is kept for the machines the page's url belongs to; one browser may know more than one owner's machines. */
export function keptFor(store: KV | null, url: string): Kept {
  const all = readAll(store);
  return all.find((k) => k.urls.includes(url) || k.last === url) ?? { urls: [url], last: null, master: null };
}

export function keep(store: KV | null, url: string, k: Kept): void {
  const rest = readAll(store).filter((o) => !o.urls.includes(url) && o.last !== url && !o.urls.some((u) => k.urls.includes(u)));
  try {
    store?.setItem(KEY, JSON.stringify([k, ...rest]));
  } catch {
    /* blocked: found again this run only */
  }
}

const BOARD = 'board-url';

/** The desktop window's board is `url` now. When it was another (this Mac joined or left a cluster), what is kept for `url` goes: each
 * lists the other's door, so it may name the other board's master, which the one here would be refused for ranking below. */
export function onBoard(store: KV | null, url: string): void {
  if (!store || store.getItem(BOARD) === url) return;
  try {
    const others = readAll(store).filter((k) => !k.urls.includes(url) && k.last !== url);
    store.setItem(KEY, JSON.stringify(others));
    store.setItem(BOARD, url);
  } catch {
    /* blocked: nothing is kept either */
  }
}

function readAll(store: KV | null): Kept[] {
  try {
    const v: unknown = JSON.parse(store?.getItem(KEY) || '[]');
    return Array.isArray(v) ? v.filter(isKept) : [];
  } catch {
    return [];
  }
}

const isKept = (v: unknown): v is Kept => {
  const k = v as Partial<Kept> | null;
  if (!k || !Array.isArray(k.urls) || !k.urls.every((u) => typeof u === 'string')) return false;
  return (k.last === null || typeof k.last === 'string') && (k.machines === undefined || typeof k.machines === 'number');
};

/** A door's url: wss with a certificate, plain ws only where the link is already private (loopback, Tailscale); null otherwise. */
export function doorUrl(door: { addr: string; fp: string }): string | null {
  if (door.fp) return `wss://${door.addr}/rpc`;
  return isPrivateLinkHost(door.addr) ? `ws://${door.addr}/rpc` : null;
}

/** The kept machines after a node.status: every door it lists, the page's own url first. */
export function withNodes(k: Kept, url: string, nodes: Node[]): Kept {
  const doors = nodes.flatMap((n) => (n.door ? [doorUrl(n.door)] : [])).filter((u): u is string => !!u);
  return { ...k, urls: [...new Set([url, ...doors])], machines: new Set(nodes.map((n) => n.id)).size };
}

/** The highest master of the two; a seen one keeps its name when the hello names none. */
export function higher(seen: Kept['master'], said: MasterSays, name?: string): NonNullable<Kept['master']> {
  if (seen && !above(said, seen)) return said.node === seen.node && name ? { ...seen, name } : seen;
  return { ...said, name: name ?? (seen?.node === said.node ? seen.name : '') };
}

/** `open`, given up on after `ms` or when `signal` is: its signal is aborted, so a socket still opening closes, and one that opens later
 * is closed. */
export function within(open: (signal: AbortSignal) => Promise<Transport>, ms: number, signal?: AbortSignal): Promise<Transport> {
  return new Promise((resolve, reject) => {
    const giveUp = new AbortController();
    const end = () => {
      giveUp.abort();
      reject(new Error('no answer'));
    };
    const timer = setTimeout(end, ms);
    const off = onGiveUp(signal, end);
    open(giveUp.signal)
      .then((got) => (giveUp.signal.aborted ? got.close() : resolve(got)), reject)
      .finally(() => {
        clearTimeout(timer);
        off();
      });
  });
}

/** Chromium holds back a page's new WebSocket for 1 to 5 s once many of the page's failed in the last minutes, whatever their address, and
 * a reload keeps the count. A door cut at DIRECT_MS is then cut before it was tried, so an outage of minutes would outlast itself. */
const HELD_BACK_MS = 5_000;
const HELD_FOR_MS = 6 * 60_000;
const MANY = 5;
/** A try while held back: the master's door, the look at the others, the door found and the relay, each with its wait. */
const LONG_TRY_MS = 30_000;

/** When the window's last MANY connects that failed did, all its clusters' together, kept over a reload as Chromium's count is. */
const FAILED = 'connects-failed';
function failedAt(): number[] {
  try {
    const v: unknown = JSON.parse(sessionStorage.getItem(FAILED) ?? '[]');
    return Array.isArray(v) ? v.filter((t) => typeof t === 'number') : [];
  } catch {
    return [];
  }
}
function noteFailed(): void {
  try {
    const last = [...failedAt(), Date.now()].slice(-MANY);
    sessionStorage.setItem(FAILED, JSON.stringify(last));
  } catch {
    /* blocked: a door is given its plain time */
  }
}
function heldBack(): boolean {
  const at = failedAt();
  return at.length === MANY && Date.now() - at[0] < HELD_FOR_MS;
}

/** How long a door is given: `ms`, and while Chromium may hold the page's sockets back, that time too. */
export const patience = (ms: number) => ({
  doorMs: () => (heldBack() ? ms + HELD_BACK_MS : ms),
  /** A whole try's deadline (Backoff.tryMs). */
  tryMs: () => (heldBack() ? LONG_TRY_MS : TRY_MS),
  /** `connect`, its failure counted. */
  of: <T>(connect: Promise<T>): Promise<T> =>
    connect.catch((e: unknown) => {
      noteFailed();
      throw e;
    }),
});

/** `direct`, and when it fails, the master over the relay through this Mac's daemon (`relay`, asked then; null for none), else the
 * first reason. */
export async function orRelay(o: {
  direct: () => Promise<Transport>;
  relay: () => string | null;
  open: (url: string) => Promise<Transport>;
}): Promise<{ transport: Transport; relayed: boolean }> {
  try {
    return { transport: await o.direct(), relayed: false };
  } catch (e) {
    const relay = o.relay();
    if (!relay) throw e;
    const transport = await o.open(relay).catch(() => {
      throw e;
    });
    return { transport, relayed: true };
  }
}

/** The page's connect: the master it last joined, else the kept machine that answers as the highest master not below the one seen, else
 * the master over the relay. `at` is the url of the master joined, null over the relay, whose door is no master's address. */
export function masterConnect(o: {
  url: string;
  kept: () => Kept;
  open: Open;
  token: string | undefined;
  relay?: () => string | null;
  directMs?: number;
}) {
  let at = o.kept().last ?? o.url;
  let refused: string | null = null;
  let relayed = false;
  const relay = () => o.relay?.() ?? null;
  // A door off this network may never answer: where the relay or a look at the other machines is tried next, it is given up on, so
  // both fit in one try.
  const wait = patience(o.directMs ?? DIRECT_MS);
  const bounded: Open = (u, signal) => within((s) => o.open(u, s), wait.doorMs(), signal);
  const others = (past: string) => o.kept().urls.filter((u) => u !== past && u !== relay());
  const open: Open = o.relay ? bounded : o.open;
  return {
    at: () => (relayed ? null : at),
    below: () => {
      if (!relayed) refused = at;
    },
    tryMs: wait.tryMs,
    connect: async (signal?: AbortSignal): Promise<Transport> => {
      const got = await wait.of(orRelay({ direct: () => direct(signal), relay, open: (u) => o.open(u, signal) }));
      relayed = got.relayed;
      return got.transport;
    },
  };
  async function direct(signal?: AbortSignal): Promise<Transport> {
    const skip = refused;
    refused = null;
    // The relay door was this Mac's own door while it was the master, so the page may have kept it.
    if (at === relay()) {
      if (!(await look(at, signal))) throw new Error('No device answers as the main computer');
    } else if (skip !== at) {
      try {
        return await (others(at).length ? bounded : open)(at, signal);
      } catch (e) {
        const found = await look(at, signal);
        if (!found) throw e;
      }
    } else if (!(await look(skip, signal))) throw new Error('No device answers as the main computer');
    return open(at, signal);
  }
  async function look(past: string, signal?: AbortSignal): Promise<boolean> {
    const urls = others(past);
    const best = urls.length
      ? await highestMaster({ urls, open: o.open, token: o.token, client: 'web-pc', floor: o.kept().master, askMs: wait.doorMs(), signal })
      : null;
    if (best) at = best.url;
    return !!best;
  }
}

/** The kept machines of one page: read by its connect at each try, changed by hello and node.status, saved as they change. */
export class Machines {
  private k: Kept;
  private listeners = new Set<() => void>();
  private store: KV | null;
  readonly url: string;
  constructor(store: KV | null, url: string) {
    this.store = store;
    this.url = url;
    this.k = keptFor(store, url);
  }
  get = (): Kept => this.k;
  /** The master over the relay (ShellCluster.relay), as the desktop shell last said it; never kept. */
  relay = (): string | null => this.relayAt;
  private relayAt: string | null = null;
  relaySaid(url: string | undefined): void {
    this.relayAt = url ?? null;
  }
  subscribe = (f: () => void): (() => void) => {
    this.listeners.add(f);
    return () => void this.listeners.delete(f);
  };
  private set(k: Kept): void {
    this.k = k;
    keep(this.store, this.url, k);
    for (const f of this.listeners) f();
  }
  /** A hello at `at` (null: over the relay) named this master. */
  joined(at: string | null, said: MasterSays): void {
    this.set({ ...this.k, last: at ?? this.k.last, master: higher(this.k.master, said) });
  }
  /** The cluster's name from a hello. */
  named(cluster: string): void {
    if (cluster && cluster !== this.k.cluster) this.set({ ...this.k, cluster });
  }
  /** node.status: every door, and the master's name. */
  seen(st: { master: { id: string; number: number }; nodes: Node[] }): void {
    const k = withNodes(this.k, this.url, st.nodes);
    const name = st.nodes.find((n) => n.id === st.master.id)?.name;
    this.set({ ...k, master: higher(k.master, { node: st.master.id, number: st.master.number }, name) });
  }
}
