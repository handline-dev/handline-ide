// What changing a workspace's groups does to the two lists that hold them: workspaces.list the groups, agents.list who is in which.
import type { AgentView, CallParams, Methods, Workspace } from '@handline/client';
import { edit, type Ctx } from '#src/cache.ts';
import { qk } from '#src/reads.ts';
import { inGroup, groupsAfter } from '#src/groups-after.ts';
import { writeKey, type Patch, type WriteCtx } from '#src/write-spec.ts';

type Agents = { agents: AgentView[] };
type Workspaces = { workspaces: Workspace[] };

const lists = (d: string) => [qk.resource(d, 'workspaces.list'), qk.agents(d)];

const readOf = ({ qc, d }: Ctx) => ({
  agents: qc.getQueryData<Agents>(qk.agents(d))?.agents ?? [],
  workspaces: qc.getQueryData<Workspaces>(qk.resource(d, 'workspaces.list'))?.workspaces ?? [],
});

type Change = CallParams<'groups.change'>;

/** The number the daemon gave the group made here as `id`; `id` itself for any other, and for one not answered yet. */
const numberOf = ({ qc, d }: Ctx, id: number): number => {
  if (id >= 0) return id;
  const made = qc
    .getMutationCache()
    .find({ mutationKey: writeKey(d, 'groups.change'), predicate: (m) => (m.state.context as { row?: number } | undefined)?.row === id });
  return (made?.state.data as Methods['groups.change']['result'] | undefined)?.group ?? id;
};

/** A change that names a group whose make the daemon refused: there is nothing to send, and the make's own refusal is what is told. */
class GroupNotMade extends Error {}

/** `p` with each group it names by the number the daemon knows it by. */
function numbered(c: Ctx, p: Change): Change {
  const { group, groups } = p.op;
  const op = {
    ...p.op,
    ...(typeof group === 'number' && { group: numberOf(c, group) }),
    ...(groups && { groups: groups.map((t) => numberOf(c, t)) }),
  };
  return { ...p, op };
}

/** The group made as `row` is `group` in both lists from now on. */
function renumber(c: WriteCtx, group: number): void {
  edit<Workspaces>({
    qc: c.qc,
    key: qk.resource(c.d, 'workspaces.list'),
    fn: (l) => ({
      ...l,
      workspaces: l.workspaces.map((w) =>
        w.groups?.some((t) => t.id === c.row) ? { ...w, groups: w.groups.map((t) => (t.id === c.row ? { ...t, id: group } : t)) } : w,
      ),
    }),
  });
  edit<Agents>({
    qc: c.qc,
    key: qk.agents(c.d),
    fn: (l) => ({ ...l, agents: l.agents.map((a) => (a.group === c.row ? inGroup(a, group) : a)) }),
  });
}

export const groupWrites: Record<string, Patch> = {
  'groups.change': {
    kept: true, // numberOf reads it, for as long as a screen or a waiting change may hold the group's first id
    touches: lists,
    patch: (c, p) => {
      const { workspace, op } = numbered(c, p);
      const read = readOf(c);
      if (!read.agents.length) return; // who is in a group says whether it stays
      const change = { workspace, op, made: c.row };
      edit<Workspaces>({
        qc: c.qc,
        key: qk.resource(c.d, 'workspaces.list'),
        fn: (l) => ({ ...l, workspaces: groupsAfter({ ...read, ...change, workspaces: l.workspaces }).workspaces }),
      });
      edit<Agents>({
        qc: c.qc,
        key: qk.agents(c.d),
        fn: (l) => ({ ...l, agents: groupsAfter({ ...read, ...change, agents: l.agents }).agents }),
      });
    },
    send: (c, p) => {
      const change = numbered(c, p);
      if ([change.op.group, ...(change.op.groups ?? [])].some((t) => typeof t === 'number' && t < 0)) throw new GroupNotMade();
      return change;
    },
    asks: (e) => e instanceof GroupNotMade,
    reconcile: (c, _p, r) => {
      const { group } = r as Methods['groups.change']['result'];
      if (group !== undefined) renumber(c, group);
    },
  },
  // What an undo puts back only the daemon knows.
  'groups.undo': { confirm: (d) => [...lists(d), qk.resource(d, 'groups.changes')] },
};
