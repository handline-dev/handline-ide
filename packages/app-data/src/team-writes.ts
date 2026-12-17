// What changing a workspace's teams does to the two lists that hold them: workspaces.list the teams, agents.list who is in which.
import type { AgentView, CallParams, Methods, Workspace } from '@handline/client';
import { edit, type Ctx } from '#src/cache.ts';
import { qk } from '#src/reads.ts';
import { inTeam, teamsAfter } from '#src/teams-after.ts';
import { writeKey, type Patch, type WriteCtx } from '#src/write-spec.ts';

type Agents = { agents: AgentView[] };
type Workspaces = { workspaces: Workspace[] };

const lists = (d: string) => [qk.resource(d, 'workspaces.list'), qk.agents(d)];

const readOf = ({ qc, d }: Ctx) => ({
  agents: qc.getQueryData<Agents>(qk.agents(d))?.agents ?? [],
  workspaces: qc.getQueryData<Workspaces>(qk.resource(d, 'workspaces.list'))?.workspaces ?? [],
});

type Change = CallParams<'teams.change'>;

/** The number the daemon gave the team made here as `id`; `id` itself for any other, and for one not answered yet. */
const numberOf = ({ qc, d }: Ctx, id: number): number => {
  if (id >= 0) return id;
  const made = qc
    .getMutationCache()
    .find({ mutationKey: writeKey(d, 'teams.change'), predicate: (m) => (m.state.context as { row?: number } | undefined)?.row === id });
  return (made?.state.data as Methods['teams.change']['result'] | undefined)?.team ?? id;
};

/** A change that names a team whose make the daemon refused: there is nothing to send, and the make's own refusal is what is told. */
class TeamNotMade extends Error {}

/** `p` with each team it names by the number the daemon knows it by. */
function numbered(c: Ctx, p: Change): Change {
  const { team, teams } = p.op;
  const op = {
    ...p.op,
    ...(typeof team === 'number' && { team: numberOf(c, team) }),
    ...(teams && { teams: teams.map((t) => numberOf(c, t)) }),
  };
  return { ...p, op };
}

/** The team made as `row` is `team` in both lists from now on. */
function renumber(c: WriteCtx, team: number): void {
  edit<Workspaces>({
    qc: c.qc,
    key: qk.resource(c.d, 'workspaces.list'),
    fn: (l) => ({
      ...l,
      workspaces: l.workspaces.map((w) =>
        w.teams?.some((t) => t.id === c.row) ? { ...w, teams: w.teams.map((t) => (t.id === c.row ? { ...t, id: team } : t)) } : w,
      ),
    }),
  });
  edit<Agents>({
    qc: c.qc,
    key: qk.agents(c.d),
    fn: (l) => ({ ...l, agents: l.agents.map((a) => (a.team === c.row ? inTeam(a, team) : a)) }),
  });
}

export const teamWrites: Record<string, Patch> = {
  'teams.change': {
    kept: true, // numberOf reads it, for as long as a screen or a waiting change may hold the team's first id
    touches: lists,
    patch: (c, p) => {
      const { workspace, op } = numbered(c, p);
      const read = readOf(c);
      if (!read.agents.length) return; // who is in a team says whether it stays
      const change = { workspace, op, made: c.row };
      edit<Workspaces>({
        qc: c.qc,
        key: qk.resource(c.d, 'workspaces.list'),
        fn: (l) => ({ ...l, workspaces: teamsAfter({ ...read, ...change, workspaces: l.workspaces }).workspaces }),
      });
      edit<Agents>({
        qc: c.qc,
        key: qk.agents(c.d),
        fn: (l) => ({ ...l, agents: teamsAfter({ ...read, ...change, agents: l.agents }).agents }),
      });
    },
    send: (c, p) => {
      const change = numbered(c, p);
      if ([change.op.team, ...(change.op.teams ?? [])].some((t) => typeof t === 'number' && t < 0)) throw new TeamNotMade();
      return change;
    },
    asks: (e) => e instanceof TeamNotMade,
    reconcile: (c, _p, r) => {
      const { team } = r as Methods['teams.change']['result'];
      if (team !== undefined) renumber(c, team);
    },
  },
  // What an undo puts back only the daemon knows.
  'teams.undo': { confirm: (d) => [...lists(d), qk.resource(d, 'teams.changes')] },
};
