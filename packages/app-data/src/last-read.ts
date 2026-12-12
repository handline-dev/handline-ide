// What the app last read, kept on the device, so a launch that cannot reach the daemon opens on it instead of an empty frame.
import { defaultShouldDehydrateQuery, dehydrate, hydrate, type QueryClient } from '@tanstack/react-query';
import type { KV, KeptCaller, Store } from '@handline/app-core/shared';
import { reads } from '#src/reads.ts';

const MAX = 3_000_000; // characters; a bigger cache is not kept rather than crowd out the rest of the device's storage
const SAVE_AFTER = 30_000;
/** Reads never kept, as a device's storage may be a file agents can read: the accounts' and the owner's emails, and the environment values among the
 * settings, which may be keys. */
// Not kept across loads: private reads, and what is heard while the page is open (qk.taskMade).
const PRIVATE = new Set<unknown>([
  reads['accounts.list'].resource,
  reads['settings.list'].resource,
  reads['signin.status'].resource,
  'task-made',
]);

const keys = (daemon: string) => ({ caller: `kept:caller:${daemon}`, cache: `kept:cache:${daemon}` });

function read<T>(kv: KV, k: string): T | null {
  try {
    const v = kv.getItem(k);
    return v ? (JSON.parse(v) as T) : null;
  } catch {
    return null;
  }
}

function write(kv: KV, k: string, v: unknown): void {
  try {
    const s = JSON.stringify(v);
    kv.setItem(k, s.length <= MAX ? s : ''); // an older copy would pair with a newer caller
  } catch {
    // a full storage keeps the older copy
  }
}

/** Forgets what was kept for `daemon`: the device was refused or paired again. */
export function forgetKept(kv: KV, daemon: string): void {
  const k = keys(daemon);
  write(kv, k.caller, '');
  write(kv, k.cache, '');
}

/** Fills the store and the query cache from what was kept for `daemon`; returns whether anything was. */
export function restoreKept({ kv, daemon, store, qc }: { kv: KV; daemon: string; store: Store; qc: QueryClient }): boolean {
  const k = keys(daemon);
  const caller = read<KeptCaller>(kv, k.caller);
  if (!caller?.served?.length) return false;
  store.restore(caller);
  const cache = read<unknown>(kv, k.cache);
  if (cache) {
    hydrate(qc, cache);
    // Kept data shows until the daemon answers, but none of it counts as fresh: a fed read is never stale by time, and the first open is
    // not a resume, so without this a view opened on kept data would keep it until that data's next event.
    void qc.invalidateQueries({ refetchType: 'none' });
  }
  return true;
}

/** Keeps the caller and the read data for `daemon` while the daemon answers: a few seconds after a change, and when the page goes. */
export function keepData({ kv, daemon, store, qc }: { kv: KV; daemon: string; store: Store; qc: QueryClient }): () => void {
  const k = keys(daemon);
  let timer: ReturnType<typeof setTimeout> | undefined;
  const save = () => {
    timer = undefined;
    if (store.conn !== 'open') return;
    const caller = store.caller();
    if (!caller) return;
    write(kv, k.caller, caller);
    write(kv, k.cache, dehydrate(qc, { shouldDehydrateQuery: (q) => defaultShouldDehydrateQuery(q) && !PRIVATE.has(q.queryKey[2]) }));
  };
  const soon = () => {
    timer ??= setTimeout(save, SAVE_AFTER);
  };
  const offCache = qc.getQueryCache().subscribe(soon);
  const offStore = store.subscribe(soon);
  const onHide = () => save();
  globalThis.addEventListener?.('pagehide', onHide);
  globalThis.addEventListener?.('beforeunload', onHide);
  return () => {
    offCache();
    offStore();
    globalThis.removeEventListener?.('pagehide', onHide);
    globalThis.removeEventListener?.('beforeunload', onHide);
    if (timer) clearTimeout(timer);
  };
}
