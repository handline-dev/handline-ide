// What the app last read, kept on the device, so a launch that cannot reach the daemon opens on it instead of an empty frame.
import { defaultShouldDehydrateQuery, dehydrate, hydrate, type QueryClient } from '@tanstack/react-query';
import type { KV, KeptCaller, Store } from '@handline/app-core/shared';
import { port } from '#src/port.ts';
import { mapChat, type ChatPages } from '#src/chat-events.ts';
import { qk, reads } from '#src/reads.ts';
import { failedTo, onOperation, rememberOperation, type Operation } from '#src/send-ops.ts';
import { OFFLINE_CHAT } from '#src/offline/chat.ts';

const MAX = 3_000_000; // characters; a bigger cache is not kept rather than crowd out the rest of the device's storage
const SAVE_AFTER = 30_000;
/** Reads never kept, as a device's storage may be a file agents can read: the accounts' and the owner's emails, and the environment values among the
 * settings, which may be keys. */
// Not kept across loads: private reads.
const PRIVATE = new Set<unknown>([reads['accounts.list'].resource, reads['settings.list'].resource, reads['signin.status'].resource]);
/** A file's bytes (useFile's key starts so): a file of an agent's, and one picture is more than MAX. */
const FILE = 'file.get';
const keptRead = (key: readonly unknown[]) => key[0] !== FILE && key[0] !== OFFLINE_CHAT && !PRIVATE.has(key[2]);

const keys = (daemon: string) => ({ caller: `kept:caller:${daemon}`, cache: `kept:cache:${daemon}`, unsent: `kept:unsent:${daemon}` });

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
  write(kv, k.unsent, '');
}

/** What is kept of the messages that did not go; none after `forgetKept`. */
function keptUnsent(kv: KV, daemon: string): Operation[] {
  const { unsent } = keys(daemon);
  const v = read<unknown>(kv, unsent);
  return Array.isArray(v) ? (v as Operation[]) : [];
}

/** Keeps each message that did not go, with what its Retry sends, as soon as it fails and until it is sent or discarded: a retry still out is
 * kept as not sent, since its operation cannot go twice. One at a time over what is kept, since another window of the app keeps its own there. */
const keepUnsent = (kv: KV, daemon: string) =>
  onOperation((o, now) => {
    if (o.daemon !== daemon) return;
    const { unsent } = keys(daemon);
    const was = keptUnsent(kv, daemon);
    const rest = was.filter((x) => x.message.id !== o.message.id && x.op !== o.op);
    const retried = rest.length < was.length;
    if (now === 'gone' ? !retried : o.message.state !== 'failed' && !retried) return;
    const message = { ...o.message, state: 'failed' };
    write(kv, unsent, now === 'gone' ? rest : [...rest, { ...o, message }]);
  });

/** The kept chats hold the failed messages that are kept as such, and no other: one sent or discarded after the chats were kept is gone. */
function showUnsent(qc: QueryClient, daemon: string): void {
  for (const [key, chat] of qc.getQueriesData<ChatPages>({ queryKey: qk.resource(daemon, 'chat.page') })) {
    if (!chat) continue;
    const agent = String(key.at(-1));
    const unsent = failedTo(daemon, agent);
    const sent = (m: { id: number; state: string }) => m.id > 0 || m.state !== 'failed';
    qc.setQueryData<ChatPages>(
      key,
      mapChat(chat, (page, i) => ({ ...page, messages: [...page.messages.filter(sent), ...(i === 0 ? unsent : [])] })),
    );
  }
}

/** Fills the store and the query cache from what was kept for `daemon`; returns whether anything was. */
export function restoreKept({ kv, daemon, store, qc }: { kv: KV; daemon: string; store: Store; qc: QueryClient }): boolean {
  const k = keys(daemon);
  const unsent = keptUnsent(kv, daemon);
  for (const o of unsent) rememberOperation(o);
  const caller = read<KeptCaller>(kv, k.caller);
  if (!caller?.served?.length) return false;
  store.restore(caller);
  const cache = read<unknown>(kv, k.cache);
  if (cache) {
    hydrate(qc, cache);
    showUnsent(qc, daemon);
    // Kept data shows until the daemon answers, but none of it counts as fresh: a fed read is never stale by time, and the first open is
    // not a resume, so without this a view opened on kept data would keep it until that data's next event.
    void qc.invalidateQueries({ refetchType: 'none' });
  }
  return true;
}

/** Keeps the caller and the read data for `daemon` while the daemon answers: a few seconds after a change, and when the app is about to go. */
export function keepData({ kv, daemon, store, qc }: { kv: KV; daemon: string; store: Store; qc: QueryClient }): () => void {
  const k = keys(daemon);
  let timer: ReturnType<typeof setTimeout> | undefined;
  const save = () => {
    timer = undefined;
    if (store.conn !== 'open') return;
    const caller = store.caller();
    if (!caller) return;
    write(kv, k.caller, caller);
    write(kv, k.cache, dehydrate(qc, { shouldDehydrateQuery: (q) => defaultShouldDehydrateQuery(q) && keptRead(q.queryKey) }));
  };
  const soon = () => {
    timer ??= setTimeout(save, SAVE_AFTER);
  };
  const offCache = qc.getQueryCache().subscribe(soon);
  const offStore = store.subscribe(soon);
  const offLeave = port().onLeave(save);
  const offUnsent = keepUnsent(kv, daemon);
  return () => {
    offCache();
    offStore();
    offLeave();
    offUnsent();
    if (timer) clearTimeout(timer);
  };
}
