// Writes whose result is known at the press and shows on rows the app has read: each edits those rows at once.
import type { AgentView, DaemonStatus, Device, Lesson, Methods, Node, RequestsView, Workspace } from '@handline/client';
import { edit, type Ctx } from '#src/cache.ts';
import { qk, type Key } from '#src/reads.ts';
import type { Patch } from '#src/write-spec.ts';

const as = <T>(p: never) => p as T;

/** Maps the rows of the list `name` in every entry under `key`; one mapped to null goes. */
function editList<T>({ c, key, name, row }: { c: Ctx; key: Key; name: string; row: (x: T) => T | null }) {
  edit<Record<string, T[]>>({ qc: c.qc, key, fn: (l) => (l[name] ? { ...l, [name]: l[name].flatMap((x) => row(x) ?? []) } : l) });
}

const agentsRead = (c: Ctx, read: (a: AgentView) => boolean) =>
  editList<AgentView>({
    c,
    key: qk.agents(c.d),
    name: 'agents',
    row: (a) => (a.founder_unread && read(a) ? { ...a, founder_unread: 0 } : a),
  });

const editStatus = (c: Ctx, change: Partial<DaemonStatus>) =>
  edit<DaemonStatus>({ qc: c.qc, key: qk.status(c.d), fn: (s) => ({ ...s, ...change }) });

const workspaceAfter = (w: Workspace, { name, remove_folder }: { name?: string; remove_folder?: string }): Workspace => {
  const named = name === undefined ? w : { ...w, name };
  if (remove_folder === undefined) return named;
  const folders = w.folders.filter((f) => f.path !== remove_folder).map((f, i) => ({ ...f, default: i === 0 }));
  return { ...named, folders, folder: folders[0]?.path ?? '', added_folders: folders.slice(1).map((f) => f.path) };
};

type Desk = Methods['desks.list']['result']['desks'][number];
type Note = Methods['agent.memory']['result']['notes'][number];

export const rowWrites: Record<string, Patch> = {
  'chat.seen': {
    quiet: true,
    touches: (d) => [qk.agents(d)],
    patch: (c, p) => agentsRead(c, (a) => a.key === as<{ agent: string }>(p).agent),
  },
  'chat.seen_all': { touches: (d) => [qk.agents(d)], patch: (c) => agentsRead(c, () => true) },
  'requests.seen_all': {
    touches: (d) => [qk.resource(d, 'requests.view')],
    patch: (c, p) => {
      const { workspace } = as<{ workspace?: string }>(p);
      const agents = c.qc.getQueryData<{ agents: AgentView[] }>(qk.agents(c.d))?.agents ?? [];
      edit<RequestsView>({
        qc: c.qc,
        key: qk.resource(c.d, 'requests.view'),
        fn: (view) => {
          if (!view.ended) return view;
          const ended = view.ended.filter(
            (row) => workspace && !agents.some((agent) => agent.key === row.by && agent.workspace === workspace),
          );
          const removed = view.ended.length - ended.length;
          return removed ? { ...view, ended, counts: { ...view.counts, new: view.counts.new - removed } } : view;
        },
      });
    },
  },
  'daemon.pause': { touches: (d) => [qk.status(d)], patch: (c) => editStatus(c, { starts_held: 'hold' }) },
  // The agents whose work it held are read again: the card of one goes with the press.
  'daemon.resume': {
    touches: (d) => [qk.status(d)],
    patch: (c) => editStatus(c, { starts_held: null, paused: null }),
    confirm: (d) => [qk.agents(d)],
  },
  // A finished request that is opened leaves Requests' Done with the press: the daemon's own change comes seconds later.
  'task.seen': {
    quiet: true,
    touches: (d) => [qk.resource(d, 'requests.view')],
    patch: (c, p) =>
      edit<RequestsView>({
        qc: c.qc,
        key: qk.resource(c.d, 'requests.view'),
        fn: (v) => {
          if (!v.ended) return v; // an older daemon lists none
          const ended = v.ended.filter((r) => r.task !== as<{ task: number }>(p).task);
          const left = v.ended.length - ended.length;
          return left ? { ...v, ended, counts: { ...v.counts, new: v.counts.new - left } } : v;
        },
      }),
  },
  'task.send_now': { confirm: (d) => [qk.agents(d)] },
  'device.rename': {
    touches: (d) => [qk.resource(d, 'devices.list'), qk.resource(d, 'node.status')],
    patch: (c, p) => {
      const { device, name } = as<{ device: string; name: string }>(p);
      const named = name.trim();
      editList<Device>({
        c,
        key: qk.resource(c.d, 'devices.list'),
        name: 'devices',
        row: (x) => (x.id === device ? { ...x, name: named } : x),
      });
      editList<Node>({
        c,
        key: qk.resource(c.d, 'node.status'),
        name: 'nodes',
        row: (x) => (x.device === device ? { ...x, name: named } : x),
      });
    },
  },
  'device.notices': {
    touches: (d) => [qk.resource(d, 'devices.list')],
    patch: (c, p) => {
      const all = as<NonNullable<Device['notices']>>(p);
      const given = Object.fromEntries(
        ['replies', 'level', 'kinds', 'every', 'quiet_days', 'quiet_hours', 'tz']
          .filter((k) => k in all)
          .map((k) => [k, all[k as keyof typeof all]]),
      );
      editList<Device>({
        c,
        key: qk.resource(c.d, 'devices.list'),
        name: 'devices',
        row: (x) => (x.current && x.notices ? { ...x, notices: { ...x.notices, ...given } } : x),
      });
    },
  },
  // An added folder shows when the daemon has looked at it: only it knows whether it is a git one.
  'workspace.set': {
    touches: (d) => [qk.resource(d, 'workspaces.list')],
    patch: (c, p) => {
      const { workspace, ...change } = as<{ workspace: string; name?: string; remove_folder?: string }>(p);
      editList<Workspace>({
        c,
        key: qk.resource(c.d, 'workspaces.list'),
        name: 'workspaces',
        row: (w) => (w.key === workspace ? workspaceAfter(w, change) : w),
      });
    },
  },
  // Desks have no feed: their list is read again.
  'desk.pin': {
    touches: (d) => [qk.allDesks(d)],
    patch: (c, p) => {
      const { desk, to } = as<{ desk: string; to?: string }>(p);
      editList<Desk>({
        c,
        key: qk.allDesks(c.d),
        name: 'desks',
        row: (x) => (x.path === desk ? { ...x, pinned_to: to === c.me ? 'founder' : (to ?? '') } : x),
      });
    },
  },
  // Neither lessons nor memory notes have a feed: the agent page reads them again.
  'lesson.remove': {
    touches: (d) => [qk.allLessons(d)],
    patch: (c, p) =>
      editList<Lesson>({ c, key: qk.allLessons(c.d), name: 'items', row: (x) => (x.id === as<{ id: number }>(p).id ? null : x) }),
  },
  'agent.memory.remove': {
    touches: (d, p) => [qk.memory(d, as<{ agent: string }>(p).agent)],
    patch: (c, p) => {
      const { agent, name } = as<{ agent: string; name: string }>(p);
      editList<Note>({ c, key: qk.memory(c.d, agent), name: 'notes', row: (x) => (x.file === name ? null : x) });
    },
  },
  'screen.always_remove': {
    touches: (d) => [qk.resource(d, 'screen.always')],
    patch: (c, p) => {
      const { bundle } = as<{ bundle: string }>(p);
      editList<{ bundle: string }>({
        c,
        key: qk.resource(c.d, 'screen.always'),
        name: 'apps',
        row: (x) => (x.bundle === bundle ? null : x),
      });
    },
  },
  'sandbox.always_remove': {
    touches: (d, p) => [[...qk.resource(d, 'sandbox.always'), as<{ workspace: string }>(p).workspace]],
    patch: (c, p) => {
      const { workspace, kind, value } = as<{ workspace: string; kind: string; value: string }>(p);
      editList<{ kind: string; value: string }>({
        c,
        key: [...qk.resource(c.d, 'sandbox.always'), workspace],
        name: 'entries',
        row: (x) => (x.kind === kind && x.value === value ? null : x),
      });
    },
  },
  'warning.dismiss': {
    touches: (d) => [qk.resource(d, 'requests.view')],
    patch: (c, p) => {
      const { id } = as<{ id: string }>(p);
      const row = (x: { source?: string; id?: string }) => (x.source === 'machine' && x.id === id ? null : x);
      editList({ c, key: qk.resource(c.d, 'requests.view'), name: 'alerts', row });
    },
  },
};
