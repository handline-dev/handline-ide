// A request in each state requests.view's in_progress can name: what the Requests In progress rows are drawn from.
import type { FakeDaemon } from '#src/daemon.ts';
import { AGENTS } from '#src/fixtures.ts';
import { OWNER } from '#src/names.ts';
import { asked } from '#src/seed-asks.ts';
import { newSession, type Session } from '#src/session.ts';

const ago = (min: number) => new Date(Date.now() - min * 60_000).toISOString();

function hire(d: FakeDaemon, name: string): Session {
  const fx = { ...AGENTS[0], name: `handline.${name}`, session: `s-${name}`, state: 'idle', worktree: `/work/${name}`, branch: name };
  const s = newSession(fx, ago(90));
  d.sessions.set(fx.name, s);
  return s;
}

interface Work {
  id: number;
  agent: Session;
  title: string;
  /** The request it serves; its own number for the request's own task. */
  request?: number;
  /** Its agent holds it, since these minutes ago. */
  held?: number;
  waitsOn?: number;
  /** The task it is a sub-task of. */
  parent?: number | null;
}

function give(d: FakeDaemon, { id, agent, title, request = id, held, waitsOn, parent = null }: Work): void {
  const own = request === id;
  if (held !== undefined) agent.fx.task = { id, title };
  d.tasks.seed({
    id,
    from: own ? 'human' : agent.fx.name,
    to: agent.fx.name,
    title,
    state: held === undefined ? 'queued' : 'doing',
    request,
    parent,
    created: ago(120),
    ...(own && { my_request: true, requested_by: OWNER }),
    ...(held !== undefined && { delivered: ago(held) }),
    ...(waitsOn !== undefined && { blockers: [{ task: waitsOn, reason: 'needs it first', at: ago(15) }] }),
  });
}

/** An agent at its account's limit since 40 minutes ago. */
function atLimit(s: Session): void {
  const since = ago(40);
  const until = new Date(Date.now() + 2 * 3_600_000).toISOString();
  s.fx.view = { limit_wait: { account: 'alpha', since, until, accounts: [], other_tools: [], first_reset: null } };
}

/** What the long request's finished sub-tasks did, oldest first: the title, and the release notes of its commits when it has any. */
const FINISHED: [title: string, ...notes: [kind: 'new' | 'faster' | 'improved' | 'fixed', sentence: string][]][] = [
  ['List every way a download can end'],
  ['Write down the states of a download'],
  ['Keep each download in one record', ['fixed', 'A download you cancel no longer comes back after a restart']],
  ['Review the record of a download'],
  ['Read the record in the downloads list', ['faster', 'The downloads list opens at once, however long it is']],
  ['Remove the second list of downloads'],
  ['Compare three ways to resume a file'],
  [
    'Resume a file from where it stopped',
    ['new', 'A download that lost its connection goes on from where it stopped'],
    ['fixed', 'The time left no longer jumps back when a download goes on'],
  ],
  ['Check resuming on a slow connection'],
  ['Agree on the words for each state'],
  ['Show why a download stopped', ['improved', 'A stopped download says why it stopped and what you can do']],
  ['Review the words for each state'],
  ['Measure the time to the first byte'],
  ['Ask two servers at once', ['faster', 'Large files start to download in half the time']],
  ['Test with a server that never answers'],
  ['Give up on a server that is silent', ['fixed', 'A download no longer waits for ever on a server that does not answer']],
  ['Split the download tests by state'],
  ['Move the tests off the real network'],
  ['Check the free space first', ['new', 'You are told before a download starts when the disk has no room for it']],
  ['Review the free space check'],
  ['Name a file that is there already', ['improved', 'A second copy of a file gets a number after its name, not a new date']],
  ['Find what reads the old record'],
  ['Move the old records over'],
  ['Check the moved records on a copy'],
  ['Show the speed of each download', ['new', 'Each download shows its speed while it runs']],
  ['Agree on when a download is stuck'],
  ['Mark a download that is stuck'],
  ['Review the mark of a stuck download'],
  ['Pause all downloads at once', ['new', 'Pause all stops every download, and Resume all goes on with them']],
  ['Check pausing with fifty downloads'],
];

export const IN_PROGRESS_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** The person's requests: running, running beside a stopped task, stopped for each reason, up next for each thing ahead, put off
   * for later and on their turn. The paused one pauses the machine. */
  'requests-in-progress': (d) => {
    const [build, search, limit, away, stalled, paused, free] = ['build', 'search', 'limit', 'away', 'stalled', 'paused', 'free'].map((n) =>
      hire(d, n),
    ) as [Session, Session, Session, Session, Session, Session, Session];
    atLimit(limit);
    away.fx.view = {
      held_on: { node: 'n-away', machine: 'Office Mac', silent_since: Math.floor(Date.now() / 1000) - 3600, unshared: false },
    };
    stalled.state = 'stalled';
    stalled.since = ago(25);
    d.admin.paused = { since: ago(10), until: null, machine: { id: 'm-fake', name: 'mac' } };
    paused.fx.view = {
      status: { state: 'waiting', reason: 'paused', text: 'Paused: new work waits', until: null, since: ago(10), tasks: [9408] },
    };

    give(d, { id: 9401, agent: build, title: 'Add a dark theme', held: 30 });
    give(d, { id: 9402, agent: search, title: 'Make search faster', held: 50 });
    give(d, { id: 9403, agent: limit, title: 'Index old messages', request: 9402 });
    give(d, { id: 9405, agent: limit, title: 'Export the board' });
    give(d, { id: 9406, agent: away, title: 'Record a demo' });
    give(d, { id: 9407, agent: stalled, title: 'Fix the login loop' });
    give(d, { id: 9408, agent: paused, title: 'Tidy the settings' });
    give(d, { id: 9409, agent: build, title: 'Show file sizes' });
    give(d, { id: 9410, agent: free, title: 'Theme the charts', waitsOn: 9401 });
    give(d, { id: 9411, agent: free, title: 'Shorten the welcome text' });
    give(d, { id: 9412, agent: free, title: 'Add keyboard shortcuts' });
    give(d, { id: 9413, agent: free, title: 'Pick the release date' });
    Object.assign(d.tasks.find(9413), asked({ task: 9413, by: free.fx.name, since: ago(20), ask: 'Ship on Monday or Friday?' }));
    const until = new Date(Date.now() + 86_400_000).toISOString();
    d.admin.prefs.call('prefs.set', { changes: { nav: { later: { 'task:9412': { until } } } } }, () => null);
  },

  /** A long request, 30 of its 39 sub-tasks done: 10 of those with release notes (one with two) and the rest with none, two being
   * worked on, one on the person's turn, five queued (two behind others), a draft, and a discarded one that does not count. */
  'request-by-state': (d) => {
    const [lead, build, check, design] = ['downloads', 'transfer', 'checks', 'wording'].map((n) => hire(d, n)) as [
      Session,
      Session,
      Session,
      Session,
    ];
    const request = 9600;
    const under = { request, parent: request };
    give(d, { id: request, agent: lead, title: 'Make downloads something you can rely on' });
    FINISHED.forEach(([title, ...notes], i) => {
      const id = request + 1 + i;
      give(d, { id, agent: [build, check, design][i % 3], title, ...under });
      Object.assign(d.tasks.find(id), {
        state: 'done',
        done: ago((FINISHED.length - i) * 50),
        created: ago((FINISHED.length - i) * 50 + 120),
        evidence: 'Done and checked',
        releaseNotes: notes.map(([kind, sentence]) => ({ kind, sentence })),
      });
    });
    give(d, { id: 9631, agent: build, title: 'Retry a download by itself', held: 25, ...under });
    give(d, { id: 9632, agent: check, title: 'Check a file after it arrives', held: 10, ...under });
    give(d, { id: 9633, agent: design, title: 'Choose where finished downloads go', ...under });
    const ask = 'Keep finished downloads in the list for a week, or until you clear them?';
    Object.assign(d.tasks.find(9633), asked({ task: 9633, by: design.fx.name, since: ago(20), ask }));
    give(d, { id: 9634, agent: build, title: 'Say when a retry gave up', waitsOn: 9631, ...under });
    give(d, { id: 9635, agent: check, title: 'Download a broken file again', waitsOn: 9632, ...under });
    give(d, { id: 9636, agent: build, title: 'Limit how many run at once', ...under });
    give(d, { id: 9637, agent: check, title: 'Try every state on a slow disk', ...under });
    give(d, { id: 9638, agent: design, title: 'Write the help page for downloads', ...under });
    give(d, { id: 9639, agent: lead, title: 'Share a download with another device', ...under });
    d.tasks.find(9639).state = 'draft';
    give(d, { id: 9640, agent: lead, title: 'Keep the old list as a setting', ...under });
    Object.assign(d.tasks.find(9640), { state: 'discarded', hold_reason: 'The new list does all of it', done: ago(200) });
  },
};
