// An agent's own temps, as the daemon reads them: whose settings one works with, and what a person's view leaves out, the talk between
// the two.

/** The agent a temp was hired from, "" for anyone else. */
export function hiredFrom(sessions: Map<string, unknown>, key: string): string {
  return (sessions.get(key) as { fx?: { view?: { hired_from?: string } } } | undefined)?.fx?.view?.hired_from ?? '';
}

/** The agent whose variables, secrets and settings key works with: the one a temp was hired from, else key itself. */
export const agentOf = (sessions: Map<string, unknown>, key: string): string => hiredFrom(sessions, key) || key;

/** The settings a temp holds itself, as the daemon keeps them (go/data/team/roster.go seatOwn and toolOwn, and its folder). */
export const HELD = ['look', 'repo', 'vendor', 'model', 'effort'];

/** The agent whose value of setting key agent reads and writes: a temp's is the agent's it was hired from, but for HELD. */
export const keeperOf = (sessions: Map<string, unknown>, agent: string, key: string): string =>
  HELD.includes(key) ? agent : agentOf(sessions, agent);

/** Whether a and b are an agent and one of its own temps, either way. */
export function between(sessions: Map<string, unknown>, a: string, b: string): boolean {
  return !!a && !!b && (hiredFrom(sessions, a) === b || hiredFrom(sessions, b) === a);
}

/** What of a task says a comment was put before a person: its Ready (review.comment), its turns to a person, and the comments a turn to
 * the founder was given or moved to (asked). */
export type PutBefore = {
  review?: { comment?: number | null } | null;
  turns?: { agent: string; comment?: number | null }[];
  turnLog?: { who: string; turn?: string; comment?: number | null }[];
  asked?: number[];
};

const person = (key: string) => key === 'human' || /^p\d+$/.test(key);

/** The comments of task t put before a person, whoever wrote them: a person's view keeps them. */
export function putBefore(t: PutBefore): Set<number> {
  const ids = [
    t.review?.comment,
    ...(t.asked ?? []),
    ...(t.turns ?? []).filter((u) => person(u.agent)).map((u) => u.comment),
    ...(t.turnLog ?? []).filter((n) => n.turn === 'push' && person(n.who.split(' → ')[1] ?? '')).map((n) => n.comment),
  ];
  return new Set(ids.filter((id): id is number => typeof id === 'number' && id > 0));
}

/** Whether comment m of task t is such talk: a temp's, or an agent's that names (<@key>) only its own temps, unless it was put before a
 * person (putBefore). */
export function tempComment(sessions: Map<string, unknown>, t: PutBefore, m: { id: number; author: string; text: string }): boolean {
  if (putBefore(t).has(m.id)) return false;
  const { author, text: body } = m;
  if (hiredFrom(sessions, author)) return true;
  const named = [...body.matchAll(/<@([a-z][a-z0-9.-]*)>/g)].map((m) => m[1]); // the fake's keys: a7, human, handline.ui
  return named.length > 0 && named.every((k) => hiredFrom(sessions, k) === author);
}
