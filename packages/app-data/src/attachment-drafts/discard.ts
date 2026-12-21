import type { Store } from '@handline/app-core/shared';
import { port } from '#src/port.ts';
import { newOperationId } from '#src/send-ops.ts';
import type { DraftKey } from '#src/kept-files.ts';

const queueName = (daemon: string, person: string) => `attachment-discard/${JSON.stringify([daemon, person])}`;
const read = (name: string) => port().kept.read<string[]>(name, []);

async function change(name: string, update: (keys: string[]) => string[]) {
  const save = () => {
    const next = update(read(name));
    port().kept.write(name, next.length ? next : undefined);
    if (JSON.stringify(read(name)) !== JSON.stringify(next)) throw new Error('Could not save the attachment discard');
  };
  const locks = globalThis.navigator?.locks;
  if (locks) await locks.request(name, save);
  else save();
}

const running = new WeakMap<Store, { again: boolean }>();

async function acknowledge(store: Store, name: string, drafts: string[]) {
  await store.client.call('attachment.discard', { drafts, request_id: newOperationId() });
  await change(name, (keys) => keys.filter((key) => !drafts.includes(key)));
}

function flush(store: Store, daemon: string): void {
  const pending = running.get(store);
  if (pending) {
    pending.again = true;
    return;
  }
  const drain = async () => {
    const person = store.me;
    if (!person || store.conn !== 'open' || !store.can('attachment.discard')) return;
    const name = queueName(daemon, person);
    while (store.conn === 'open' && store.me === person) {
      const drafts = read(name).slice(0, 20);
      if (!drafts.length) return;
      await acknowledge(store, name, drafts);
    }
  };
  const flight = { again: false };
  running.set(store, flight);
  void Promise.resolve().then(async () => {
    do {
      flight.again = false;
      await drain().catch(() => {});
    } while (flight.again);
    running.delete(store);
  });
}

/** Gives up draft keys durably before letting a retry or restore start another upload. */
export async function discardDrafts({
  store,
  daemon,
  drafts,
  waitForDaemon = false,
}: {
  store: Store;
  daemon: string;
  drafts: DraftKey[];
  waitForDaemon?: boolean;
}) {
  if (!drafts.length) return;
  const groups = new Map<string, string[]>();
  for (const draft of drafts) {
    const name = queueName(draft.daemon, draft.person);
    groups.set(name, [...(groups.get(name) ?? []), draft.key]);
  }
  await Promise.all([...groups].map(([name, group]) => change(name, (keys) => [...new Set([...keys, ...group])])));
  const name = queueName(daemon, store.me);
  const current = groups.get(name);
  if (!current || !store.can('attachment.discard')) return;
  if (!waitForDaemon) {
    flush(store, daemon);
    return;
  }
  for (let offset = 0; offset < current.length; offset += 20) await acknowledge(store, name, current.slice(offset, offset + 20));
}

/** An offline discard is sent when this person next connects to the daemon. */
export function drainAttachmentDiscards(store: Store, daemon: string): () => void {
  let openPerson = '';
  const check = () => {
    const person = store.conn === 'open' && store.can('attachment.discard') ? store.me : '';
    if (person && person !== openPerson) flush(store, daemon);
    openPerson = person;
  };
  const off = store.subscribe(check);
  check();
  return off;
}
