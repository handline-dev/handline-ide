// The event bridge: what each pushed event does to the cache. The daemon's event is the truth and
// always wins over an optimistic value, so every rule here replaces by identity and never merges a guess.
import type { QueryClient } from '@tanstack/react-query';
import type {
  Proposal,
  Account,
  AgentDetail,
  AgentView,
  DaemonStatus,
  Event as WireEvent,
  InboxItem,
  Operation,
  Prefs,
  Task,
} from '@handline/client';
import { edit, inRead, put, upsert, type Ctx, type Pages } from '#src/cache.ts';
import { markRemoved } from '#src/attachments.ts';
import { chatEvent } from '#src/chat-events.ts';
import { EVENT_REQUIRED } from '#src/generated/reads.ts';
import { keyOf, qk } from '#src/reads.ts';
import { reread } from '#src/reread.ts';

type Rule = (c: Ctx, e: WireEvent) => void;
type Data<T> = T & Record<string, unknown>;
const data = <T>(e: WireEvent) => e.data as unknown as Data<T>;

const rules: Record<string, Rule> = {
  'agent.changed': ({ qc, d }, e) => {
    const a = data<AgentView>(e);
    edit<{ agents: AgentView[] }>({
      qc,
      key: qk.agents(d),
      fn: (l) => ({ ...l, agents: upsert({ list: l.agents, item: a, same: (x) => x.key === a.key }) }),
      cursor: e.cursor,
    });
    const detail = (old: AgentDetail) => ({ ...old, ...a });
    edit<AgentDetail>({ qc, key: qk.agent(d, a.key), fn: detail, cursor: e.cursor });
    // The row does not carry what the detail adds (terminal, who may type, the open prompt), so an open detail is read again.
    reread(qc, { queryKey: qk.agent(d, a.key) }, detail);
    // The strip (model, context) is read once and kept: a new session or a change of model shows only when it is read again.
    reread(qc, { queryKey: keyOf(d, 'agent.strip', { agent: a.key }) });
  },
  // The founder deleted an image: every picture of it goes blank, and the texts that carry it say so when read again.
  'attachment.removed': ({ qc, d }, e) => {
    markRemoved(String(data<{ id: string }>(e).id));
    reread(qc, { queryKey: qk.resource(d, 'chat.messages') });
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
  // The store keeps the notes; the detail is read again, since a control changes what it shows.
  'agent.control': ({ qc, d }, e) => {
    if (!e.agent) return;
    reread(qc, { queryKey: qk.agent(d, e.agent) });
    reread(qc, { queryKey: qk.resource(d, 'agent.timeline') });
  },
  // Each cached list takes the task in place, out or in by its own filter; only a list the patch cannot judge is read again.
  'task.changed': ({ qc, d }, e) => {
    const t = data<Task>(e);
    const row = (old: object) => ({ ...old, ...t });
    edit({ qc, key: qk.task(d, t.id), fn: row, cursor: e.cursor });
    // The row carries no body, so an edited brief only shows when the open detail is read again; its parent's too, whose sub-task
    // rows carry this task's look.
    reread(qc, { queryKey: qk.task(d, t.id) }, row);
    if (t.parent) reread(qc, { queryKey: qk.task(d, t.parent) });
    reread(qc, { queryKey: qk.taskHistory(d, t.id) });
    // Its commits are read from the repository, which sends no event: a change to the task is when a new one is likeliest, so what
    // is open of its code (all of its changes and any one commit's) is read again.
    reread(qc, {
      queryKey: qk.taskChanges(d),
      predicate: (q) => (q.queryKey[3] as { task?: number } | undefined)?.task === t.id,
    });
    patchTaskLists({ qc, d, t, cursor: e.cursor });
    reread(qc, { queryKey: qk.resource(d, 'task.board') });
    // A task read (task.seen) or a new comment changes which Requests rows are new, and the sidebar dot with them.
    for (const read of ['requests.pending', 'requests.view'] as const) reread(qc, { queryKey: qk.resource(d, read) });
    // A message's one-tap actions follow its task's state, so the chat is read again.
    reread(qc, { queryKey: qk.resource(d, 'chat.messages') });
  },
  'inbox.added': inbox,
  'inbox.changed': inbox,
  'account.changed': ({ qc, d }, e) => {
    const a = data<Account>(e);
    // The topic row never carries the email (it is the founder's alone), so an account that is new to a list or whose login moved is
    // read again: the founder's read brings the email the login recorded.
    const moved =
      a.login_state !== undefined &&
      qc
        .getQueriesData<{ accounts: Account[] }>({ queryKey: qk.accounts(d) })
        .some(([, l]) => l && l.accounts.find((x) => x.name === a.name)?.login_state !== a.login_state);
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
    if (moved) reread(qc, { queryKey: qk.accounts(d) });
  },
  'status.changed': ({ qc, d }, e) => {
    put<DaemonStatus>({ qc, key: qk.status(d), value: data<DaemonStatus>(e), cursor: e.cursor });
  },
  'operation.progress': ({ qc, d }, e) => {
    const o = data<Operation>(e);
    put<Operation>({ qc, key: qk.operation(d, o.id), value: o, cursor: e.cursor });
  },
  prompt_asked: ({ qc, d }, e) => {
    const agent = e.agent ?? String(data<{ agent: string }>(e).agent);
    reread(qc, { queryKey: qk.prompts(d, agent) });
    reread(qc, { queryKey: qk.agent(d, agent) });
  },
  'proposal.raised': proposalChanged,
  'proposal.settled': proposalChanged,
  'device.paired': ({ qc, d }) => reread(qc, { queryKey: qk.resource(d, 'devices.list') }),
  'device.revoked': ({ qc, d }) => reread(qc, { queryKey: qk.resource(d, 'devices.list') }),
  'people.changed': ({ qc, d }) => reread(qc, { queryKey: qk.resource(d, 'people.list') }),
  'workspaces.changed': ({ qc, d }) => reread(qc, { queryKey: qk.resource(d, 'workspaces.list') }),
  'nodes.changed': ({ qc, d }) => reread(qc, { queryKey: qk.resource(d, 'node.status') }),
  'prefs.changed': ({ qc, d }, e) => put<Prefs>({ qc, key: qk.prefs(d), value: data<Prefs>(e), cursor: e.cursor }),
  // The daemon's warnings come and go only here; any change to the Requests view is one of these.
  'for_you.opened': forYou,
  'for_you.closed': forYou,
  'for_you.changed': forYou,
};

type TaskFilter = {
  owner?: string;
  from?: string;
  state?: string;
  parent?: number;
  under?: number;
  before?: number;
  all?: boolean;
  ids?: number[];
  limit?: number;
};
type TaskPage = { items: Task[]; more?: boolean };
const isPage = (x: unknown): x is TaskPage => typeof x === 'object' && x !== null && Array.isArray((x as TaskPage).items);

/** Whether a list read with `f` holds `t`: the default list is the open tasks, `all` adds the done and discarded; a read by `ids` holds exactly those, closed or not. */
function listHolds(f: TaskFilter, t: Task): boolean {
  if (f.ids) return f.ids.includes(t.id);
  const closed = t.state === 'done' || t.state === 'discarded';
  const people = (f.owner === undefined || f.owner === t.to) && (f.from === undefined || f.from === t.from);
  const place = (f.state === undefined || f.state === t.state) && (f.parent === undefined || f.parent === t.parent);
  const shown = f.all || f.state !== undefined || !closed;
  return shown && people && place;
}

/** Lists are newest first by number. A task that now belongs past the end of a full page is left to the next page. */
function patchTaskLists({ qc, d, t, cursor }: { qc: QueryClient; d: string; t: Task; cursor: number }): void {
  for (const [key, page] of qc.getQueriesData({ queryKey: qk.tasks(d) })) {
    const f = (key[3] ?? {}) as TaskFilter;
    if (page === undefined || inRead(page, cursor)) continue;
    if (!isPage(page) || f.under !== undefined || f.before !== undefined) {
      reread(qc, { queryKey: key, exact: true });
      continue;
    }
    const has = page.items.some((x) => x.id === t.id);
    const holds = listHolds(f, t);
    if (!has && !holds) continue;
    let items = page.items;
    if (has) items = holds ? items.map((x) => (x.id === t.id ? { ...x, ...t } : x)) : items.filter((x) => x.id !== t.id);
    else {
      const last = items[items.length - 1];
      if (page.more && last && t.id < last.id) continue;
      items = [...items.filter((x) => x.id > t.id), t, ...items.filter((x) => x.id < t.id)];
    }
    const limit = f.limit ?? 50;
    const more = page.more || items.length > limit;
    qc.setQueryData(key, { ...page, items: items.slice(0, limit), more });
  }
}

/** A for_you event: what waits on the founder changed, so both reads of it are read again. */
function forYou({ qc, d }: Ctx) {
  for (const read of ['requests.pending', 'requests.view'] as const) reread(qc, { queryKey: qk.resource(d, read) });
}

/** A proposal takes its place in the unfiltered list at once (the dot's count follows); a filtered list is read again. */
function proposalChanged({ qc, d }: Ctx, e: WireEvent) {
  const p = data<{ proposal: Proposal }>(e).proposal;
  // A run asked on a task is a row of that task's timeline.
  if (p.task) reread(qc, { queryKey: qk.task(d, p.task) });
  for (const [key] of qc.getQueriesData({ queryKey: qk.hrs(d) })) {
    if (key.length === qk.hrs(d).length)
      edit<{ proposals: Proposal[] }>({
        qc,
        key,
        // The event leaves out changes (whole file texts): a cached row keeps the ones proposal.list gave it.
        fn: (l) => {
          const changes = p.changes ?? l.proposals.find((x) => x.id === p.id)?.changes;
          const row = changes ? { ...p, changes } : p;
          return { ...l, proposals: upsert({ list: l.proposals, item: row, same: (x) => x.id === p.id, at: 'start' }) };
        },
        cursor: e.cursor,
      });
    else reread(qc, { queryKey: key, exact: true });
  }
}

/** An unfiltered list takes the item in place; a filtered one may or may not now hold it, so it is read again. */
function inbox({ qc, d }: Ctx, e: WireEvent) {
  const item = data<InboxItem>(e);
  // What waits on the founder is read from the unread inbox.
  reread(qc, { queryKey: qk.resource(d, 'requests.pending') });
  for (const [key] of qc.getQueriesData({ queryKey: qk.inboxes(d) })) {
    if (key.length === qk.inboxes(d).length)
      edit<{ items: InboxItem[] }>({
        qc,
        key,
        fn: (l) => ({ ...l, items: upsert({ list: l.items, item, same: (x) => x.id === item.id, at: 'start' }) }),
        cursor: e.cursor,
      });
    else reread(qc, { queryKey: key, exact: true });
  }
}

/** Notifications that only toast (task_done, stall, account_out) change no cache; the shell shows them from the event itself. */
export function applyEvent(c: Ctx, e: WireEvent): void {
  // An event that lacks a field the contract requires is not trusted: the daemon is asked again instead.
  const data = (e.data ?? {}) as Record<string, unknown>;
  if (EVENT_REQUIRED[e.type]?.some((f) => data[f] === undefined)) return void resync(c.qc, c.d);
  (rules[e.type] ?? (e.topic === 'chat' ? chatEvent : undefined))?.(c, e);
}

/** A gap in the stream: everything the daemon described since the last cursor may have changed, so every active query reads again. */
export const resync = (qc: QueryClient, d: string) => reread(qc, { queryKey: qk.all(d) });

/**
 * The connection came back and the stream restarts at the newest event, so only what is open reads again (a query nobody watches is marked
 * stale and read when it opens). A chat holds its older pages only for a person who is reading up there (`held`); otherwise it drops to its first page.
 */
export function resume(qc: QueryClient, d: string, held: ReadonlySet<string>): void {
  for (const method of ['chat.messages', 'chat.transcript'] as const) {
    for (const [key, data] of qc.getQueriesData<Pages<unknown>>({ queryKey: qk.resource(d, method) })) {
      if (data && data.pages.length > 1 && !held.has(String(key[3])))
        qc.setQueryData(key, { pages: data.pages.slice(0, 1), pageParams: data.pageParams.slice(0, 1) });
    }
  }
  resync(qc, d);
}

/** Collects events and applies them together in a microtask, as the store batches detail reloads. */
export function createBridge(qc: QueryClient, d: string, me: () => string) {
  let queue: WireEvent[] = [];
  const flush = () => {
    const batch = queue;
    queue = [];
    for (const e of batch) applyEvent({ qc, d, me: me(), author: me(), now: e.at }, e);
  };
  return {
    push(e: WireEvent) {
      queue.push(e);
      if (queue.length === 1) queueMicrotask(flush);
    },
    flush,
  };
}
