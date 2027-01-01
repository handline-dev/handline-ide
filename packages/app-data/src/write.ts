// `useWrite`: the one door every UI write goes through. An authored write edits the cache first and puts
// it back if the daemon refuses; a decided write leaves the cache alone and is shown by its pending mark.
import { useCallback, useRef } from 'react';
import { useMutation, useMutationState, useQueryClient, type QueryClient } from '@tanstack/react-query';
import { useStore } from '@handline/app-react';
import type { Store } from '@handline/app-core/shared';
import type { AgentDetail, AgentView, CallParams, MethodName, Methods } from '@handline/client';
import { provisionalId, replace } from '#src/cache.ts';
import { useData } from '#src/data-context.ts';
import { qk, reads, type Key, type NOT_QUERIES, type ReadMethod } from '#src/reads.ts';
import { AT_ONCE, NOT_FOR_STRUCTURED, type NOT_FROM_UI, type PAIRING } from '#src/write-lists.ts';
import { writes } from '#src/writes.ts';
import { holdReads, refetchFree, reread } from '#src/reread.ts';
import { classify, isRefused, isSettled } from '#src/errors.ts';
import { olderCall, tellOlder } from '#src/older.ts';
import { writeKey, type WriteCtx, type WriteSpec } from '#src/write-spec.ts';

/** Every method the UI may write: the contract's methods that are in none of the other lists. */
export type WriteMethod = Exclude<
  MethodName,
  ReadMethod | (typeof NOT_QUERIES)[number] | (typeof NOT_FROM_UI)[number] | (typeof PAIRING)[number]
>;

/** An entry as it was before the edit, and as the edit left it: a refusal restores it only if nothing else has changed it since. */
type Snapshot = { key: Key; before: unknown; after: unknown }[];
/** What a write keeps while it is out: the entries it edited, the id of the row it added, and how it lets its reads go. */
interface Mine {
  snapshot: Snapshot;
  row?: number;
  release?: () => void;
}
const FED = new Set<string>(Object.values(reads).flatMap((r) => ('feed' in r ? [r.resource] : [])));

/** Who says a failure in place of the store. `inline`: the screen that pressed it says any failure itself. `sayRefused`: it says the
 *  daemon's refusal only; a failure that may pass is still the store's, with its Try again. */
export interface WriteOptions {
  inline?: boolean;
  silent?: boolean;
  sayRefused?: (e: unknown) => void;
}

const said = new WeakSet<object>();
/** Whether a write's failure has had its one notice, from the store or its screen's `sayRefused`: nothing else says it again. */
export const wasSaid = (e: unknown): boolean => typeof e === 'object' && e !== null && said.has(e);
const markSaid = (e: unknown) => void (typeof e === 'object' && e !== null && said.add(e));

/** A write; writes on one `target` (an agent, a task) run one after another. The mutation's `isPending`, `error` and `variables` give
 *  the pending mark and the reason. */
export function useWrite<M extends WriteMethod>(method: M, target?: string, opts: WriteOptions = {}) {
  const store = useStore();
  const qc = useQueryClient();
  const { daemon } = useData();
  const spec = writes[method];
  const ctx = (row = 0): WriteCtx => ({
    qc,
    d: daemon,
    me: store.me,
    author: store.author || store.me,
    now: new Date().toISOString(),
    row,
  });
  const again = useRef<(p: CallParams<M>) => void>(() => {});
  const mutation = useMutation<Methods[M]['result'], unknown, CallParams<M>, Mine>({
    mutationKey: writeKey(daemon, method),
    gcTime: spec.kept ? Infinity : undefined,
    // One agent's writes go in order; a Stop goes at once, not behind its pending wake or message.
    scope: target && !AT_ONCE.has(method) ? { id: `${daemon}:${target}` } : undefined,
    mutationFn: async (p) => {
      refuseStructured({ qc, daemon, method, agent: (p as { agent?: string }).agent ?? target });
      const made = spec.ready
        ? ((await spec.ready(ctx(), p as never).catch((e: unknown) => {
            // Its retry is a new operation, so what a client keeps of this one for a later start must not go too. After any other failure
            // it does go then, as it was pressed: the client may not have the message otherwise.
            const { request_id: op } = p as { request_id?: string };
            if (op && isRefused(e)) store.client.abandon?.(op);
            throw e;
          })) as CallParams<M>)
        : p;
      return store.client.call(method, spec.send ? (spec.send(ctx(), made as never) as CallParams<M>) : made);
    },
    onMutate: async (p) => {
      if (spec.kind !== 'authored') return { snapshot: [] };
      const keys = spec.touches?.(daemon, p as never) ?? [];
      const release = holdReads(qc, keys);
      try {
        await Promise.all(keys.map((queryKey) => qc.cancelQueries({ queryKey })));
        const before = keys.flatMap((queryKey) => qc.getQueriesData({ queryKey }));
        const row = provisionalId();
        spec.patch?.(ctx(row), p as never);
        return { snapshot: before.map(([key, data]) => ({ key, before: data, after: qc.getQueryData(key) })), row, release };
      } catch (e) {
        release();
        throw e;
      }
    },
    onError: (e, p, mine) => {
      const handled = spec.fail?.(ctx(mine?.row), p as never, e) ?? false;
      if (!handled) restore(qc, mine?.snapshot ?? []);
      if (opts.silent) return;
      const side = olderCall(e, store.client.hello);
      if (side) {
        tellOlder({ side, client: store.client, what: spec.label });
        markSaid(e);
      } else if (opts.sayRefused && isRefused(e)) {
        opts.sayRefused(e);
        markSaid(e);
      }
      // A press whose end already holds is a result the pressing screen says in its own place, not a failure.
      else if (!opts.inline && !isSettled(e) && !spec.asks?.(e, ctx(mine?.row))) {
        // A refusal says the same again, so Try again is for a failure that may pass (a lost reply, a busy daemon), or a write that
        // has its own way to send again; a write that is part of a longer action has none.
        const offer = !spec.noRetry && (spec.again || !isRefused(e));
        store.reportError(
          spec.label,
          e,
          offer
            ? () => {
                const next = spec.again ? spec.again(ctx(mine?.row), p as never) : p;
                if (next) again.current(next as CallParams<M>);
              }
            : undefined,
        );
        // The store says nothing for a lost connection, so the screen's own words still may.
        if (classify(e).kind !== 'transport') markSaid(e);
      }
    },
    onSuccess: async (r, p, mine) => {
      spec.reconcile?.(ctx(mine?.row), p as never, r as never);
      if (!spec.quiet) store.dismissError();
      const keys = spec.confirm?.(daemon, p as never) ?? [];
      await Promise.all(keys.map((queryKey) => refetchFree(qc, queryKey)));
    },
    onSettled: (...settled) => {
      const [, , p, mine] = settled;
      settle({ qc, daemon, spec, p: p as never });
      mine?.release?.();
    },
  });
  // The same write pressed again while it is in flight is the same press: it joins the first one instead of being sent twice. A refusal
  // ends the flight, and a screen opened anew starts with none, so a lost reply cannot hold a retry. A chat message is the exception:
  // the same words twice are two messages.
  const flights = useRef(new Map<string, Promise<unknown>>());
  const { mutateAsync: run } = mutation;
  const mutateAsync = useCallback(
    (p: CallParams<M>, o?: Parameters<typeof run>[1]): Promise<Methods[M]['result']> => {
      // A press's `request_id` is made fresh at each press, so it says nothing about whether this is the same press.
      const { request_id: _id, ...same } = p as { request_id?: string };
      const key = `${daemon}\n${method}\n${JSON.stringify(same)}`;
      const first = method === 'chat.send' ? undefined : flights.current.get(key);
      if (first) return first as Promise<Methods[M]['result']>;
      const call = run(store.client.pressed?.(method, p) ?? p, o);
      if (method !== 'chat.send') {
        flights.current.set(key, call);
        const done = () => flights.current.delete(key);
        call.then(done, done);
      }
      return call;
    },
    [daemon, method, run, store],
  );
  const mutate = useCallback((p: CallParams<M>, o?: Parameters<typeof run>[1]) => void mutateAsync(p, o).catch(() => {}), [mutateAsync]);
  again.current = mutate;
  return { ...mutation, mutate, mutateAsync };
}

/** A structured agent has no terminal and no input to hold: a write that needs one never leaves the app. */
function refuseStructured({ qc, daemon, method, agent }: { qc: QueryClient; daemon: string; method: string; agent: string | undefined }) {
  if (!agent || !(NOT_FOR_STRUCTURED as readonly string[]).includes(method)) return;
  const row = qc.getQueryData<{ agents: AgentView[] }>(qk.agents(daemon))?.agents.find((a) => a.key === agent);
  const detail = qc.getQueryData<AgentDetail>(qk.agent(daemon, agent));
  if (row?.structured || detail?.structured) throw new Error(`${method}: ${agent} is a structured agent without a terminal`);
}

/** Back to the entries as they were before the edit. An entry an event (or another write) changed meanwhile holds the daemon's newer truth,
 * so it is read again instead of being overwritten with the old value. Another write still out that started from this one's edit, or that
 * this one started from, is told the entry as it is now, so its own refusal finds it. */
function restore(qc: QueryClient, snapshot: Snapshot) {
  const pending = qc.getMutationCache().findAll({ mutationKey: ['w'], status: 'pending' });
  const out = pending.flatMap((m) => (m.state.context as Mine | undefined)?.snapshot ?? []);
  for (const { key, before, after } of snapshot) {
    if (before === after) continue;
    const q = qc.getQueryCache().find({ queryKey: key });
    const mine = q?.state.data === after;
    if (q && mine) replace({ qc, q, data: before });
    else reread(qc, { queryKey: key, exact: true });
    // React Query keeps what is equal in the old data, so what was put back is a new object.
    const now = q && mine ? q.state.data : before;
    for (const s of out) {
      if (s.before === after) s.before = now;
      if (s.after === before) s.after = now;
    }
  }
}

/** Only entries no topic keeps current are read again; the others get the daemon's event, or a read a write cancelled (`holdReads`). */
function settle({ qc, daemon, spec, p }: { qc: QueryClient; daemon: string; spec: WriteSpec; p: never }) {
  for (const queryKey of spec.touches?.(daemon, p) ?? []) if (!FED.has(String(queryKey[2]))) reread(qc, { queryKey });
}

/** The variables of this method's writes now in flight, for a pending mark anywhere in the tree ("starting…", a card's buttons off). */
export function usePending<M extends WriteMethod>(method: M): CallParams<M>[] {
  const { daemon } = useData();
  return useMutationState({
    filters: { mutationKey: writeKey(daemon, method), status: 'pending' },
    select: (m) => m.state.variables as CallParams<M>,
  });
}

/** This method's accepted writes, oldest first: what was asked, what the daemon answered, and when it was asked (epoch ms). */
export function useAnswered<M extends WriteMethod>(method: M): { asked: CallParams<M>; answer: Methods[M]['result']; at: number }[] {
  const { daemon } = useData();
  return useMutationState({
    filters: { mutationKey: writeKey(daemon, method), status: 'success' },
    select: (m) => ({
      asked: m.state.variables as CallParams<M>,
      answer: m.state.data as Methods[M]['result'],
      at: m.state.submittedAt,
    }),
  });
}

/** Several rows' writes of one kind failed in a way that may pass (a busy daemon): the store's one notice for them all, and its Try again
 *  sends every one of them again. The writes are `inline`; a refusal is the screen's to say, and an older build has its own notice. */
export function tellFailedRows<F extends { why: unknown }>(
  store: Store,
  method: WriteMethod,
  { failed, again }: { failed: F[]; again: (rows: F[]) => void },
) {
  const passing = failed.filter(({ why }) => !isRefused(why) && !olderCall(why, store.client.hello));
  // The store says nothing for a lost connection, so its notice is another row's where there is one.
  const first = passing.find(({ why }) => classify(why).kind !== 'transport');
  if (!first) return;
  const { label, noRetry } = writes[method];
  store.reportError(label, first.why, noRetry ? undefined : () => again(passing));
  for (const { why } of passing) if (classify(why).kind !== 'transport') markSaid(why);
}
