// Every write method of the contract, once, with its kind and what it does to the cache.
// A method in none of the four lists fails the guard test, so a new write is decided by a person before it ships.
import { lookFrom } from '@handline/app-core/look';
import { navOf } from '@handline/app-core/shared';
import { taskAfter, type TaskEdit, type TaskVerb } from '@handline/app-core/tasks';
import type {
  Account,
  AgentView,
  AllowRule,
  InboxItem,
  Comment,
  NavPrefsChanges,
  Node,
  Prefs,
  Prompt,
  Proposal,
  RequestsView,
  Settings,
  SettingsList,
  Task,
} from '@handline/client';
import { edit, upsert, type Ctx } from '#src/cache.ts';
import { accountAfter } from '#src/account-after.ts';
import { accountLoginCancel, accountRemove } from '#src/account-remove.ts';
import { chatWrites } from '#src/chat-writes.ts';
import { deviceWrites } from '#src/device-writes.ts';
import { classify, isRefused, isSettled } from '#src/errors.ts';
import { noteSettled, promptSettledKey, settledOf } from '#src/settled.ts';
import { viewAfterLater } from '#src/later-view.ts';
import { APP_WRITES, RpcError, SETTINGS, type WriteKind } from '@handline/client';
import { officeVersion } from '#src/office-version.ts';
import { keyOf, qk } from '#src/reads.ts';
import { peopleWrites } from '#src/people-writes.ts';
import { placeWrites } from '#src/place-writes.ts';
import { rowWrites } from '#src/row-writes.ts';
import { runWrites } from '#src/run-writes.ts';
import { placeTask } from '#src/task-lists.ts';
import { groupWrites } from '#src/group-writes.ts';
import { agentRetired, workspaceDeleted } from '#src/gone-writes.ts';
import type { Patch, WriteCtx, WriteSpec } from '#src/write-spec.ts';

const as = <T>(p: never) => p as T;

type List<K extends string, T> = Record<K, T[]>;
const listOf =
  <K extends string, T>(key: K, f: (items: T[]) => T[]) =>
  (l: List<K, T>) => ({ ...l, [key]: f(l[key]) });

// ---- tasks ----

const taskKeys = (d: string, p: never) => {
  const { task, tasks } = as<{ task?: number; tasks?: number[] }>(p);
  return [qk.tasks(d), ...[...(task === undefined ? [] : [task]), ...(tasks ?? [])].flatMap((t) => [qk.task(d, t), qk.taskHistory(d, t)])];
};
/** Each changed row goes to the lists that hold it after the change, and leaves the ones that no longer do. */
const changeTasks = (c: Ctx, ids: number[], f: (t: Task) => Task | undefined) => {
  const one = (t: Task) => (ids.includes(t.id) ? (f(t) ?? t) : t);
  const lists = c.qc.getQueriesData<List<'items', Task>>({ queryKey: qk.tasks(c.d) });
  for (const id of ids) {
    const was = lists.flatMap(([, l]) => l?.items ?? []).find((t) => t.id === id);
    if (was) placeTask({ qc: c.qc, d: c.d, t: one(was), again: false });
    edit<Task>({ qc: c.qc, key: qk.task(c.d, id), fn: one });
  }
};
const verb = (name: TaskVerb): Patch => ({
  touches: taskKeys,
  patch: (c, p) => {
    const { task, tasks, owner, title, time_box, priority } = as<{ task?: number; tasks?: number[] } & TaskEdit>(p);
    changeTasks(c, tasks ?? [task!], (t) => taskAfter({ verb: name, task: t, now: c.now, edit: { owner, title, time_box, priority } }));
  },
});

/** The id of the row a write added is replaced by the daemon's number, or the row goes if the daemon's own event already added the real one. */
function renumber<T extends { id: number }>({ rows, row, id }: { rows: T[]; row: number; id: number }): T[] {
  const real = rows.some((r) => r.id === id);
  return rows.flatMap((r) => (r.id !== row ? [r] : real ? [] : [{ ...r, id }]));
}

const newTask = (c: WriteCtx, p: never): Task => {
  const v = as<{ owner: string; title: string; time_box?: string; parent?: number }>(p);
  return {
    id: c.row,
    from: c.me,
    to: v.owner,
    title: v.title,
    state: 'pending',
    time_box: v.time_box ?? null,
    parent: v.parent ?? null,
    created: c.now,
    delivered: null,
    done: null,
    hold_reason: null,
    block_reason: null,
    evidence: null,
  };
};

// A task's comments live in the task's detail; a comment write changes them, and adds a row to its history.
const commentKeys = (d: string, p: never) => {
  const { task, turn } = as<{ task: number; turn?: string }>(p);
  // A turn on a task shows in its row of the lists too.
  return [qk.task(d, task), qk.taskHistory(d, task), ...(turn ? [qk.tasks(d)] : [])];
};
const changeComments = (c: Ctx, task: number, f: (l: Comment[]) => Comment[]) =>
  edit<List<'comments', Comment>>({ qc: c.qc, key: qk.task(c.d, task), fn: listOf('comments', f) });

const tasks: Record<string, Patch> = {
  'task.new': {
    touches: (d) => [qk.tasks(d)],
    patch: (c, p) => {
      const t = newTask(c, p);
      placeTask({
        qc: c.qc,
        d: c.d,
        t,
        judged: { ...t, state: 'queued', asker: as<{ reporter?: string }>(p).reporter ?? c.me },
        again: false,
      });
    },
    reconcile: (c, _p, r) => {
      const id = (r as { task: number }).task;
      edit<List<'items', Task>>({ qc: c.qc, key: qk.tasks(c.d), fn: listOf('items', (rows) => renumber({ rows, row: c.row, id })) });
    },
  },
  'task.done': verb('done'),
  'task.reopen': verb('reopen'),
  'task.discard': verb('discard'),
  'task.queue': verb('queue'),
  'task.draft': verb('draft'),
  'task.release': verb('release'),
  'task.edit': verb('edit'),
  'task.merge': {
    touches: (d) => [qk.tasks(d)],
    patch: (c, p) => {
      const gone = as<{ tasks: number[] }>(p).tasks;
      edit<List<'items', Task>>({ qc: c.qc, key: qk.tasks(c.d), fn: listOf('items', (l) => l.filter((t) => !gone.includes(t.id))) });
    },
  },
  'task.comment.add': {
    touches: commentKeys,
    patch: (c, p) => {
      const { task, text, reply } = as<{ task: number; text: string; reply?: number }>(p);
      const comment: Comment = {
        id: c.row,
        task,
        author: c.author ?? c.me,
        at: c.now,
        text,
        ...(reply === undefined ? {} : { reply_to: reply }),
      };
      changeComments(c, task, (l) => [...l, comment]);
    },
    // a temp's words go to its agent and write no comment: the placeholder goes
    reconcile: (c, p, r) => {
      const id = (r as { comment?: number }).comment;
      changeComments(c, as<{ task: number }>(p).task, (rows) =>
        id === undefined ? rows.filter((m) => m.id !== c.row) : renumber({ rows, row: c.row, id }),
      );
    },
  },
  'task.comment.edit': {
    touches: commentKeys,
    patch: (c, p) => {
      const { task, comment, text } = as<{ task: number; comment: number; text: string }>(p);
      changeComments(c, task, (l) => l.map((m) => (m.id === comment ? { ...m, text } : m)));
    },
  },
  'task.comment.delete': {
    touches: commentKeys,
    patch: (c, p) => {
      const { task, comment } = as<{ task: number; comment: number }>(p);
      changeComments(c, task, (l) => l.filter((m) => m.id !== comment));
    },
  },
};

// ---- inbox, settings, accounts ----

/** A value as an agent's settings keep it: on or off, a number as text. */
const fieldText = (v: unknown) => {
  if (typeof v !== 'boolean') return String(v);
  return v ? 'on' : 'off';
};

const inboxKeys = (d: string) => [qk.inboxes(d)];
const markItems = (c: Ctx, ids: number[], patch: Partial<InboxItem>) =>
  edit<List<'items', InboxItem>>({
    qc: c.qc,
    key: qk.inboxes(c.d),
    fn: listOf('items', (l) => l.map((i) => (ids.includes(i.id) ? { ...i, ...patch } : i))),
  });

/** Whether a setting.set is of a machine's CPU limit, cellular limit or place for its person's tasks, which node.status shows. */
const onNode = (key: unknown, device: unknown): device is string =>
  typeof device === 'string' && (key === 'cpu_limit_pct' || key === 'cellular_limit' || key === 'own_tasks');

const isNode = (n: Node, device: string) => (device ? n.id === device || n.device === device : n.self);

/** One of those settings on the machine's row; '' is the master's own. */
const changeNode = (c: Ctx, device: string, change: Partial<Pick<Node, 'cpu_limit_pct' | 'cellular_limit' | 'own_tasks'>>) =>
  edit<List<'nodes', Node>>({
    qc: c.qc,
    key: qk.resource(c.d, 'node.status'),
    fn: listOf('nodes', (l) => l.map((n) => (isNode(n, device) ? { ...n, ...change } : n))),
  });

const settings: Record<string, Patch> = {
  'inbox.mark_read': {
    quiet: true,
    touches: inboxKeys,
    patch: (c, p) => markItems(c, as<{ ids: number[] }>(p).ids, { read: true }),
  },
  // A shared run's turns show on lease.get as well as run.list.
  'run.set': { touches: (d) => [qk.resource(d, 'run.list'), qk.resource(d, 'lease.get')] },
  'run.remove': { touches: (d) => [qk.resource(d, 'run.list'), qk.resource(d, 'lease.get')] },
  // One setting at one scope: its own list shows the new value at once; a reset's default, and who differs, only the daemon knows.
  'setting.set': {
    touches: (d, p) => {
      const { key, agent, account, device } = as<{ key: string; agent?: string; account?: string; device?: string }>(p);
      return [
        qk.resource(d, 'settings.list'),
        qk.resource(d, 'settings.get'),
        ...(agent ? [qk.agent(d, agent)] : []),
        ...(key === 'look' ? [qk.agents(d)] : []),
        ...(account ? [qk.accounts(d)] : []),
        ...(onNode(key, device) ? [qk.resource(d, 'node.status')] : []),
        // network_addresses moves the doors; the lease limits show on lease.get.
        qk.resource(d, 'connection.addresses'),
        qk.resource(d, 'lease.get'),
      ];
    },
    // An agent's strip numbers come from its settings but ride no event of their own: read them again.
    reconcile: (c, p) => {
      const agent = as<{ agent?: string }>(p).agent;
      if (agent) void c.qc.invalidateQueries({ queryKey: keyOf(c.d, 'agent.strip', { agent }) });
    },
    patch: (c, p) => {
      const { key, value, reset, comment: _c, request_id: _r, ...scope } = as<Record<string, unknown>>(p);
      // A CPU limit's reset is its default.
      if (onNode(key, scope.device) && (!reset || key === 'cpu_limit_pct'))
        changeNode(c, scope.device, { [key as string]: value ?? SETTINGS.cpu_limit_pct.default });
      if (reset) return;
      // An account's value shows at once on its row.
      if (typeof scope.account === 'string')
        edit<List<'accounts', Account>>({
          qc: c.qc,
          key: qk.accounts(c.d),
          fn: listOf('accounts', (l) => l.map((a) => (a.name === scope.account ? accountAfter(a, { [String(key)]: value }) : a))),
        });
      // An agent's own value shows at once on its detail, as the text its settings keep.
      if (typeof scope.agent === 'string')
        edit<{ settings?: object }>({
          qc: c.qc,
          key: qk.agent(c.d, scope.agent),
          fn: (a) => ({ ...a, settings: { ...a.settings, [String(key)]: fieldText(value) } }),
        });
      // An agent's look shows at once wherever it, or a seat of its, is drawn.
      if (key === 'look') {
        const look = lookFrom(String(value));
        const worn = (a: AgentView) => (a.key === scope.agent || a.hired_from === scope.agent ? { ...a, look } : a);
        edit<List<'agents', AgentView>>({ qc: c.qc, key: qk.agents(c.d), fn: listOf('agents', (l) => l.map(worn)) });
      }
      // A cluster value also shows at once where settings.get is read.
      if (!Object.keys(scope).length)
        edit<Settings>({
          qc: c.qc,
          key: qk.resource(c.d, 'settings.get'),
          fn: (s) => ({ ...s, values: { ...s.values, [String(key)]: value } }),
        });
      edit<SettingsList>({
        qc: c.qc,
        key: keyOf(c.d, 'settings.list', scope),
        fn: (l) => ({
          ...l,
          settings: l.settings.map((i) =>
            i.key === key ? { ...i, value, differs: JSON.stringify(value) !== JSON.stringify(i.default) } : i,
          ),
        }),
      });
    },
  },
  'prefs.set': {
    touches: (d) => [qk.prefs(d), qk.resource(d, 'requests.view')],
    patch: (c, p) => {
      const { nav } = as<{ changes: { nav: NavPrefsChanges } }>(p).changes;
      edit<Prefs>({
        qc: c.qc,
        key: qk.prefs(c.d),
        fn: (s) => {
          const { later, ...rest } = nav;
          const merged = { ...navOf(s).later };
          for (const [k, v] of Object.entries(later ?? {}))
            if (v === null) delete merged[k];
            else merged[k] = v;
          return { ...s, nav: { ...navOf(s), ...rest, ...(later && { later: merged }) } };
        },
      });
      const later = nav.later;
      if (later)
        edit<RequestsView>({ qc: c.qc, key: qk.resource(c.d, 'requests.view'), fn: (v) => viewAfterLater(v, later, Date.parse(c.now)) });
    },
  },
};

const changedProposal = (e: unknown) => {
  const f = classify(e);
  return f.kind === 'refused' && f.gate === 'proposal_changed';
};

const askedDirty = (e: unknown) => {
  const f = classify(e);
  return f.kind === 'refused' && f.gate === 'dirty';
};

export const patches: Record<string, Patch> = {
  'account.remove': accountRemove,
  'action.cancel': accountLoginCancel,
  ...chatWrites,
  ...runWrites,
  ...placeWrites,
  ...deviceWrites,
  ...peopleWrites,
  ...rowWrites,
  ...groupWrites,
  ...tasks,
  ...settings,
  'access.rule_remove': {
    touches: (d, p) => [keyOf(d, 'access.list', { agent: as<{ agent: string }>(p).agent })],
    patch: (c, p) => {
      const { agent, rule } = as<{ agent: string; rule: string }>(p);
      edit<List<'rules', AllowRule>>({
        qc: c.qc,
        key: keyOf(c.d, 'access.list', { agent }),
        fn: listOf('rules', (l) => l.filter((r) => r.rule !== rule)),
      });
    },
  },
  // A secret's value is never cached or shown: its list is read again for the name and the time.
  'secret.set': { touches: (d) => [qk.resource(d, 'secrets.list')] },
  'secret.remove': { touches: (d) => [qk.resource(d, 'secrets.list')] },
  // The mode shows at once on the agent's list; a refusal puts the list back, and the read after settles it.
  'secret.mode': {
    touches: (d) => [qk.resource(d, 'secrets.list')],
    patch: (c, p) => {
      const { agent, workspace, name, runs_only } = as<{ agent?: string; workspace?: string; name: string; runs_only: boolean }>(p);
      const owner = agent ? { agent } : workspace ? { workspace } : null;
      if (!owner) return;
      const scope = agent ? 'agent' : 'workspace';
      edit<List<'secrets', { name: string; scope: string; runs_only: boolean }>>({
        qc: c.qc,
        key: keyOf(c.d, 'secrets.list', owner),
        fn: listOf('secrets', (l) => l.map((x) => (x.name === name && x.scope === scope ? { ...x, runs_only } : x))),
      });
    },
  },
  // It has no feed: the agent page reads it again.
  'agent.context.set': { touches: (d) => [qk.allContexts(d)] },
  // A project's setup is in repos.list, which has no feed; a refusal naming a field is shown under that field.
  'repo.set': {
    touches: (d) => [qk.resource(d, 'repos.list')],
    asks: (e) => e instanceof RpcError && e.code === 'bad_request' && typeof e.data?.field === 'string',
  },
  // No event says an install started.
  'tools.install': { confirm: (d) => [qk.status(d)] },
  // An office change that fails is said where it is arranged: red where it is carried, or in a toast. Its dry runs, one a square while a
  // piece is carried, leave the error line alone.
  // Sent on the office's newest version, which the change before it may just have made.
  'office.change': {
    quiet: true,
    asks: () => true,
    send: (c, p) => {
      const change = as<{ workspace: string }>(p);
      return { ...change, base: officeVersion(c.qc, c.d, change.workspace) };
    },
  },
  'office.undo': { asks: () => true },
  // A worktree that holds work is refused until the person answers; the screen asks, so no error line is raised.
  'agent.retire': { ...agentRetired, asks: askedDirty },
  'workspace.delete': { ...workspaceDeleted, asks: askedDirty },
  // A refused move is said in its own window, whole; a toast would cut it.
  'workspace.move': { asks: () => true },
  // A dismissed result leaves the list that carried it as last_action.
  'action.dismiss': {
    confirm: (d) => [qk.resource(d, 'workspaces.list'), qk.resource(d, 'node.status'), qk.resource(d, 'devices.list'), qk.agents(d)],
  },
  // An answer to a prompt that has ended: its card goes.
  'prompt.answer': {
    kept: true,
    confirm: (d, p) => [qk.agent(d, as<{ agent: string }>(p).agent)],
    asks: isSettled,
    fail: (c, p, e) => {
      const said = settledOf(e);
      if (!said) return false;
      const { agent, prompt } = as<{ agent: string; prompt: string }>(p);
      // The card folds as after any answer; the Requests view says the reason where the buttons were, the chat in one brief toast.
      noteSettled(promptSettledKey(c.d, agent, prompt), said);
      edit<List<'prompts', Prompt>>({
        qc: c.qc,
        key: qk.prompts(c.d, agent),
        fn: listOf('prompts', (l) => l.filter((x) => x.id !== prompt)),
      });
      edit<{ prompt?: Prompt | null }>({
        qc: c.qc,
        key: qk.agent(c.d, agent),
        fn: (d) => (d.prompt?.id === prompt ? { ...d, prompt: null } : d),
      });
      return true;
    },
  },
  // The screen that pressed says a refusal itself.
  'task.ok': { asks: isRefused },
  'task.redo': { asks: isRefused },
  // A held change that ended meanwhile: trying again cannot help.
  'proposal.apply_now': { asks: isSettled },
  'proposal.withdraw': { asks: isSettled },
  // A secret ask or a new Mac's ask that was answered elsewhere: its card says how, in place of its buttons.
  'proposal.secret_save': { asks: isSettled },
  // A decide on a proposal that changed or settled meanwhile: the refusal carries the proposal as it is now, and the card shows that.
  'proposal.decide': {
    confirm: (d) => [qk.hrs(d), qk.resource(d, 'requests.view')],
    asks: (e) => isSettled(e) || changedProposal(e),
    fail: (c, _p, e) => {
      void c.qc.invalidateQueries({ queryKey: qk.hrs(c.d) });
      const proposal = (e as { data?: { proposal?: Proposal } }).data?.proposal;
      if (!proposal) return false;
      edit<{ proposals: Proposal[] }>({
        qc: c.qc,
        key: qk.resource(c.d, 'proposal.list'),
        fn: (l) => ({
          ...l,
          proposals: upsert({ list: l.proposals, item: proposal, same: (x) => x.id === proposal.id }),
        }),
      });
      return true;
    },
  },
};

/** Writes that are one step of what the person did, not all of it: the login window, the draft, the sheet or the tab that followed the
 *  call is gone, so the same call again would do nothing they can see. Their error line has no Try again; the person does the action again. */
const PART_OF_AN_ACTION = [
  'account.login',
  'github.connect',
  'attachment.put',
  'attachment.folder',
  'folder.clone',
  'workspace.create',
  'device.pair',
  'person.invite',
  'person.remove',
  'shell.open',
  'task.comment.add',
];

/** Every write the app makes: the spec's kind and label with the patch registered under the method's name. */
export const writes: Record<string, WriteSpec> = Object.fromEntries(
  Object.entries(APP_WRITES as Record<string, { kind: WriteKind; label: string } | false>).flatMap(([m, facts]) =>
    facts ? [[m, { ...facts, ...(PART_OF_AN_ACTION.includes(m) ? { noRetry: true } : {}), ...patches[m] }]] : [],
  ),
);
