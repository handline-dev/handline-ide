import { SETTINGS } from '@handline/client';
import { effortWord } from '#src/effort-word.ts';

// What an HR proposal is called in a list: a plain phrase per kind with the agent's name, not the daemon's `<kind> <agent>`. Pure.

type P = {
  kind?: string;
  agent: string;
  title: string;
  diff: string;
  changes?: readonly { kind: string; agent: string; diff?: string }[] | null;
  secret?: { names: readonly { op?: string }[] } | null;
  move?: { workspace: string; to: string } | null;
};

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
  call: (who) => `Make a change for ${who}`,
};

/** Every step kind the contract names (Proposal.kind), bundle aside; each has a PHRASE and a MANY. */
export const PROPOSAL_KINDS = [
  'add',
  'retire',
  'rename',
  'team',
  'settings',
  'context',
  'schedule',
  'sandbox',
  'rules',
  'run',
  'call',
] as const;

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
  call: (who) => `Make ${who.length} changes`,
};

export { PHRASE };

/** The name of the workspace an agent is in; '' when it is not known. */
export type TeamOf = (agent: string) => string;

/** The texts a prompt change replaces (role, base, rules), as the daemon's lines name them. */
const textsIn = (diff: string) => [...diff.matchAll(/^\s*replace (role|base|rules) of /gm)].map((m) => m[1] ?? '');

const onlyRules = (diff: string) => new Set(textsIn(diff)).size === 1 && textsIn(diff)[0] === 'rules';

/** A prompt change is called by the text it replaces and whose that is: the rules are the whole workspace's, whichever agent it names. */
function promptTitle(c: { agent: string; diff?: string }, nameOf: (key: string) => string, teamOf: TeamOf): string {
  const texts = new Set(textsIn(c.diff ?? ''));
  const [only] = texts;
  if (texts.size !== 1 || !only) return `Change ${nameOf(c.agent)}'s prompt`;
  if (only !== 'rules') return `Change ${nameOf(c.agent)}'s ${only}`;
  const team = teamOf(c.agent);
  return team ? `Change ${team}'s rules` : 'Change workspace rules';
}

/** A bundle's prompt changes: one named whole, several counted; the texts of one agent are its one prompt. */
function promptsTitle(changes: NonNullable<P['changes']>, nameOf: (key: string) => string, teamOf: TeamOf): string {
  const diffs = new Map<string, string[]>();
  for (const c of changes) if (c.kind === 'context') diffs.set(c.agent, [...(diffs.get(c.agent) ?? []), c.diff ?? '']);
  const titles = [...diffs].map(([agent, diff]) => promptTitle({ agent, diff: diff.join('\n') }, nameOf, teamOf));
  return titles.length === 1 && titles[0] ? titles[0] : `Change ${titles.length} prompts`;
}

const scheduleVerb = (diff: string) => (/^\s*change /.test(diff) ? 'Change' : /^\s*stop /.test(diff) ? 'Stop' : 'New');
/** In the chat of the agent it is for, a change needs no name: "Change settings", "New schedule". */
const OWN: Record<string, (diff: string) => string> = {
  settings: () => 'Change settings',
  context: (diff) => {
    const texts = new Set(textsIn(diff));
    return `Change ${texts.size === 1 ? [...texts].join('') : 'prompt'}`;
  },
  rules: () => 'Change rules',
  schedule: (diff) => `${scheduleVerb(diff)} schedule`,
};

/** "Change ui's prompt"; a bundle by its steps ("Retire bite, routine and soma, change 2 prompts"); a kind not known keeps the
 *  daemon's title. */
/** What a secret ask does as a whole: every name added, every name deleted, or a mix (a mode change among them). */
export function secretVerb(ask: { names: readonly { op?: string }[] }): 'add' | 'delete' | 'change' {
  const ops = new Set(ask.names.map((n) => n.op ?? 'add'));
  if (ops.size === 1 && ops.has('add')) return 'add';
  if (ops.size === 1 && ops.has('remove')) return 'delete';
  return 'change';
}

const SECRET_VERB = { add: 'Add', delete: 'Delete', change: 'Change' } as const;

export function proposalTitle(p: P, nameOf: (key: string) => string, opts: { chatOf?: string; teamOf?: TeamOf } = {}): string {
  const teamOf = opts.teamOf ?? (() => '');
  const own = opts.chatOf !== undefined && p.agent === opts.chatOf && p.kind ? OWN[p.kind] : undefined;
  // The rules are not that agent's own: they are named by their workspace in its chat too.
  if (own && !(p.kind === 'context' && onlyRules(p.diff))) return own(p.diff);
  if (p.kind === 'bundle') {
    const byKind = new Map<string, string[]>();
    for (const c of p.changes ?? []) byKind.set(c.kind, [...(byKind.get(c.kind) ?? []), nameOf(c.agent)]);
    const parts = [...byKind].map(([kind, who]) => {
      if (kind === 'context') return promptsTitle(p.changes ?? [], nameOf, teamOf);
      return (who.length === 1 ? PHRASE[kind]?.(who[0]) : MANY[kind]?.(who)) ?? `${kind} ${names(who)}`;
    });
    return parts.length ? parts.map((x, i) => (i ? x.charAt(0).toLowerCase() + x.slice(1) : x)).join(', ') : p.title;
  }
  // A secret ask is called by what it does and to how many: all adds Add, all deletes Delete, a mix Change.
  if (p.kind === 'secret' && p.secret) {
    const n = p.secret.names.length;
    return `${SECRET_VERB[secretVerb(p.secret)]} ${n === 1 ? 'a secret' : `${n} secrets`}`;
  }
  // A sandbox ask's one line is what it lets the agent do: "Let web reach pypi.org".
  if (p.kind === 'sandbox' && p.diff.trim()) return `Let ${nameOf(p.agent)} ${p.diff.trim()}`;
  if (p.kind === 'context') return promptTitle(p, nameOf, teamOf);
  if (p.move) return `Move ${p.move.workspace} workspace to ${p.move.to}`;
  const phrase = p.kind ? PHRASE[p.kind] : undefined;
  return phrase ? phrase(nameOf(p.agent)) : p.title;
}

/** A decided proposal's title, where no line under it says why: a command run is called by its Why's first line (never the command,
 *  which can be cut at an id), any other by what it does; `plain` writes the ids inside as names. */
export function decidedTitle(
  p: P & { reason?: string | null },
  nameOf: (key: string) => string,
  { plain, teamOf }: { plain: (text: string) => string; teamOf?: TeamOf },
): string {
  const why = p.reason
    ?.split('\n')
    .find((l) => l.trim())
    ?.trim();
  if (p.kind === 'run') return why ? plain(why) : 'Run a command';
  return plain(proposalTitle(p, nameOf, { teamOf }));
}

const HANG = { link: 'Page', page: 'Page', picture: 'Picture', file: 'File' } as const;

type Hang = { kind: keyof typeof HANG; ref: string; title?: string; file?: { name: string }; place_error?: string };

/** Why a thing has no place to hang; `inTown`: the person can make one there; `onPhone`: the words where there is no Town to open. */
type NoPlace = { said: string; inTown: boolean; onPhone?: string };
type HangRow = { what: string; to: string; title: string | null; noPlace: NoPlace | null; moved: string | null; refused: string | null };

/** What a hang asks to put up: a link or a page by its whole address, a picture or a file by its name; and the agent's own title for it, null
 *  when it says no more than that. `noPlace`: why there is no place for it. `error` is the waiting proposal's own: `moved` says its place was
 *  taken before the last Allow, `refused` any other. */
export function hangRow(h: Hang, error?: string | null): HangRow {
  const address = h.kind === 'link' || h.kind === 'page';
  const to = address ? h.ref : (h.file?.name ?? h.title ?? h.ref);
  const noPlace = h.place_error ? noPlaceFor(h.place_error) : null;
  const moved = error && /^the place to hang this changed/i.test(error) ? 'Place changed · Allow again' : null;
  return { what: HANG[h.kind], to, title: titleBeside(h, to), noPlace, moved, refused: moved ? null : (error ?? null) };
}

/** From the daemon's `place_error`: a full office or one never opened in few words, anything else in the daemon's own. */
function noPlaceFor(why: string): NoPlace {
  if (/no free place/i.test(why)) return { said: 'No free place', inTown: true };
  if (/nobody has drawn this office/i.test(why))
    return { said: 'Office not opened yet', inTown: true, onPhone: 'Open the office on your Mac' };
  return { said: why.charAt(0).toUpperCase() + why.slice(1), inTown: false };
}

/** A title or an address with what says nothing more left out: case, the ends' spaces, http(s)://, www. and a last slash. */
const bare = (t: string) =>
  t
    .trim()
    .toLowerCase()
    .replace(/^https?:\/\//, '')
    .replace(/^www\./, '')
    .replace(/\/$/, '');

/** The agent's own title for the thing, when it says more than the row `shown` does; a file's name without its extension does not. */
function titleBeside(h: Hang, shown: string): string | null {
  const title = h.title?.trim();
  if (!title) return null;
  const same = [shown, ...(h.file ? [shown.replace(/\.[^.]+$/, '')] : [])].some((x) => bare(x) === bare(title));
  return same ? null : title;
}

/** One line of a change, read for a person: what it sets, from what (when the line says), to what. */
/** `reset`: `to` is the default the setting falls back to ("effort: high -> default medium"). */
export type ChangeRow = { what: string; from?: string; to: string; reset?: true } | { text: string };

const cap = (w: string) => w.charAt(0).toUpperCase() + w.slice(1);
/** A setting is named as the Settings screen names it (the registry's label), and a yes or no rule reads Yes or No. */
const word = (key: string) =>
  Object.hasOwn(SETTINGS, key) ? SETTINGS[key as keyof typeof SETTINGS].label : cap(key.replace(/_k$/i, '').replace(/_/g, ' '));
const YES_NO: Record<string, string> = { true: 'Yes', false: 'No' };
const yes = (v: string, rules: boolean) => (rules && Object.hasOwn(YES_NO, v) ? (YES_NO[v] ?? v) : v);
/** A proposal's change lines as rows: `model: sonnet -> opus` is Model from sonnet to opus, `effort: high` is Effort to high,
 *  `set model of x to opus` is Model to opus; a line in no such form is kept as it is. */
export function changeRows(diff: string, kind?: string): ChangeRow[] {
  const rules = kind === 'rules';
  if (kind === 'schedule') return scheduleRows(diff);
  return diff
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)
    .map((l) => row(l, rules));
}

/** A value as the screen says it: one kept in thousands (`context_k`) with its k, Context limit 700k -> 250k; an effort in words. */
const thousand = (key: string) => (v: string) =>
  /_k$/i.test(key) && /^\d+(\.\d+)?$/.test(v) ? `${v}k` : /effort/i.test(key) ? effortWord(v) : v;

function row(l: string, rules: boolean): ChangeRow {
  const change = /^(?<what>[a-z_ ]+):\s*(?<from>.+?)\s*->\s*(?<to>.+)$/i.exec(l)?.groups;
  if (change) {
    const k = thousand(change.what ?? '');
    const fallback = /^default (?<to>.+)$/.exec(change.to ?? '')?.groups?.to;
    if (fallback !== undefined)
      return { what: word(change.what ?? ''), from: k(yes(change.from ?? '', rules)), to: k(yes(fallback, rules)), reset: true };
    return { what: word(change.what ?? ''), from: k(yes(change.from ?? '', rules)), to: k(yes(change.to ?? '', rules)) };
  }
  const set = /^set (?<what>[a-z_ ]+?) of \S+ to (?<to>.+)$/i.exec(l)?.groups;
  const setKey = (set?.what ?? '').replace(/ /g, '_');
  if (set) return { what: word(setKey), to: thousand(setKey)(set.to ?? '') };
  const key = /^(?<what>[a-z_]+):\s*(?<to>.+)$/i.exec(l)?.groups;
  if (key && key.what !== 'run' && key.what !== 'cwd')
    return { what: word(key.what ?? ''), to: thousand(key.what ?? '')(yes(key.to ?? '', rules)) };
  return { text: l };
}

/** "about every 7 minutes: Check it" as its When and its Message; a When holds times (09:00) but never a colon and a space. */
const whenAndMessage = (s: string) => {
  const i = s.indexOf(': ');
  return i < 0 ? { when: cap(s), message: '' } : { when: cap(s.slice(0, i)), message: s.slice(i + 2) };
};

/** A schedule's lines as When and Message: a new one ("schedule <when>: <message> for <agent>") and a stopped one by their values, a
 *  changed one ("change <agent>'s schedule <when>: <message>" then "to <when>: <message>") from the old to the new. The message is
 *  kept whole, whatever it says; a line in none of these forms is kept as it is. */
function scheduleRows(diff: string): ChangeRow[] {
  const lines = diff
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean);
  const made =
    /^schedule (?<v>.+) for \S+$/s.exec(lines[0] ?? '')?.groups?.v ?? /^stop \S+'s schedule (?<v>.+)$/s.exec(lines[0] ?? '')?.groups?.v;
  if (made !== undefined && lines.length === 1) return fields(whenAndMessage(made));
  const was = /^change \S+'s schedule (?<v>.+)$/s.exec(lines[0] ?? '')?.groups?.v;
  const now = /^to (?<v>.+)$/s.exec(lines[1] ?? '')?.groups?.v;
  if (was !== undefined && now !== undefined && lines.length === 2) return fields(whenAndMessage(now), whenAndMessage(was));
  return lines.map((text) => ({ text }));
}

function fields(to: { when: string; message: string }, from?: { when: string; message: string }): ChangeRow[] {
  const field = (what: string, a: string | undefined, b: string): ChangeRow =>
    a !== undefined && a !== b ? { what, from: a, to: b } : { what, to: b };
  return [field('When', from?.when, to.when), field('Message', from?.message, to.message)];
}
