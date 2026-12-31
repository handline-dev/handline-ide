// What an agent does now, as one state with one word, whichever app names it.
import { dotOf } from '#src/model.ts';

export type DotFacts = Parameters<typeof dotOf>[0];
export type AgentLike = { key: string; name: string; state: string } & Partial<Omit<DotFacts, 'state'>> & {
    needs_you?: { kind: string; source?: string } | null;
  };

/** Which mark the agent shows, from the daemon's status: working, waking (starting or restarting), asleep, you (a person must answer),
 * held (a wait by design), error (a real fault, or a stop the daemon raised for a person), or resting. */
export type Activity = 'working' | 'waking' | 'asleep' | 'you' | 'held' | 'error' | 'resting';
/** Each state's one word, wherever the IDE or Town names it. */
// @sort-keys
export const ACTIVITY_WORD: Record<Activity, string> = {
  asleep: 'Asleep',
  error: 'Stopped',
  held: 'Paused',
  resting: 'Idle',
  waking: 'Starting',
  working: 'Working',
  you: 'Your turn',
};
export function activityOf(a: Pick<AgentLike, keyof DotFacts | 'needs_you'>): Activity {
  // A need the daemon raised is a stop, red as the chat's words for it, whatever state it left the agent in.
  if (a.needs_you?.source === 'daemon') return 'error';
  // From the rail dot, which reads AgentView.status first: background work at the prompt is working only while the agent owes something.
  const dot = dotOf({ ...a, has_dialog: a.has_dialog ?? false });
  if (dot === 'running') return 'working';
  // A start that waits on a person (no account can run its model) is their turn, not a start.
  if (dot === 'waking') return a.needs_you ? 'you' : 'waking';
  if (dot === 'parked' || dot === 'none') return 'asleep';
  if (dot === 'waiting') return 'you';
  // A wait on other tasks is a rest with the hourglass, not a hold.
  if (a.status?.state === 'waiting' && a.status.reason === 'task') return 'resting';
  // A usage wall, a full workspace or a paused account is a wait, not an error.
  if (dot === 'blocked') return a.status?.state === 'waiting' || ['wall', 'full'].includes(a.status?.reason ?? '') ? 'held' : 'error';
  return 'resting';
}

/** What an agent at rest shows: idle while its prompt cache is `warm`, asleep once it ends, whether its session is closed or not. */
export function restOf(act: Activity, { warm }: { warm: boolean }): Activity {
  if (act !== 'resting' && act !== 'asleep') return act;
  return warm ? 'resting' : 'asleep';
}

/** Whether a prompt cache that ends at `until` still holds at `now`. */
export const cacheWarm = (until: string | null | undefined, now: number): boolean => !!until && Date.parse(until) > now;

/** `act` as the agent's prompt cache has it at `now`. `cacheUntil` undefined (the daemon did not say): `act` as it is; null or past: cold. */
export function restOfAgent(act: Activity, cacheUntil: string | null | undefined, now: number): Activity {
  return cacheUntil === undefined ? act : restOf(act, { warm: cacheWarm(cacheUntil, now) });
}

/** Whether an agent in error is there because its account's login is gone; one the daemon names (`needs_login`) has its own card. */
export const loginExpired = (
  a: AgentLike & { account?: string | null; needs_login?: unknown },
  accounts: readonly { name: string; login_state: string }[] | undefined,
): boolean => activityOf(a) === 'error' && !a.needs_login && accounts?.find((x) => x.name === a.account)?.login_state === 'needs_login';
