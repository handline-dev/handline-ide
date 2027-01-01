// A team with shared machines: where each task runs, one task for each thing the Runs on row and the chat's bar say of it.
import type { LoginNeed } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';
import { AGENTS, type AgentFixture } from '#src/fixtures.ts';
import { MASTER_NODE } from '#src/lentnode.ts';
import { OWNER } from '#src/names.ts';
import { task } from '#src/seedkit.ts';
import { newSession } from '#src/session.ts';
import type { Row } from '#src/taskrow.ts';

const MINI = 'n-d-mini';
const STUDIO = 'n-d-studio';
const MACBOOK = 'n-d-macbook';
const AIR = 'n-d-air';

const hoursAgo = (h: number) => new Date(Date.now() - h * 3_600_000).toISOString();

/** A move of the task to the Mac mini, held at a stage, or failed there with the reason. */
type Move = { stage: string; failed?: string };
type Held = NonNullable<Row['held']>;
type Status = NonNullable<NonNullable<AgentFixture['view']>['status']>;
type Work = { id: number; agent: string; title: string; device: string; need?: LoginNeed; move?: Move; held?: Held; status?: Status };

/** An agent of the studio workspace at work on its task, or waiting for a login. */
function works(d: FakeDaemon, { id, agent, title, device, need, move, held, status }: Work): void {
  const started = hoursAgo(0.8);
  const s = newSession(
    {
      ...AGENTS[0],
      name: agent,
      state: need ? 'idle' : 'running',
      wall: undefined,
      task: { id, title },
      session: need ? null : AGENTS[0].session,
      view: { needs_login: need ?? null, ...(status && { status }) },
    },
    started,
  );
  if (need) s.open = false;
  d.sessions.set(agent, s);
  task(d, id, {
    id,
    from: 'human',
    to: agent,
    title,
    state: 'doing',
    device,
    held,
    body: 'Read the repo and list what each folder holds, then propose a first task for each agent.',
    clock: { length_s: 7200, default: false, start: started, end: hoursAgo(-1.2), overdue_since: null, told: 0, left_s: null },
  });
  if (!move) return;
  d.tasks.deviceMoves.begin(id, MINI, { cancellable: true, holder: agent });
  d.tasks.deviceMoves.stage(id, move.stage);
  if (move.failed) d.tasks.deviceMoves.end(id, { state: 'failed', said: move.failed });
}

/** A task sent to an agent at work on another, held as `held` says. */
function queues(d: FakeDaemon, { id, agent, title, held }: { id: number; agent: string; title: string; held: Held }): void {
  task(d, id, { id, from: 'human', to: agent, title, state: 'queued', held });
}

/** The begun task of an agent whose device went offline. */
const offline = (since: string): Held => ({
  on: 'owner',
  text: "Ben's Air is offline",
  cause: { kind: 'device_offline', device: AIR, since },
});

/** An agent stopped at its account's usage limit, and why its task is held. */
function atLimit(): { held: Held; status: Status } {
  const until = hoursAgo(-2);
  const text = "waiting for alpha's 5h window (100%)";
  return {
    held: { on: 'wall', text, cause: { kind: 'usage_wall', account: 'alpha', until } },
    status: { state: 'stopped', reason: 'wall', text, since: hoursAgo(0.1), until, tasks: [] },
  };
}

/** One task for each other typed cause: behind the agent's task, a device at its CPU limit, and accounts over pace. */
function seedQueued(d: FakeDaemon): void {
  queues(d, {
    id: 9631,
    agent: 'studio.lead',
    title: 'Plan the next release',
    held: { on: 'owner', text: 'behind T9621, which studio.lead holds (still open)', cause: { kind: 'behind_task', task: 9621 } }, // local-ref-ok
  });
  queues(d, {
    id: 9632,
    agent: 'studio.docs',
    title: 'Check the links in the docs',
    held: { on: 'full', text: 'Mac mini is at its CPU limit', cause: { kind: 'cpu_limit', device: MINI } },
  });
  queues(d, {
    id: 9633,
    agent: 'studio.search',
    title: 'Rank exact matches first',
    held: { on: 'full', text: 'studio.search is busy · accounts over pace', cause: { kind: 'accounts_over_pace' } },
  });
}

export const RUNS_ON_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** A shared Mac mini and Studio (Studio with no Claude login), the person's own MacBook, and their Air, offline for over an hour with two tasks. */
  'runs-on': (d) => {
    d.spaces.moves.copied.add('studio'); // its folder has no remote: the shared machines already hold it
    d.admin.lend({ id: 'd-mini', name: 'Mac mini', kind: 'mac' });
    d.admin.lend({ id: 'd-studio', name: 'Studio', kind: 'mac' });
    d.admin.lend({ id: 'd-macbook', name: "Ben's MacBook", kind: 'mac' });
    const lastSeen = hoursAgo(1.2);
    d.admin.lend({
      id: 'd-air',
      name: "Ben's Air",
      kind: 'mac',
      connected: false,
      lent: { online: false, last_seen: lastSeen },
    });
    for (const node of [MINI, STUDIO]) d.admin.shares.set({ key: 'share', node }, 'team', OWNER);
    for (const { name, vendor } of d.accounts.list().accounts)
      if (vendor === 'claude') d.accounts.usageMoved(name, { machines: [MASTER_NODE, MINI, MACBOOK, AIR] });
    const need: LoginNeed = { machine: STUDIO, vendor: 'claude', accounts: ['alpha', 'beta'] };
    works(d, { id: 9621, agent: 'studio.lead', title: 'Review the workspace', device: MINI });
    works(d, { id: 9622, agent: 'studio.design', title: 'Group the bell by agent', device: AIR, held: offline(lastSeen) });
    works(d, { id: 9629, agent: 'studio.tests', title: 'Speed up the test run', device: AIR, held: offline(lastSeen) });
    works(d, { id: 9623, agent: 'studio.web', title: 'Badge colours in the sidebar', device: STUDIO, need });
    works(d, { id: 9624, agent: 'studio.review', title: 'Empty state on Requests', device: STUDIO, need });
    works(d, { id: 9625, agent: 'studio.notes', title: 'Release notes for the week', device: STUDIO, need });
    works(d, { id: 9626, agent: 'studio.docs', title: 'Settings page spacing', device: MACBOOK, move: { stage: 'wait' } });
    works(d, {
      id: 9627,
      agent: 'studio.usage',
      title: 'Dark mode on Usage',
      device: MACBOOK,
      move: { stage: 'copying' },
    });
    works(d, {
      id: 9628,
      agent: 'studio.search',
      title: 'Search in long chats',
      device: MACBOOK,
      move: { stage: 'copying', failed: 'Handline restarted during the move' },
    });
    works(d, { id: 9630, agent: 'studio.billing', title: 'Totals on the invoice page', device: MINI, ...atLimit() });
    seedQueued(d);
    works(d, { id: 9634, agent: 'studio.api', title: 'Sort the run list', device: MACBOOK, move: { stage: 'stopping' } });
    works(d, { id: 9635, agent: 'studio.cli', title: 'Shorter help text', device: MACBOOK, move: { stage: 'handoff' } });
    works(d, { id: 9636, agent: 'studio.qa', title: 'Check the sign-in page', device: MINI, move: { stage: 'starting' } });
  },
};
