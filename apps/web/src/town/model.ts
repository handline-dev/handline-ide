// What the town draws, from what the app already reads: a house per workspace with its lead and its people, and the founder's decisions,
// each in the house of the agent that asks.
import type { AgentView, PendingRequest, Workspace } from '@handline/client';
import { activityOf, holdLine, waitsOf, type Activity } from '#src/layout/agentList.ts';
import type { Waits } from '#src/ui/WaitsOn.tsx';
import { motionOf, type Motion } from '#src/town/motion.ts';
import { withSeats } from '@handline/app-core/shared';
import { withVisitors } from '#src/town/visitors.ts';

/** The kinds of a turn row that ask the founder for an answer. */
const ASKS: PendingRequest['kind'][] = ['allow', 'decide', 'ask'];

/** What a person is doing, in a word. */
export const WORDS: Record<Activity, string> = {
  working: 'Working',
  waking: 'Starting',
  asleep: 'Asleep',
  you: 'Your turn',
  held: 'Paused',
  error: 'Stopped',
  resting: 'Idle',
};

/** `queue`: its open tasks; `cached`: its prompt cache holds its conversation; `task` and `steps` (null without a count); `why` it
 *  waits, in the daemon's words. For its card: `team`, `role` (first line), `model`, `effort`, `ctx` (context percent, null when not
 *  known). `motion`: how it moves where it sits (motion.ts). */
export type Person = {
  key: string;
  name: string;
  activity: Activity;
  doing: string | null;
  queue: number;
  cached: boolean;
  task?: number | null;
  steps?: { done: number; total: number } | null;
  why?: string | null;
  team?: string;
  role?: string;
  model?: string | null;
  effort?: string | null;
  ctx?: number | null;
  motion?: Motion | null;
  /** At rest because every task it holds waits on another's (AgentView.waits_on); null otherwise. */
  waits?: Waits | null;
  /** How many of its messages to the founder are unread. */
  unread?: number;
  /** Its temps at work on a task, who sit at a spare table (helpers.ts). */
  helpers?: Person[];
  /** In another office than its own, come to wait on the founder by the door (visitors.ts): `tag`, what its name tag says, '' for none;
   *  `row`, its figure on the people sheet as its own office gives it, so it looks the same here. */
  visit?: { tag: string; row: number };
};
export type Decision = { id: string; task: number | null; title: string; agent: string | null; house: string | null };
/** `hq`: the founder's HQ, where the pinned agents gather and every decision lands. */
export type House = {
  key: string;
  name: string;
  lead: Person | null;
  people: Person[];
  working: number;
  decisions: Decision[];
  hq?: boolean;
  /** A joined cluster's id ('' or none for this board's): its own keys and its people's carry `@<cluster>/` (joined.tsx). */
  cluster?: string;
  /** Who waits on the founder from other offices, standing by this one's door, the longest waiting first (visitors.ts). */
  visitors?: Person[];
};
/** `loose`: the agents of no workspace, who stand at the HQ. */
export type Town = { houses: House[]; decisions: Decision[]; loose: Person[] };

/** What the town shows a person doing: working too while it rests at its prompt and its subagents or background commands run; a
 *  Monitor watch is waiting, not work. One with no session or waiting for a time rests: its prompt cache alone says whether it stays at its desk. */
const backgroundWork = (a: AgentView) => (a.background ?? []).some((j) => j.kind !== 'monitor');
function townActivity(a: AgentView): Activity {
  const act = activityOf(a);
  if (act === 'asleep') return 'resting';
  return act === 'resting' && backgroundWork(a) ? 'working' : act;
}

const personOf = (a: AgentView, now: number, team: string): Person => ({
  key: a.key,
  name: a.name,
  activity: townActivity(a),
  doing: a.task?.title ?? a.doing?.text ?? null,
  queue: a.task_count ?? 0,
  cached: !!a.cache_until && Date.parse(a.cache_until) > now,
  task: a.task?.id ?? null,
  steps: a.steps ?? null,
  why: holdLine(a),
  team,
  role: a.role?.trim() ?? '',
  model: a.model ?? null,
  effort: a.effort ?? null,
  ctx: a.ctx_pct ?? null,
  motion: motionOf(townActivity(a), a.doing?.text, { background: backgroundWork(a) }),
  unread: a.founder_unread ?? 0,
  waits: waitsOf(a),
});

/** The town from workspaces.list, agents.list and the founder's turn, at `now`. A request whose agent is in no house is only in the
 *  founder's. */
export function townOf({
  workspaces,
  agents,
  turn,
  seats = [],
  now = Date.now(),
}: {
  workspaces: readonly Workspace[];
  agents: readonly AgentView[];
  turn: readonly PendingRequest[];
  /** The temps lent from the agents (`hired_from`). */
  seats?: readonly AgentView[];
  now?: number;
}): Town {
  const lent = new Map<string, AgentView[]>();
  for (const s of seats) if (s.hired_from) lent.set(s.hired_from, [...(lent.get(s.hired_from) ?? []), s]);
  const personAt = (a: AgentView, team: string): Person => {
    const helpers = withSeats(a, lent.get(a.key) ?? []).beside.map((s) => personOf(s, now, team));
    const own = personOf(a, now, team);
    if (!helpers.length) return own;
    // At rest while its temps work, it works with them.
    if (own.activity !== 'resting') return { ...own, helpers };
    return { ...own, helpers, activity: 'working', motion: 'running' };
  };
  const byKey = new Map(agents.map((a) => [a.key, a]));
  // `agent` is a key, or a name the daemon resolved; either finds the agent.
  const find = (who: string | null | undefined) => (who ? (byKey.get(who) ?? agents.find((a) => a.name === who)) : undefined);
  const decisions: Decision[] = turn.map((p, i) => {
    const a = find(p.agent);
    return {
      id: p.id ?? `${p.task ?? 'x'}-${i}`,
      task: p.task,
      title: p.title,
      agent: a?.name ?? p.agent ?? null,
      house: a?.workspace ?? null,
    };
  });
  const built = workspaces.map((w): House => {
    const people = agents.filter((a) => a.workspace === w.key).map((a) => personAt(a, w.name));
    const lead = people.find((p) => p.key === w.lead) ?? null;
    return {
      key: w.key,
      name: w.name,
      lead,
      people,
      working: people.filter((p) => p.activity === 'working').length,
      decisions: decisions.filter((d) => d.house === w.key),
    };
  });
  // Who asks the founder something that wants an answer; a comment or a note only tells.
  const asking = turn.flatMap((p) => {
    const a = ASKS.includes(p.kind) ? find(p.agent) : undefined;
    return a ? [{ agent: a.key, at: p.last_at }] : [];
  });
  const houses = withVisitors(built, asking);
  const known = new Set(workspaces.map((w) => w.key));
  const loose = agents.filter((a) => !known.has(a.workspace)).map((a) => personOf(a, now, ''));
  return { houses, decisions, loose };
}
