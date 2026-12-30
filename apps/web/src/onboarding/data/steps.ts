// Get started: the sidebar's checklist after the first run, each item done by what is true on the machine, not by having walked through it.
import type { Account, Methods, VendorStatus } from '@handline/client';

/** invite: the person joined a team; own: a team on this Mac, which first needs its folder. */
export type Path = 'invite' | 'own';
export type ItemId = 'folder' | 'ai' | 'github' | 'mac' | 'look';

/** The tool every agent needs, whatever AI tool it runs; tmux comes with the app. */
export const BASE_TOOLS: readonly string[] = ['git'];

export type Facts = {
  /** One of the person's own AI accounts is logged in. */
  connected: boolean;
  repos: number;
  agents: number;
  /** The person keeps a look of their own. */
  look: boolean;
  /** A workspace folder has a GitHub remote: whether gh is installed and signed in here. Absent without one, and the item is left out. */
  github?: boolean;
  /** Every Mac grant the app asks for is on. Absent where the app has none to ask (not the Mac app), and the item is left out. */
  mac?: boolean;
};

/** The items of a path, in order: only someone on their own picks a folder. */
export const itemsOf = (path: Path): ItemId[] =>
  path === 'own' ? ['folder', 'ai', 'github', 'mac', 'look'] : ['ai', 'github', 'mac', 'look'];

export function itemsDone(f: Facts): Record<ItemId, boolean> {
  return {
    // An empty start has no folder, and the first workspace's folder may not be a repo yet: its lead is what Start leaves behind.
    folder: f.repos > 0 || f.agents > 0,
    ai: f.connected,
    github: !!f.github,
    mac: !!f.mac,
    look: f.look,
  };
}

/** The checklist of a path: its items with done-ness, the count, and whether it shows (not hidden, not finished). */
export function checklist({ path, facts, hidden }: { path: Path; facts: Facts; hidden: boolean }) {
  const done = itemsDone(facts);
  // The GitHub item is asked only of someone whose folders have a GitHub remote, the permissions only in the Mac app.
  const items = itemsOf(path)
    .filter((id) => (id !== 'github' || facts.github !== undefined) && (id !== 'mac' || facts.mac !== undefined))
    .map((id) => ({ id, done: done[id] }));
  const doneCount = items.filter((i) => i.done).length;
  const allDone = doneCount === items.length;
  return { items, doneCount, total: items.length, allDone, shown: !hidden && !allDone };
}

/** ready: logged in; logging_in: a browser tab or device code is waiting; found: a login outside Handline on this Mac; none: nothing yet. */
export type AiState = 'ready' | 'logging_in' | 'found' | 'none';

export type AiRow = {
  vendor: string;
  state: AiState;
  /** The account that is ready or logging in, else one made earlier that is not logged in: a login goes to it. */
  account: string | null;
  /** The logged-in (or logging-in) account's email. */
  email: string | null;
  /** The found login's folder, as account.adopt takes it. */
  source: string | null;
  /** codex: the found login is used as it is; claude: it logs in once. */
  adoptable: boolean;
  installed: boolean;
  /** The command that installs the vendor's binary. */
  fix: string;
};

type Found = Methods['accounts.discover']['result']['found'][number];
type AccountFacts = Pick<Account, 'name' | 'vendor' | 'login_state' | 'email' | 'login'>;

/** The vendors this screen offers, in order. */
export const AI_VENDORS: readonly string[] = ['claude', 'codex'];

/** One row per vendor the daemon can run and this screen offers: its account if one exists, else a login found on this Mac. */
export function aiRows({
  vendors,
  found,
  accounts,
  shown = AI_VENDORS,
}: {
  vendors: VendorStatus[];
  found: Found[];
  accounts: AccountFacts[];
  shown?: readonly string[];
}): AiRow[] {
  return shown.flatMap((vendor) => {
    const v = vendors.find((x) => x.vendor === vendor);
    if (!v) return [];
    const mine = accounts.filter((a) => a.vendor === vendor);
    const ready = mine.find((a) => a.login_state === 'ok');
    const pending = mine.find((a) => a.login?.state === 'waiting' || a.login?.state === 'code_sent');
    const f = found.find((x) => x.vendor === vendor && x.logged_in !== false);
    const state: AiState = ready ? 'ready' : pending ? 'logging_in' : f ? 'found' : 'none';
    const account = ready ?? pending ?? mine[0];
    return [
      {
        vendor,
        state,
        account: account?.name ?? null,
        email: (ready ?? pending)?.email ?? null,
        source: f?.source ?? null,
        adoptable: f?.adoptable ?? false,
        installed: v.installed,
        fix: v.fix,
      },
    ];
  });
}
