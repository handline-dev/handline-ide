// A wait at a usage limit in words, with the one thing that ends it: the chat's bar, the status bar's panel and both apps say the same.
import type { AgentView } from '@handline/client';
import { roomRow, type RoomRow } from '#src/account-switch.ts';

type LimitWait = NonNullable<AgentView['limit_wait']>;

/** `switch`: another account of its tool; `switch_tool`: another tool's account; `accounts`: nothing has room, so add or look. */
export type LimitAction = 'switch' | 'switch_tool' | 'accounts';

export type LimitContext = {
  /** A person's name for an account, and the tool an account runs. */
  account: (name: string) => string;
  vendorOf: (name: string) => string | undefined;
  clock: (iso: string) => string;
};

/** A tool as the line names it, short: the accounts are "Claude" accounts though the tool that runs them is Claude Code. */
const toolBrand = (vendor: string): string => ({ claude: 'Claude', codex: 'Codex', opencode: 'OpenCode' })[vendor] ?? vendor;

export function limitLine(w: LimitWait, c: LimitContext): { subject: string; reason: string | null; action: LimitAction | null } {
  const own = `${c.account(w.account)} at its limit`;
  const resets = w.until ? `resets ${c.clock(w.until)}` : null;
  if (w.accounts.length) return { subject: own, reason: resets, action: 'switch' };
  const across: LimitAction | null = w.other_tools.length ? 'switch_tool' : null;
  const vendor = c.vendorOf(w.account);
  const first = w.first_reset;
  // Neither a pinned agent nor one whose other accounts are paused or logged out may say "every account".
  if (!first || !vendor) return { subject: own, reason: resets, action: across };
  return {
    subject: `Every ${toolBrand(vendor)} account is at its limit`, // copy-ok: the agreed words
    reason: first.until ? `${c.account(first.account)} resets ${c.clock(first.until)}` : null,
    action: across ?? 'accounts',
  };
}

/** The rows of the switch menu: the accounts of its tool a switch takes, then other tools', in the daemon's order, then the one it waits on. */
export const switchRows = (accounts: Parameters<typeof roomRow>[0][], w: LimitWait): RoomRow[] =>
  [...w.accounts, ...w.other_tools, w.account].flatMap((name) => {
    const a = accounts.find((x) => x.name === name);
    return a ? [roomRow(a, w.account)] : [];
  });
