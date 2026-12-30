// What the Settings sheet shows of an AI account: where it runs, how much of its week is left, and what this person may do with it.
import { clockTime } from '@handline/app-core/shared';

import { creditsLine, meteredAccounts, outlookTone, unusedAmount, windowElapsed, weekTone } from '@handline/app-core/usage';
import { loggedInOn, useAccountStop, useOutlook, useRead, useRunsShort, type LoginNeed } from '@handline/app-data';
import { useHello, useMe, useNow } from '@handline/app-react';
import type { Account, Node, Window } from '@handline/client';

export const TOOL_TITLE: Record<string, string> = { claude: 'Claude Code', codex: 'Codex' };

/** The devices an account is logged in on, and the one a login of it runs on: its newest login's, else the daemon's own. */
export function useAccountDevices(a: Account | undefined) {
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const self = nodes.find((n) => n.self);
  const on = a ? nodes.filter((n) => loggedInOn(a, n)) : [];
  const target = nodes.find((n) => n.id === a?.login?.machine) ?? on[0] ?? self;
  return { on, target, self, names: (on.length ? on : target ? [target] : []).map((n) => n.name).join(', ') };
}

/** The login sheet's need: the account's own login, or a new account of `vendor` when no account is named. */
export const needOf = (vendor: string, machine: Node | undefined, account?: string): LoginNeed => ({
  vendor,
  machine: machine?.id ?? '',
  accounts: account ? [account] : [],
});

/** Where now stands in a window, 0 to 1. */
export function useElapsed(w: Window | null, spanMs: number): number | null {
  const now = useNow(60_000);
  return windowElapsed(w, spanMs, now);
}

/** What happens when the 5-hour window runs out before it resets: when, to which account, how long from now, and how loud. Null when it does not. */
export function useStop(a: Account) {
  const stop = useAccountStop(a);
  if (!stop) return null;
  return { at: clockTime(stop.at), left: stop.left, to: stop.to, tone: stop.tone === 'bad' ? ('block' as const) : ('wait' as const) };
}

/** The usage credits spent this month as "+$14.50", and what goes unused at the week's reset as "$5.54"; each null when there is none. */
export function useMoney(a: Account) {
  const outlook = useOutlook('24h').data;
  const budget = meteredAccounts(outlook).find((b) => b.account === a.name);
  const unused = unusedAmount(outlook?.by_account?.find((b) => b.account === a.name)?.forecast);
  return { credit: creditsLine(budget?.extra)?.chip ?? null, unused };
}

const THEME_TONE = { ok: 'ok', warn: 'wait', bad: 'block' } as const;

/** A window's colour from the daemon's verdict at its pace (the theme's name for it). */
export const toneOf = (w: Window | null): 'ok' | 'wait' | 'block' => THEME_TONE[outlookTone(w)];

/** An account's week colour: amber only while its tool's accounts together run short, as on the Mac. */
export const useWeekTone = (a: Account, w: Window | null): 'ok' | 'wait' | 'block' => {
  const short = useRunsShort(a.vendor);
  return THEME_TONE[weekTone(w, short)];
};

/** What this person may do with an account: a member logs in and removes only their own; only the owner stops new agents on one. */
export function useMay(a: Account | undefined) {
  const me = useMe();
  const owner = useHello()?.role === 'owner';
  const mine = !!a && (!a.person || a.person.key === me);
  return { login: mine, remove: owner || mine, pause: owner };
}
