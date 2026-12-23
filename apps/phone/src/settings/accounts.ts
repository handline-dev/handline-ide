// What the Settings sheet shows of an AI account: where it runs, how much of its week is left, and what this person may do with it.
import { accountWindows, outlookTone, shownLeftOfUsed, weekTone } from '@handline/app-core/usage';
import { loggedInOn, useAccountUsage, useRead, type LoginNeed } from '@handline/app-data';
import { useHello, useMe } from '@handline/app-react';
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

/** Its plan and its two windows; the week is the long one. */
export function useAccountRead(a: Account) {
  const read = useAccountUsage().data?.accounts.find((u) => u.name === a.name);
  const [short, long] = accountWindows(a, read?.windows);
  return { plan: read?.plan ?? null, short, long };
}

export const leftOf = (w: Window | null): number | null => (w ? shownLeftOfUsed(w.used_pct) : null);

const THEME_TONE = { ok: 'ok', warn: 'wait', bad: 'block' } as const;

/** A window's colour from the daemon's verdict at its pace (the theme's name for it). */
export const toneOf = (w: Window | null): 'ok' | 'wait' | 'block' => THEME_TONE[outlookTone(w)];

/** An account's week colour: amber only while its tool's accounts together run short, as on the Mac. */
export const useWeekTone = (a: Account, w: Window | null): 'ok' | 'wait' | 'block' => {
  const short = useRead('daemon.status', {}).data?.weeks?.find((x) => x.vendor === a.vendor)?.short ?? false;
  return THEME_TONE[weekTone(w, short)];
};

/** What this person may do with an account: a member logs in and removes only their own; only the owner stops new agents on one. */
export function useMay(a: Account | undefined) {
  const me = useMe();
  const owner = useHello()?.role === 'owner';
  const mine = !!a && (!a.person || a.person.key === me);
  return { login: mine, remove: owner || mine, pause: owner };
}
