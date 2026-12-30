// What the chat says while an agent changes accounts at its usage limit, and how the accounts it may go to are ranked: by the room
// left in the tighter of their two windows. Pure: the page passes the accounts and the time.
import type { AgentView, Window } from '@handline/client';
import { shownLeftOfUsed } from '#src/accounts.ts';
import { clockTime, dateTime, shortSpan } from '#src/time.ts';

export type SwitchPhase = 'saving' | 'switching' | 'starting' | 'waiting';

/** The words the chat's turn row shows during a switch; null for a wait, which has its own line. */
export function switchWords(s: { phase: SwitchPhase; to: string | null; waits?: string | null }): string | null {
  if (s.phase === 'saving') return s.waits ? `Preparing to change accounts… · ${waitsWords(s.waits)}` : 'Preparing to change accounts…';
  if (s.phase === 'switching') return `Switching to ${s.to ?? 'another account'}…`;
  if (s.phase === 'starting') return `Starting on ${s.to ?? 'the new account'}…`;
  return null;
}

/** One step of a move: done, under way (the current one) or still to come. */
export type MoveStep = { name: string; state: 'done' | 'now' | 'next' };

const ORDER = ['saving', 'switching', 'starting'] as const;

/** A move's three steps, in the order the daemon goes through them; null for a wait, which is not a move. The current step is the one
 * its phase names, so a long step shows where it is and never looks stopped. */
export function moveSteps(s: { phase: SwitchPhase; from: string; to: string | null; waits?: string | null }): {
  title: string;
  steps: MoveStep[];
  at: number;
  /** It waits on the agent's background work, which agent.move_now ends. */
  background: boolean;
} | null {
  const at = ORDER.indexOf(s.phase as (typeof ORDER)[number]);
  if (at < 0) return null;
  const names = [s.waits ? firstStep(s.waits) : 'Finish turn', `Close on ${s.from}`, `Start on ${s.to ?? 'the new account'}`];
  const background = s.phase === 'saving' && !!s.waits?.startsWith('background: ');
  // Held on a running command, nothing moves yet: the title says what it waits for.
  const title = background
    ? `Moves${s.to ? ` to ${s.to}` : ''} when its running command ends` // copy-ok: the owner's agreed words
    : `Moving to ${s.to ?? 'another account'}`;
  return {
    title,
    steps: names.map((name, i) => ({ name, state: i < at ? 'done' : i === at ? 'now' : 'next' })),
    at,
    background,
  };
}

/** How long the current step has waited, from the switch's since: "34m". */
export const stepWaited = (since: string, now = Date.now()): string => shortSpan(Math.max(0, (now - Date.parse(since)) / 1000));

/** What a saving switch waits for, from the daemon's words: the turn to end, its handoff note, or background: <jobs>. */
const waitsWords = (w: string): string =>
  w === 'the turn to end' ? 'after this turn' : w.startsWith('background: ') ? `after ${w.slice(12)} ends` : `after ${w}`;

/** The first step in a person's words, from what the daemon waits for. */
const firstStep = (w: string): string =>
  w === 'the turn to end'
    ? 'Finish this turn'
    : w === 'its handoff note'
      ? 'Write the handoff note'
      : w.startsWith('background: ')
        ? `Wait for ${w.slice(12)} to end`
        : `Wait for ${w}`;

/** The wait's line: "alpha resets · 5m left"; the clock time it resets at is the line's hover. */
export const waitLine = (from: string, until: string | null, now = Date.now()): string =>
  until && !Number.isNaN(Date.parse(until))
    ? `${from} resets · ${shortSpan(Math.max(60, (Date.parse(until) - now) / 1000))} left`
    : `${from} resets`;

type Acct = { name: string; vendor?: string; five_hour: Window | null; weekly: Window | null };

/** One account in the switch list: room left in each window, the tighter of the two, and when the tighter one resets. */
export type RoomRow = {
  name: string;
  five: number | null;
  week: number | null;
  /** The room the account has: the smaller of the two, null when neither is read. */
  room: number | null;
  /** Which window is the tighter, null when neither is read. */
  tight: 'five' | 'week' | null;
  /** When the tighter window resets, in words, when it is out of room or nearly; else null. */
  resets: string | null;
  current: boolean;
};

const left = (w: Window | null) => (w ? shownLeftOfUsed(w.used_pct) : null);
/** Below this much room the row says when its tighter window resets. */
const LOW_ROOM = 25;

export function roomRow(a: Acct, current: string): RoomRow {
  const five = left(a.five_hour);
  const week = left(a.weekly);
  const tight = five === null && week === null ? null : week === null || (five !== null && five <= week) ? 'five' : 'week';
  const room = tight === 'five' ? five : tight === 'week' ? week : null;
  const w = tight === 'five' ? a.five_hour : tight === 'week' ? a.weekly : null;
  const resets =
    room !== null && room < LOW_ROOM && w?.resets_at ? `resets ${tight === 'five' ? clockTime(w.resets_at) : dateTime(w.resets_at)}` : null;
  return { name: a.name, five, week, room, tight, resets, current: a.name === current };
}

/** The accounts an agent on `current` may switch to, all of its tool: `first` (the daemon's pick) at the top, then most room first, then those not
 * read yet, with the current one last. */
export const roomRows = (accounts: Acct[], current: string, first?: string): RoomRow[] => {
  const rank = (r: RoomRow) => (r.current ? 3 : r.name === first ? 0 : r.room === null ? 2 : 1);
  const own = accounts.find((a) => a.name === current);
  return accounts
    .filter((a) => !own || a.vendor === own.vendor)
    .map((a) => roomRow(a, current))
    .sort((x, y) => rank(x) - rank(y) || (y.room ?? 0) - (x.room ?? 0) || x.name.localeCompare(y.name));
};

/** An account's screen name by its key: its label, the key itself when the list lacks it or it has none. */
export const accountLabel = (accounts: readonly { name: string; label?: string }[] | undefined, name: string): string =>
  accounts?.find((a) => a.name === name)?.label || name;

/** A switch with its accounts named as screens show them, for the words built from it. */
export const labelSwitch = <S extends { from: string; to: string | null }>(s: S, label: (name: string) => string): S => ({
  ...s,
  from: label(s.from),
  to: s.to && label(s.to),
});

/** The account an agent stopped at a limit would switch to: of the accounts `there`, the switch card's first pick. */
export function spareAccount(
  a: Pick<AgentView, 'account_switch' | 'needs_you'>,
  there: Parameters<typeof roomRows>[0],
): RoomRow | undefined {
  if (!a.account_switch) return undefined;
  const offered = a.needs_you?.kind === 'switch_offer' ? a.needs_you.account : undefined;
  return roomRows(there, a.account_switch.from, offered).find((r) => !r.current);
}

/** The accounts an agent on `current` may be moved to, its own first. One `missing` on the agent's device is listed only when a login can
 *  put it there (`loginable`), after the others; the tools come the agent's own first. */
export function moveChoices<A extends { name: string; vendor: string }>(
  accounts: readonly A[],
  current: string,
  { missing, loginable }: { missing: (a: A) => boolean; loginable: (a: A) => boolean },
): { others: A[]; listed: A[]; tools: string[]; vendor: string | undefined } {
  const vendor = accounts.find((a) => a.name === current)?.vendor;
  const others = accounts
    .filter((a) => a.name !== current && (!missing(a) || loginable(a)))
    .sort((x, y) => Number(missing(x)) - Number(missing(y)));
  const listed = [...accounts.filter((a) => a.name === current), ...others];
  const tools = [...new Set(listed.map((a) => a.vendor))].sort((x, y) => Number(y === vendor) - Number(x === vendor));
  return { others, listed, tools, vendor };
}
