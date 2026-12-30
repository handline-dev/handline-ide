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
}

function give(d: FakeDaemon, { id, agent, title, request = id, held, waitsOn }: Work): void {
  const own = request === id;
  if (held !== undefined) agent.fx.task = { id, title };
  d.tasks.seed({
    id,
    from: own ? 'human' : agent.fx.name,
    to: agent.fx.name,
    title,
    state: held === undefined ? 'queued' : 'doing',
    request,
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
};
