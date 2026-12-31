// What both apps read of an AI account that takes more than one read: its windows, when it stops, and who works on it.
import { activityOf, foldSeats, type FoldedAgent } from '@handline/app-core/shared';
import { accountWindows, moveChoices, moveTarget, stopTime, windowRead } from '@handline/app-core/usage';
import { useNow } from '@handline/app-react';
import type { Account } from '@handline/client';
import { loggedInOn, useMyAccounts } from '#src/login-need.ts';
import { useAccountUsage, useAccounts, useOutlook, useRead } from '#src/read.ts';
import { useAgentDevice } from '#src/task-place.ts';

const FIVE_HOURS = 5 * 3_600_000;

/** An account's plan and its short and long windows, as long as its tool says; `short.none` too once its readings show no 5-hour one. */
export function useAccountWindows(a: Pick<Account, 'name' | 'five_hour' | 'weekly'>) {
  const read = useAccountUsage().data?.accounts.find((u) => u.name === a.name);
  const seen = useOutlook('24h').data?.by_account?.find((b) => b.account === a.name);
  const [short, long] = accountWindows(a, read?.windows);
  const none = short.none || (short.spanMs === FIVE_HOURS && seen?.five_hour === false);
  return { plan: read?.plan ?? null, short: { ...short, none }, long };
}

/** Whether a tool's accounts together run out within the week ahead. */
export const useRunsShort = (vendor: string): boolean =>
  useRead('daemon.status', {}).data?.weeks?.find((w) => w.vendor === vendor)?.short ?? false;

/** The clock is read this often for a stop, so the line goes soon after it. */
const STOP_TICK_MS = 10_000;

/** When the account's agents stop (its 5-hour window running out before it resets), and `to`, the label of the account that takes them
 *  then; no `to` when they wait for the reset. Null when it does not run out. */
export function useAccountStop(a: Account) {
  const now = useNow(STOP_TICK_MS);
  const outlook = useOutlook('24h').data;
  const labels = useAccounts().data?.accounts;
  const room = moveTarget(useAccountUsage().data?.accounts, a);
  const read = windowRead(a.five_hour, a.age_s, now);
  const stop = read.kind === 'pct' ? stopTime({ o: outlook, account: a.name, usedPct: read.pct, now }) : null;
  return stop && { ...stop, to: labels?.find((x) => x.name === room)?.label ?? room };
}

/** The agents on an account folded one per agent (its temps count on it), working ones first, and how many sessions work. */
export function useAccountAgents(a: Pick<Account, 'agents'>): { ordered: FoldedAgent[]; working: number } {
  const all = useRead('agents.list', {}).data?.agents ?? []; // temps too: they run on the account under their agent's name
  const views = new Map(all.map((x) => [x.key, x]));
  const busy = (key: string) => {
    const v = views.get(key);
    return !!v && activityOf(v) === 'working';
  };
  const folded = foldSeats({ agents: all }, a.agents, busy);
  const ordered = [...folded.filter((f) => f.working), ...folded.filter((f) => !f.working)];
  return { ordered, working: folded.reduce((n, f) => n + f.working, 0) };
}

/** The accounts an agent on `current` may be moved to, and which of them are not logged in on its device. */
export function useMoveAccounts(agent: string, current: string) {
  const accounts = useAccounts().data?.accounts ?? [];
  const device = useAgentDevice(agent);
  const mine = useMyAccounts();
  const missing = (a: Account) => (device ? !loggedInOn(a, device) : a.login_state === 'needs_login');
  const choices = moveChoices(accounts, current, { missing, loginable: (a) => !!device && mine.includes(a) });
  return { ...choices, device, missing };
}
