// The logins a workspace's move asks for, as the Move window's rows: which are ticked, which are done, and what the daemon's newer read
// changes in them. Pure.
import type { Methods } from '@handline/client';

type Need = Methods['workspace.move.login_needs']['result']['needs'][number];

export type LoginRow = {
  vendor: string;
  /** The accounts that would do, best first; none when one is added. */
  accounts: string[];
  /** The one picked of them. */
  account?: string;
  agents: number;
  on: boolean;
  /** Logged in there since the window opened. */
  done?: boolean;
  /** Why its last login failed. */
  failed?: string;
};

export const rowsOf = (needs: Need[]): LoginRow[] =>
  needs.map(({ login_need: n, agent_count }) => ({
    vendor: n.vendor,
    accounts: n.accounts,
    account: n.accounts[0],
    agents: agent_count,
    on: true,
  }));

const exact = (r: LoginRow, n: Need['login_need']) =>
  r.accounts.length === n.accounts.length && n.accounts.every((a) => r.accounts.includes(a));
/** The same need with another list: an account reached its limit, or one was added for a tool that had none. */
const shifted = (r: LoginRow, n: Need['login_need']) =>
  !r.accounts.length || !n.accounts.length || n.accounts.some((a) => r.accounts.includes(a));

/** The rows after the daemon was asked again. A need it still names keeps its row's tick, and its pick while that would still do; a new
 * one is a new row. A row it no longer names is done only when one of its accounts is among `there`, the ones logged in on the device:
 * the daemon names no need either for a device that takes no agent now. */
export const settled = (rows: LoginRow[], needs: Need[], there: { name: string; vendor: string }[]): LoginRow[] => {
  const left = [...needs];
  const take = (r: LoginRow, fits: typeof exact) => {
    const at = left.findIndex(({ login_need: n }) => n.vendor === r.vendor && fits(r, n));
    return at < 0 ? undefined : left.splice(at, 1)[0];
  };
  const firsts = rows.map((r) => (r.done ? undefined : take(r, exact)));
  const next = rows.map((r, i): LoginRow => {
    if (r.done) return r;
    const need = firsts[i] ?? take(r, shifted);
    if (need) {
      const { accounts } = need.login_need;
      const account = r.account && accounts.includes(r.account) ? r.account : accounts[0];
      return { ...r, accounts, account, agents: need.agent_count };
    }
    const done = there.some((a) => a.vendor === r.vendor && (!r.accounts.length || r.accounts.includes(a.name)));
    return done ? { ...r, done } : r;
  });
  return [...next, ...rowsOf(left)];
};

/** The rows once `account` is logged in there: every row it would do for is done. */
export const loggedIn = (rows: LoginRow[], at: number, account: string): LoginRow[] =>
  rows.map((r, i) =>
    i === at || r.accounts.includes(account) ? { ...r, done: true, failed: undefined, ...(i === at && { account }) } : r,
  );

/** The rows after the login of row `at` did not finish: an account added for it is the row's from then on. */
export const notLoggedIn = (rows: LoginRow[], at: number, { account, failed }: { account?: string; failed?: string }): LoginRow[] =>
  rows.map((r, i) =>
    i !== at ? r : { ...r, failed, ...(failed !== undefined && account && !r.accounts.length && { accounts: [account], account }) },
  );

/** The next login to run: the first ticked row not done; -1 when there is none. */
export const nextLogin = (rows: LoginRow[]): number => rows.findIndex((r) => r.on && !r.done);
