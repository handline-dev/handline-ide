// What the town draws, from what the app already reads: a house per workspace with its lead and its people, and how many of the founder's
// turn the daemon counts in it.
import type { AgentLook, AgentScreen, AgentView, PendingRequest, Workspace } from '@handline/client';
import { activityOf, cacheWarm, type Activity, EMPTY_DIRECTORY, nameOf, withSeats } from '@handline/app-core/shared';
import { holdLine, waitsOf } from '#src/layout/agentList.ts';
import type { Waited } from '#src/ui/waitWords.ts';
import { motionOf, type Motion } from '#src/town/motion.ts';
import { lookOf } from '@handline/app-core/look';
import { withVisitors } from '#src/town/visitors.ts';

/** The kinds of a turn row that ask the founder for an answer. */
const ASKS: PendingRequest['kind'][] = ['allow', 'decide', 'ask'];

/** `queue`: its open tasks; `cached`: its prompt cache holds its conversation; `task` and `steps` (null without a count); `why` it
 *  waits, in the daemon's words. For its card: `team`, `role` (first line), `model`, `effort`, `ctx` (context percent, null when not
 *  known). `motion`: how it moves where it sits (motion.ts). */
export type Person = {
  key: string;
  name: string;
  /** What it is drawn as (sheet.ts lookOf). */
  look?: AgentLook;
  activity: Activity;
  doing: string | null;
  queue: number;
  cached: boolean;
  task?: number | null;
  steps?: { done: number; total: number } | null;
  why?: string | null;
  team?: string;
  /** The id of the group of its workspace it is in (House.groups); none when in no group. */
  groupId?: number;
  role?: string;
  model?: string | null;
  effort?: string | null;
  ctx?: number | null;
  motion?: Motion | null;
  /** At rest because every task it holds waits on another's (AgentView.waits_on); null otherwise. */
  waits?: Waited[] | null;
  /** How many of its messages to the founder are unread. */
  unread?: number;
  /** Its temps at work on a task, who sit at a spare table (helpers.ts). */
  helpers?: Person[];
  /** An agent's temp, one of its agent's `helpers`: its name carries the Helper badge. */
  helper?: boolean;
  /** What its name tag says in the HQ, among people of every office: its office's name and its own. */
  tag?: string;
  /** The web pages it has open (its browser screen): its monitor shows a page and a globe by its name opens it. */
  pages?: AgentScreen[];
  /** In another office than its own, come to wait on the founder by the door (visitors.ts): `tag`, what its name tag says;
   *  `more`, on the first in line only, how many more wait than stand. */
  visit?: { tag: string; more?: number };
  /** Another person of the board, not an agent (others.ts). */
  other?: boolean;
};
/** `hq`: the founder's HQ, where the pinned agents gather and every decision lands. */
export type House = {
  key: string;
  name: string;
  lead: Person | null;
  people: Person[];
  working: number;
  /** How many of the founder's turn are in it, as the daemon counts them: the number its desk, sign and row show. */
  turn: number;
  /** Its workspace's groups in their order, which its office has a room for each of; none when it has no groups. */
  groups?: { id: number; name: string }[];
  hq?: boolean;
  /** A joined cluster's id ('' or none for this board's): its own keys and its people's carry `@<cluster>/` (joined.tsx). */
  cluster?: string;
  /** Who waits on the founder from other offices, standing by this one's door, the longest waiting first (visitors.ts). */
  visitors?: Person[];
  /** The other people of the board who have it open (others.ts). */
  others?: Person[];
};
/** `loose`: the agents of no workspace, who sit at the HQ. */
export type Town = { houses: House[]; loose: Person[] };

/** `was`, one placed in `house`'s office when it was last drawn, as the newest data has it: one of its people, their temps or its visitors. */
export const newestOf = (house: House, was: Person): Person =>
  [...house.people, ...house.people.flatMap((p) => p.helpers ?? []), ...(house.visitors ?? [])].find((p) => p.key === was.key) ?? was;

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
  look: lookOf(a),
  activity: townActivity(a),
  doing: a.task?.title ?? a.doing?.text ?? null,
  queue: a.task_count ?? 0,
  cached: cacheWarm(a.cache_until, now),
  task: a.task?.id ?? null,
  steps: a.steps ?? null,
  why: holdLine(a),
  team,
  ...(a.group === undefined ? {} : { groupId: a.group }),
  role: a.role?.trim() ?? '',
  model: a.model ?? null,
  effort: a.effort ?? null,
  ctx: a.ctx_pct ?? null,
  motion: motionOf(townActivity(a), a.doing?.text, { background: backgroundWork(a) }),
  unread: a.founder_unread ?? 0,
  waits: waitsOf(a),
  pages: (a.screens ?? []).filter((s) => s.source === 'browser'),
});

/** The town from workspaces.list, agents.list and the founder's turn with its count by workspace (requests.view), at `now`. */
export function townOf({
  workspaces,
  agents,
  turn,
  counts,
  seats = [],
  now = Date.now(),
}: {
  workspaces: readonly Workspace[];
  agents: readonly AgentView[];
  turn: readonly PendingRequest[];
  /** The founder's turn by workspace key, as the daemon counts it; a key missing has none. */
  counts: Readonly<Record<string, number>>;
  /** The temps lent from the agents (`hired_from`). */
  seats?: readonly AgentView[];
  now?: number;
}): Town {
  const lent = new Map<string, AgentView[]>();
  for (const s of seats) if (s.hired_from) lent.set(s.hired_from, [...(lent.get(s.hired_from) ?? []), s]);
  const personAt = (a: AgentView, team: string): Person => {
    // Only a temp at work sits at a laptop; one held at the usage limit is not drawn working.
    const helpers = withSeats(a, lent.get(a.key) ?? [])
      .beside.map((s) => {
        // Named as its agent with its own number, as its tab is (useTagOf), on its tag, card and windows alike.
        const tag = nameOf({ ...EMPTY_DIRECTORY, agents: [a, s], numbered: true }, s.key, a.workspace);
        return { ...personOf(s, now, team), helper: true, ...(tag !== a.name ? { name: tag } : {}) };
      })
      .filter((h) => h.activity === 'working' || h.activity === 'waking');
    const own = personOf(a, now, team);
    if (!helpers.length) return own;
    // At rest while its temps work, it works with them.
    if (own.activity !== 'resting') return { ...own, helpers };
    return { ...own, helpers, activity: 'working', motion: 'running' };
  };
  const byKey = new Map(agents.map((a) => [a.key, a]));
  // `agent` is a key, or a name the daemon resolved; either finds the agent.
  const find = (who: string | null | undefined) => (who ? (byKey.get(who) ?? agents.find((a) => a.name === who)) : undefined);
  const built = workspaces.map((w): House => {
    const people = agents.filter((a) => a.workspace === w.key).map((a) => personAt(a, w.name));
    const lead = people.find((p) => p.key === w.lead) ?? null;
    return {
      key: w.key,
      name: w.name,
      lead,
      people,
      working: people.filter((p) => p.activity === 'working').length,
      turn: counts[w.key] ?? 0,
      ...(w.groups?.length ? { groups: w.groups.map(({ id, name }) => ({ id, name })) } : {}),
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
  return { houses, loose };
}
