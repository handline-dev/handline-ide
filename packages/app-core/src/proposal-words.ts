import { RULE_NAMES } from '#src/rule-names.ts';

// What an HR proposal is called in a list: a plain phrase per kind with the agent's name, not the daemon's `<kind> <agent>`. Pure.

type P = { kind?: string; agent: string; title: string; diff: string; changes?: readonly { kind: string; agent: string }[] | null };

const PHRASE: Record<string, (who: string) => string> = {
  add: (who) => `Add agent ${who}`,
  retire: (who) => `Retire ${who}`,
  rename: (who) => `Rename ${who}`,
  team: (who) => `Make workspace ${who}`,
  settings: (who) => `Change ${who}'s settings`,
  context: (who) => `Change ${who}'s prompt`,
  schedule: (who) => `Change ${who}'s schedule`,
  sandbox: (who) => `Widen ${who}'s sandbox`,
  rules: (who) => (who === 'machine' ? "Change this device's default rules" : `Change ${who}'s rules`),
  run: () => 'Run a command',
};

/** Every step kind the contract names (Proposal.kind), bundle aside; each has a PHRASE and a MANY. */
export const PROPOSAL_KINDS = ['add', 'retire', 'rename', 'team', 'settings', 'context', 'schedule', 'sandbox', 'rules', 'run'] as const;

/** Up to three names, then how many more: "bite, routine, soma and 4 more". */
const names = (who: string[]) =>
  who.length <= 3 ? who.join(', ').replace(/, ([^,]+)$/, ' and $1') : `${who.slice(0, 3).join(', ')} and ${who.length - 3} more`;

/** The same kind of step for several subjects: named where a name is the whole step, else counted by what changes. */
export const MANY: Record<string, (who: string[]) => string> = {
  add: (who) => `Add ${names(who)}`,
  retire: (who) => `Retire ${names(who)}`,
  rename: (who) => `Rename ${names(who)}`,
  team: (who) => `Make workspaces ${names(who)}`,
  settings: (who) => `Change ${who.length} agents' settings`,
  context: (who) => `Change ${who.length} prompts`,
  schedule: (who) => `Change ${who.length} schedules`,
  sandbox: (who) => `Widen ${who.length} sandboxes`,
  rules: (who) => `Change ${who.length} sets of rules`,
  run: (who) => `Run ${who.length} commands`,
};

export { PHRASE };

/** "Change ui's prompt"; a bundle by its steps ("Retire bite, routine and soma, change 2 prompts"); a kind not known keeps the
 *  daemon's title. */
export function proposalTitle(p: P, nameOf: (key: string) => string): string {
  if (p.kind === 'bundle') {
    const byKind = new Map<string, string[]>();
    for (const c of p.changes ?? []) byKind.set(c.kind, [...(byKind.get(c.kind) ?? []), nameOf(c.agent)]);
    const parts = [...byKind].map(
      ([kind, who]) => (who.length === 1 ? PHRASE[kind]?.(who[0]) : MANY[kind]?.(who)) ?? `${kind} ${names(who)}`,
    );
    return parts.length ? parts.map((x, i) => (i ? x.charAt(0).toLowerCase() + x.slice(1) : x)).join(', ') : p.title;
  }
  // A sandbox ask's one line is what it lets the agent do: "Let web reach pypi.org".
  if (p.kind === 'sandbox' && p.diff.trim()) return `Let ${nameOf(p.agent)} ${p.diff.trim()}`;
  const phrase = p.kind ? PHRASE[p.kind] : undefined;
  return phrase ? phrase(nameOf(p.agent)) : p.title;
}

/** A decided proposal's title, where no line under it says why: a command run is called by its Why's first line (never the command,
 *  which can be cut at an id), any other by what it does; `plain` writes the ids inside as names. */
export function decidedTitle(p: P & { reason?: string | null }, nameOf: (key: string) => string, plain: (text: string) => string): string {
  const why = p.reason
    ?.split('\n')
    .find((l) => l.trim())
    ?.trim();
  if (p.kind === 'run') return why ? plain(why) : 'Run a command';
  return plain(proposalTitle(p, nameOf));
}

/** One line of a change, read for a person: what it sets, from what (when the line says), to what. */
export type ChangeRow = { what: string; from?: string; to: string } | { text: string };

const cap = (w: string) => w.charAt(0).toUpperCase() + w.slice(1);
/** A rule is named as the workspace page names it, and a yes or no rule reads Yes or No. */
const word = (key: string, rules: boolean) => (rules && RULE_NAMES[key]) || cap(key.replace(/_/g, ' '));
const YES_NO: Record<string, string> = { true: 'Yes', false: 'No' };
const yes = (v: string, rules: boolean) => (rules && Object.hasOwn(YES_NO, v) ? (YES_NO[v] ?? v) : v);
/** A proposal's change lines as rows: `model: sonnet -> opus` is Model from sonnet to opus, `effort: high` is Effort to high,
 *  `set model of x to opus` is Model to opus; a line in no such form is kept as it is. */
export function changeRows(diff: string, kind?: string): ChangeRow[] {
  const rules = kind === 'rules';
  return diff
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)
    .map((l) => thousands(row(l, rules)));
}

/** A setting kept in thousands (`context_k`) reads its values with the k: Context 700k -> 250k. */
function thousands(r: ChangeRow): ChangeRow {
  if (!('what' in r) || !/ k$/i.test(r.what)) return r;
  const k = (v: string) => (/^\d+(\.\d+)?$/.test(v) ? `${v}k` : v);
  return { what: r.what.replace(/ k$/i, ''), ...(r.from !== undefined ? { from: k(r.from) } : {}), to: k(r.to) };
}

function row(l: string, rules: boolean): ChangeRow {
  const change = /^(?<what>[a-z_ ]+):\s*(?<from>.+?)\s*->\s*(?<to>.+)$/i.exec(l)?.groups;
  if (change) return { what: word(change.what ?? '', rules), from: yes(change.from ?? '', rules), to: yes(change.to ?? '', rules) };
  const set = /^set (?<what>[a-z_ ]+?) of \S+ to (?<to>.+)$/i.exec(l)?.groups;
  if (set) return { what: cap((set.what ?? '').replace(/_/g, ' ')), to: set.to ?? '' };
  const key = /^(?<what>[a-z_]+):\s*(?<to>.+)$/i.exec(l)?.groups;
  if (key && key.what !== 'run' && key.what !== 'cwd') return { what: word(key.what ?? '', rules), to: yes(key.to ?? '', rules) };
  return { text: l };
}
