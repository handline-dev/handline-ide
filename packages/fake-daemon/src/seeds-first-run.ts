// The Mac a person first opens the app on, as named starts, and the first day after Start: pieces (ai-*, folders-*, setup-*, clone-*) on
// top of `fresh`, by name only. The Mac's own grants stay out: they are the app shell's, not the daemon's.
import type { FakeDaemon } from '#src/daemon.ts';
import { AGENTS } from '#src/fixtures.ts';
import { OWNER } from '#src/names.ts';
import { newSession } from '#src/session.ts';
import { rest, work } from '#src/seeds-demo.ts';
import { SELF_NODE } from '#src/usage.ts';

type Seed = (d: FakeDaemon) => void;

const login = ({ vendor, source, adoptable }: { vendor: string; source: string; adoptable: boolean }) => ({
  vendor,
  source,
  installed: true,
  logged_in: true,
  adoptable,
});

/** Which AI tools this Mac has installed, and which of them has a login the daemon finds at home. */
function tools(d: FakeDaemon, { installed, found }: { installed: string[]; found: ReturnType<typeof login>[] }) {
  for (const v of d.admin.vendors) v.installed = installed.includes(v.vendor);
  d.accounts.found = found;
  d.setup.tools = found.map((f) => f.vendor);
}

/** One logged-in account of the vendor: the person has connected that tool. */
function connected(d: FakeDaemon, vendor: string) {
  d.accounts.reset();
  d.accounts.add({ name: vendor, vendor, email: `me@${vendor}.example`, machines: [SELF_NODE] });
}

const claude = () => login({ vendor: 'claude', source: '~/.claude', adoptable: false });
const codex = () => login({ vendor: 'codex', source: '~/.codex', adoptable: true });

/** A fresh install: no agent, workspace or project yet, the first start's walk from its first screen. */
export function freshInstall(d: FakeDaemon) {
  d.sessions.clear();
  d.inbox.clear();
  d.admin.worktrees.repos = [];
}

const PIECES: Record<string, Seed> = {
  /** Claude Code installed and logged in on this Mac, as an account Handline holds. */
  'ai-claude': (d) => {
    tools(d, { installed: ['claude'], found: [claude()] });
    connected(d, 'claude');
  },
  /** Only Codex installed and logged in, as an account Handline holds; the setup card lists only what Codex keeps. */
  'ai-codex': (d) => {
    tools(d, { installed: ['codex'], found: [codex()] });
    connected(d, 'codex');
  },
  /** Both tools logged in at home but no account in Handline yet: Get started offers to connect the found logins. */
  'ai-found': (d) => {
    tools(d, { installed: ['claude', 'codex'], found: [claude(), codex()] });
    d.accounts.reset();
  },
  /** No AI tool on this Mac: nothing installed, nothing found, no account. */
  'ai-none': (d) => {
    tools(d, { installed: [], found: [] });
    d.accounts.reset();
  },
  /** No folder the person worked in lately and no project: the folder step starts at Choose a folder or Copy from GitHub. */
  'folders-none': (d) => void (d.admin.worktrees.recent = []),
  /** No Claude Code or Codex setup to bring: the Bring your setup step has nothing to list. */
  'setup-none': (d) => void (d.setup.tools = []),
  /** Copy from GitHub is refused: the address is wrong or the repository is private. */
  'clone-fails': (d) =>
    d.knobs.refuse({
      method: 'folder.clone',
      gate: 'state',
      reason: 'repository not found: check the address, or sign in to GitHub if it is private',
    }),
  'edit-refused': (d) => d.knobs.refuse({ method: 'task.comment.edit', gate: 'state', reason: 'the task is closed to edits' }),
  /** Copy from GitHub never ends: the copying state stays to be seen. */
  'clone-running': (d) => void d.knobs.hold('folder.clone'),
};

/** `fresh`, and the first-load tasks and proposals gone too: they name agents a new install does not have. */
export function empty(d: FakeDaemon) {
  freshInstall(d);
  d.tasks.clear();
  d.script.proposals.proposals.length = 0;
}

/** A fresh Mac with the pieces named, in order. */
const start =
  (...pieces: string[]): Seed =>
  (d) => {
    empty(d);
    for (const piece of pieces) PIECES[piece](d);
  };

const LEAD = 'myapp';
const BUILDER = 'myapp.builder';
const ASK_SETTING = 'Got it. I can lower my effort so I answer faster. Confirm it on the card.';
const TASK_PLAN = "On it. I'll hand the change to the builder and tell you when it is ready.";
const TASK_READY = 'The footer link is added and the page checks pass. Ready for your review.';
/** The lead opens the task as an agent, not as a person. */
const BY_AGENT = true;
const TASK_TITLE = 'Add a link to the pricing page in the footer';

/** The first day after Start: a lead and a builder, quiet. The lead answers the founder's first message with a settings card (its
 *  effort, which approving applies), and the second with a task for the builder that works, finishes and comes back as a result. */
function firstDay(d: FakeDaemon) {
  empty(d);
  const base = AGENTS.find((a) => a.name.endsWith('.auditor'))!;
  for (const [name, role] of [
    [LEAD, 'lead'],
    [BUILDER, 'builder'],
  ]) {
    d.sessions.set(name, newSession({ ...base, name, role, state: 'idle', wall: false, task: null, view: {} }, d.iso()));
    d.structure(name);
  }
  const lead = d.session(LEAD);
  const builder = d.session(BUILDER);
  const asked = () => {
    d.chat.say(LEAD, OWNER, ASK_SETTING);
    d.script.proposals.raise({
      id: 9701,
      kind: 'settings',
      agent: LEAD,
      requested_by: LEAD,
      title: `settings ${LEAD}`,
      diff: 'effort: high -> low',
      asked: { sets: { effort: 'low' } },
      reason: 'You asked for quicker answers.',
    });
  };
  const tasked = () => {
    d.chat.say(LEAD, OWNER, TASK_PLAN);
    const id = d.tasks.create({ owner: BUILDER, title: TASK_TITLE }, LEAD, BY_AGENT);
    d.tasks.start(id);
    work(d, builder, { line: `Edit ${TASK_TITLE}`, task: { id, title: TASK_TITLE } });
    builder.queue.push(
      () => undefined,
      () => undefined,
      () => {
        d.tasks.done({ task: id, evidence: 'Done.' });
        rest(d, builder);
        d.chat.say(LEAD, OWNER, TASK_READY);
        rest(d, lead);
      },
    );
  };
  const replies = [asked, tasked];
  d.chat.answers.set(LEAD, () => replies.shift()?.());
}

export const FIRST_RUN_SEEDS: Record<string, Seed> = {
  ...PIECES,
  /** A light user's Mac: no AI tool, no recent folder, nothing to bring. Add `no-git` and a clone piece for the other branches. */
  'start-light': start('ai-none', 'folders-none', 'setup-none'),
  /** A hard user's Mac: Claude Code logged in, recent folders and a setup to bring. */
  'start-claude': start('ai-claude'),
  /** A hard user's Mac with only Codex. */
  'start-codex': start('ai-codex'),
  /** The team after Start: its first message gets a settings card, its second a task done and a result. */
  'first-day': firstDay,
};

/** Every name here comes only when asked for. */
export const FIRST_RUN_BY_NAME = Object.keys(FIRST_RUN_SEEDS);
