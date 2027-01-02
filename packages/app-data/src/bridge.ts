// The event bridge: what each pushed event does to the cache. The daemon's event is the truth and
// always wins over an optimistic value, so every rule here replaces by identity and never merges a guess.
import type { Query, QueryClient } from '@tanstack/react-query';
import type {
  Proposal,
  Account,
  AgentDetail,
  AgentDetailExtra,
  AgentView,
  DaemonStatus,
  Event as WireEvent,
  InboxItem,
  Methods,
  Operation,
  Prefs,
  RequestsChange,
  Task,
} from '@handline/client';
import { edit, editEntry, inRead, put, readAt, upsert, type Ctx, type Pages } from '#src/cache.ts';
import { markRemoved } from '#src/attachments.ts';
import { chatEvent, mapChat, withTasks, type ChatPages } from '#src/chat-events.ts';
import { EVENT_REQUIRED } from '#src/generated/reads.ts';
import { keyOf, qk, type Key } from '#src/reads.ts';
import { reread } from '#src/reread.ts';
import { applyRequestsChange } from '#src/requests-change.ts';
import { placeTask } from '#src/task-lists.ts';

/** `rereads`: the daemon is an older build that sends no agent.detail and no requests on for_you (hello lacks capabilities.patches), so
 *  what those would patch is read again. */
export type BridgeCtx = Ctx & { rereads?: boolean };
type Rule = (c: BridgeCtx, e: WireEvent) => void;
type Data<T> = T & Record<string, unknown>;
const data = <T>(e: WireEvent) => e.data as unknown as Data<T>;

/** What a cached agent.get holds that no row event brings: what it adds to the row, who may type (the contract lists it on the row, the
 *  daemon sends it only here) and the cursor it was read at. */
const BESIDE_ROW: Record<keyof AgentDetailExtra | 'input_holders' | 'cursor', true> = {
  worktree: true,
  terminal: true,
  session_id: true,
  session_open: true,
  session_unprompted: true,
  account_pick: true,
  prompt: true,
  settings: true,
  cwd: true,
  mcp_servers: true,
  project_rules: true,
  macos_ask: true,
  account_label: true,
  input_holders: true,
  cursor: true,
};
/** The detail without its row: a field the next row leaves out (the team of an agent in none) is gone, not kept from the last. */
const besideRow = (detail: AgentDetail) =>
  Object.fromEntries(Object.entries(detail).filter(([k]) => Object.hasOwn(BESIDE_ROW, k))) as AgentDetailExtra;

const rules: Record<string, Rule> = {
  'agent.changed': ({ qc, d, rereads }, e) => {
    const a = data<AgentView>(e);
    edit<{ agents: AgentView[] }>({
      qc,
      key: qk.agents(d),
      fn: (l) => ({ ...l, agents: upsert({ list: l.agents, item: a, same: (x) => x.key === a.key }) }),
      cursor: e.cursor,
    });
    // What the detail adds to the row (terminal, who may type, the open prompt) comes as agent.detail.
    edit<AgentDetail>({ qc, key: qk.agent(d, a.key), fn: (old) => ({ ...besideRow(old), ...a }), cursor: e.cursor });
    if (rereads) reread(qc, { queryKey: qk.agent(d, a.key) });
    // The strip (model, context) is read once and kept: a new session or a change of model shows only when it is read again.
    reread(qc, { queryKey: keyOf(d, 'agent.strip', { agent: a.key }) });
  },
  'agent.detail': ({ qc, d }, e) => {
    const { key, ...extra } = data<AgentDetailExtra & { key: string }>(e);
    // Sent whole: a field it leaves out (session_unprompted when false) is gone, not kept from before.
    const fn = ({ session_unprompted: _, settings: _s, mcp_servers: _m, project_rules: _p, ...old }: AgentDetail) => ({ ...old, ...extra });
    edit<AgentDetail>({ qc, key: qk.agent(d, key), fn, cursor: e.cursor });
  },
  // The founder deleted an image: every picture of it goes blank, and the texts that carry it say so when read again.
  'attachment.removed': ({ qc, d }, e) => {
    markRemoved(String(data<{ id: string }>(e).id));
    reread(qc, { queryKey: qk.resource(d, 'chat.page') });
    reread(qc, { queryKey: qk.resource(d, 'task.get') });
  },
  'agent.removed': ({ qc, d }, e) => {
    const name = e.agent ?? String(data<{ key: string }>(e).key);
    edit<{ agents: AgentView[] }>({
      qc,
      key: qk.agents(d),
      fn: (l) => ({ ...l, agents: l.agents.filter((x) => x.key !== name) }),
      cursor: e.cursor,
    });
    qc.removeQueries({ queryKey: qk.agent(d, name) });
  },
  // Every agent's: a temp's sessions start with the rules of the agent it was hired from, and the event names one of them.
  'access.changed': ({ qc, d }) => reread(qc, { queryKey: qk.resource(d, 'access.list') }),
  'screen.always_changed': ({ qc, d }) => reread(qc, { queryKey: qk.resource(d, 'screen.always') }),
  'sandbox.always_changed': ({ qc, d }) => reread(qc, { queryKey: qk.resource(d, 'sandbox.always') }),
  // Each cached list takes the task in place, out or in by its own filter; only a list the patch cannot judge is read again.
  'task.changed': ({ qc, d }, e) => {
    const t = data<Task>(e);
    edit<object>({ qc, key: qk.task(d, t.id), fn: (old) => ({ ...old, ...t }), cursor: e.cursor });
    // The row carries no body, so an edited brief only shows when the open detail is read again; its parent's too, whose sub-task
    // rows carry this task's look.
    reread(qc, { queryKey: qk.task(d, t.id) });
    if (t.parent) reread(qc, { queryKey: qk.task(d, t.parent) });
    reread(qc, { queryKey: qk.taskHistory(d, t.id) });
    // Its commits are read from the repository, which sends no event: a change to the task is when a new one is likeliest, so what
    // is open of its code (all of its changes and any one commit's) is read again.
    const itsOwn = (q: Query) => (q.queryKey[3] as { task?: number } | undefined)?.task === t.id;
    reread(qc, { queryKey: qk.taskChanges(d), predicate: itsOwn });
    // Who a comment on it reaches follows its turn and its assignee.
    reread(qc, { queryKey: qk.resource(d, 'task.comment.recipients'), predicate: itsOwn });
    reread(qc, { queryKey: keyOf(d, 'task.places', { task: t.id }) });
    placeTask({ qc, d, t, cursor: e.cursor, again: true });
    reread(qc, { queryKey: qk.resource(d, 'task.board') });
    // A chat that names the task takes its row, and its new title on the messages that name it.
    edit<ChatPages>({ qc, key: qk.resource(d, 'chat.page'), fn: (chat) => taskInChat(chat, t), cursor: e.cursor });
    edit<Methods['chat.locate']['result']>({ qc, key: qk.resource(d, 'chat.locate'), fn: (w) => taskInWindow(w, t), cursor: e.cursor });
  },
  'inbox.added': inbox,
  'inbox.changed': inbox,
  'account.changed': ({ qc, d }, e) => {
    const a = data<Account>(e);
    // Where the reader is logged in moves where a task of theirs may run.
    reread(qc, { queryKey: qk.resource(d, 'task.places') });
    // The topic row never carries the email (it is the founder's alone), so an account that is new to a list or whose login moved is
    // read again: the founder's read brings the email the login recorded.
    // Asked before the edit below, which writes the new login into the row.
    if (a.login_state !== undefined)
      rereadIf({ qc, key: qk.accounts(d), holds: (list) => loginOf(list, a.name) !== a.login_state, cursor: e.cursor });
    // The topic row has no usage fields; the usage read's cache (also under this key) keeps the ones it has.
    edit<{ accounts: Account[] }>({
      qc,
      key: qk.accounts(d),
      fn: (l) => ({
        ...l,
        accounts: upsert({
          list: l.accounts,
          item: { ...l.accounts.find((x) => x.name === a.name), ...a },
          same: (x) => x.name === a.name,
        }),
      }),
      cursor: e.cursor,
    });
  },
  'status.changed': ({ qc, d }, e) => {
    put<DaemonStatus>({ qc, key: qk.status(d), value: data<DaemonStatus>(e), cursor: e.cursor });
  },
  'operation.progress': ({ qc, d }, e) => {
    const o = data<Operation>(e);
    put<Operation>({ qc, key: qk.operation(d, o.id), value: o, cursor: e.cursor });
  },
  'proposal.raised': proposalChanged,
  'proposal.settled': proposalChanged,
  'device.paired': ({ qc, d }) => reread(qc, { queryKey: qk.resource(d, 'devices.list') }),
  'device.revoked': ({ qc, d }) => reread(qc, { queryKey: qk.resource(d, 'devices.list') }),
  'device.changed': ({ qc, d }) => reread(qc, { queryKey: qk.resource(d, 'devices.list') }),
  'device.pairing_changed': ({ qc, d }) => reread(qc, { queryKey: qk.resource(d, 'devices.list') }),
  // A Mac asking to join and one asking to be shared say so with the same event.
  'device.ask_changed': ({ qc, d }) => {
    reread(qc, { queryKey: qk.resource(d, 'device.asks') });
    reread(qc, { queryKey: qk.resource(d, 'device.share_asks') });
  },
  'people.changed': ({ qc, d }) => {
    reread(qc, { queryKey: qk.resource(d, 'people.list') });
    reread(qc, { queryKey: qk.resource(d, 'github.list') });
    reread(qc, { queryKey: qk.resource(d, 'signin.status') });
  },
  'workspaces.changed': ({ qc, d }) => {
    reread(qc, { queryKey: qk.resource(d, 'workspaces.list') });
    reread(qc, { queryKey: qk.resource(d, 'groups.changes') });
  },
  // A device that connects or goes has no event of its own: the paired devices are read again with the machines.
  'nodes.changed': ({ qc, d }) => {
    reread(qc, { queryKey: qk.resource(d, 'node.status') });
    reread(qc, { queryKey: qk.resource(d, 'device.cli_update') });
    reread(qc, { queryKey: qk.resource(d, 'devices.list') });
    reread(qc, { queryKey: qk.resource(d, 'data.status') });
    reread(qc, { queryKey: qk.resource(d, 'task.places') });
  },
  'office.changed': ({ qc, d }, e) => {
    const { workspace } = data<{ workspace: string }>(e);
    reread(qc, { queryKey: keyOf(d, 'office.get', { workspace }) });
    reread(qc, { queryKey: keyOf(d, 'office.changes', { workspace }) });
    reread(qc, { queryKey: qk.hrs(d) });
    reread(qc, { queryKey: qk.resource(d, 'requests.view') });
  },
  'prefs.changed': ({ qc, d }, e) => put<Prefs>({ qc, key: qk.prefs(d), value: data<Prefs>(e), cursor: e.cursor }),
  // The daemon's warnings come and go only here; any change to the Requests view is one of these, and the last of a change carries it.
  'for_you.opened': forYou,
  'for_you.closed': forYou,
  'for_you.changed': forYou,
};

/** A for_you event: the last of a change carries what changed in requests.view (a row, its new mark), which patches it; a prompt that opened or closed reads the prompts again (its agent's state and detail come as agents events). */
function forYou({ qc, d, rereads }: BridgeCtx, e: WireEvent) {
  const x = (e.data ?? {}) as { kind?: unknown; item?: { kind?: unknown; agent?: unknown }; requests?: RequestsChange };
  // The change says the moment it was read at (`at`), earlier than the event's own cursor: a read begun after that moment keeps its answer.
  if (x.requests) applyRequestsChange({ qc, d }, x.requests, x.requests.at ?? e.cursor);
  else if (rereads) reread(qc, { queryKey: qk.resource(d, 'requests.view') });
  if (x.item?.kind !== 'prompt' && x.kind !== 'prompt') return;
  // The event's own agent is the person it is for; the item names the agent that asks. A closing carries no item: every agent's are read.
  const agent = typeof x.item?.agent === 'string' ? x.item.agent : null;
  reread(qc, { queryKey: agent ? qk.prompts(d, agent) : qk.prompts(d, '').slice(0, -1) });
  // An older daemon sends no agent.detail, whose prompt this is.
  if (rereads && agent) reread(qc, { queryKey: qk.agent(d, agent) });
}

/** Reads again each entry under `key` (`exact`: that one alone) whose data `holds` what the event at `cursor` changed. Of one being read, the
 *  answer is asked. */
function rereadIf(o: { qc: QueryClient; key: Key; exact?: boolean; holds: (data: unknown) => boolean; cursor?: number }) {
  const { qc, key, exact = false, holds, cursor } = o;
  for (const q of qc.getQueryCache().findAll({ queryKey: key, exact })) {
    const ask = () => {
      const { data } = q.state;
      if (data !== undefined && !inRead(data, cursor) && holds(data)) reread(qc, { queryKey: q.queryKey, exact: true });
    };
    if (q.promise) q.promise.then(ask, ask);
    else ask();
  }
}

const loginOf = (list: unknown, name: string) => (list as { accounts: Account[] }).accounts.find((x) => x.name === name)?.login_state;

/** A chat's pages with the task's row in place of the one they hold; a chat that does not name it is left as it is. */
function taskInChat(chat: ChatPages, t: Task): ChatPages {
  if (!chat.pages.some((p) => p.tasks.some((x) => x.id === t.id) || p.messages.some((m) => m.tasks.some((x) => x.id === t.id))))
    return chat;
  return mapChat(chat, (p) => ({
    ...p,
    tasks: p.tasks.some((x) => x.id === t.id) ? withTasks(p.tasks, [t]) : p.tasks,
    messages: p.messages.map((m) =>
      m.tasks.some((x) => x.id === t.id) ? { ...m, tasks: m.tasks.map((x) => (x.id === t.id ? { ...x, title: t.title } : x)) } : m,
    ),
  }));
}

/** The window on a found message with the task's row in place of the one it holds. */
const taskInWindow = (w: Methods['chat.locate']['result'], t: Task) =>
  w.tasks.some((x) => x.id === t.id) ? { ...w, tasks: withTasks(w.tasks, [t]) } : w;

/** A proposal takes its place in the unfiltered list at once (the dot's count follows). The list is read again for missing changes,
 *  including a prompt comparison that needs its settlement-time text. A filtered list is read again. */
function proposalChanged({ qc, d }: Ctx, e: WireEvent) {
  const p = data<{ proposal: Proposal }>(e).proposal;
  const settled = e.type === 'proposal.settled' && (p.state === 'approved' || p.state === 'rejected' || p.state === 'withdrawn');
  // A run asked on a task is a row of that task's timeline.
  if (p.task) reread(qc, { queryKey: qk.task(d, p.task) });
  for (const q of qc.getQueryCache().findAll({ queryKey: qk.hrs(d) })) {
    if (q.queryKey.length === qk.hrs(d).length)
      editEntry<{ proposals: Proposal[] }>({
        qc,
        q,
        // The event omits full text. A comparison from an earlier state may have a different baseline.
        fn: (l) => {
          const previous = l.proposals.find((x) => x.id === p.id);
          const refresh = settled && previous?.state !== p.state && previous?.changes?.some((change) => change.kind === 'context');
          // Another subject asks for another text, which is not here yet.
          const replaced = previous?.subject !== p.subject;
          const changes = p.changes ?? (refresh || replaced ? undefined : previous?.changes);
          const row = changes ? { ...p, changes } : p;
          return { ...l, proposals: upsert({ list: l.proposals, item: row, same: (x) => x.id === p.id, at: 'start' }) };
        },
        cursor: e.cursor,
      });
    else reread(qc, { queryKey: q.queryKey, exact: true });
  }
  const bare = (l: unknown) => (l as { proposals: Proposal[] }).proposals.some((x) => x.id === p.id && !x.changes);
  rereadIf({ qc, key: qk.hrs(d), exact: true, holds: bare, cursor: e.cursor });
}

/** An unfiltered list takes the item in place; a filtered one may or may not now hold it, so it is read again. */
function inbox({ qc, d }: Ctx, e: WireEvent) {
  const item = data<InboxItem>(e);
  for (const q of qc.getQueryCache().findAll({ queryKey: qk.inboxes(d) })) {
    if (q.queryKey.length === qk.inboxes(d).length)
      editEntry<{ items: InboxItem[] }>({
        qc,
        q,
        fn: (l) => ({ ...l, items: upsert({ list: l.items, item, same: (x) => x.id === item.id, at: 'start' }) }),
        cursor: e.cursor,
      });
    else reread(qc, { queryKey: q.queryKey, exact: true });
  }
}

/** Applies a daemon event to the cache; one no rule names changes nothing. */
export function applyEvent(c: BridgeCtx, e: WireEvent): void {
  // An event that lacks a field the contract requires is not trusted: the daemon is asked again instead.
  const data = (e.data ?? {}) as Record<string, unknown>;
  if (EVENT_REQUIRED[e.type]?.some((f) => data[f] === undefined)) return void resync(c.qc, c.d);
  (rules[e.type] ?? (e.topic === 'chat' ? chatEvent : undefined))?.(c, e);
}

/** A gap in the stream: everything the daemon described since the last cursor may have changed, so every active query reads again. */
export const resync = (qc: QueryClient, d: string) => reread(qc, { queryKey: qk.all(d) });

/** The connection came back. After a replay of what was missed the events keep every read that says its cursor, so only the others read
 * again (no event patches them, the live-only devices, no answer yet); without one everything open reads again. A chat keeps its older
 * pages only for a person reading up there (`held`), else drops to its first page. */
export function resume(qc: QueryClient, d: string, { held, replayed }: { held: ReadonlySet<string>; replayed: boolean }): void {
  try {
    for (const [key, data] of qc.getQueriesData({ queryKey: qk.resource(d, 'chat.page') })) {
      const { pages, pageParams } = (data ?? {}) as Partial<Pages<unknown>>;
      if (pages && pageParams && pages.length > 1 && !held.has(String(key[3])))
        qc.setQueryData(key, { pages: pages.slice(0, 1), pageParams: pageParams.slice(0, 1) });
    }
  } finally {
    if (replayed) {
      reread(qc, { queryKey: qk.all(d), predicate: (q) => readAt(q.state.data) === undefined });
      reread(qc, { queryKey: qk.status(d), exact: true }); // a restart changes it (version, start time, tools) and no event says so
    } else resync(qc, d);
  }
}

/** How long taps and incoming messages have after a batch is drawn: what arrives meanwhile is applied together, so the screen draws once
 *  for it. */
const BATCH_MS = 16;

/** Collects events and applies them a batch at a time (the first after a quiet moment at once, in a microtask). `patches`: whether the
 *  daemon's hello says capabilities.patches. */
export function createBridge(qc: QueryClient, d: string, of: { me: () => string; patches: () => boolean }) {
  const { me, patches } = of;
  let queue: WireEvent[] = [];
  let waiting = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let closed = false;
  const flush = () => {
    if (closed) return;
    clearTimeout(timer);
    timer = undefined;
    waiting = false;
    const batch = queue;
    queue = [];
    if (!batch.length) return;
    const rereads = !patches();
    for (const e of batch) applyEvent({ qc, d, me: me(), author: me(), now: e.at, rereads }, e);
    // The wait starts after the draw, however long that takes. React Query tells its readers in a timer of no delay, set above, so
    // this one fires once they have drawn; a wait counted from the batch's start would be over before a slow draw ends.
    waiting = true;
    timer = setTimeout(() => {
      timer = setTimeout(flush, BATCH_MS);
    });
  };
  return {
    // The first event after a quiet moment applies at once; ones that follow a batch wait for the end of its wait.
    push(e: WireEvent) {
      if (closed) return;
      queue.push(e);
      if (waiting) return;
      waiting = true;
      queueMicrotask(() => timer === undefined && flush()); // a flush made by hand meanwhile has left a wait for a later batch
    },
    flush,
    /** The provider is gone: what waits is dropped, and nothing more is applied to a cleared cache. */
    dispose() {
      closed = true;
      clearTimeout(timer);
      queue = [];
    },
  };
}
