// A team with shared machines: where each task runs, one task for each thing the Runs on row and the chat's bar say of it.
import type { LoginNeed } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';
import { AGENTS } from '#src/fixtures.ts';
import { MASTER_NODE } from '#src/lentnode.ts';
import { OWNER } from '#src/names.ts';
import { task } from '#src/seedkit.ts';
import { newSession } from '#src/session.ts';

const MINI = 'n-d-mini';
const STUDIO = 'n-d-studio';
const MACBOOK = 'n-d-macbook';
const AIR = 'n-d-air';

const hoursAgo = (h: number) => new Date(Date.now() - h * 3_600_000).toISOString();

/** A move of the task to the Mac mini, held at a stage, or failed there with the reason. */
type Move = { stage: string; failed?: string };
type Work = { id: number; agent: string; title: string; device: string; need?: LoginNeed; move?: Move };

/** An agent of the studio workspace at work on its task, or waiting for a login. */
function works(d: FakeDaemon, { id, agent, title, device, need, move }: Work): void {
  const started = hoursAgo(0.8);
  const s = newSession(
    {
      ...AGENTS[0],
      name: agent,
      state: need ? 'idle' : 'running',
      wall: undefined,
      task: { id, title },
      session: need ? null : AGENTS[0].session,
      view: { needs_login: need ?? null },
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
    body: 'Read the repo and list what each folder holds, then propose a first task for each agent.',
    clock: { length_s: 7200, default: false, start: started, end: hoursAgo(-1.2), overdue_since: null, told: 0, left_s: null },
  });
  if (!move) return;
  d.tasks.deviceMoves.begin(id, MINI);
  d.tasks.deviceMoves.stage(id, move.stage);
  if (move.failed) d.tasks.deviceMoves.end(id, { state: 'failed', said: move.failed });
}

export const RUNS_ON_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** A shared Mac mini and Studio (Studio with no Claude login), the person's own MacBook, and their Air, offline for over an hour with two tasks. */
  'runs-on': (d) => {
    d.spaces.moves.copied.add('studio'); // its folder has no remote: the shared machines already hold it
    d.admin.lend({ id: 'd-mini', name: 'Mac mini', kind: 'mac' });
    d.admin.lend({ id: 'd-studio', name: 'Studio', kind: 'mac' });
    d.admin.lend({ id: 'd-macbook', name: "Ben's MacBook", kind: 'mac' });
    d.admin.lend({
      id: 'd-air',
      name: "Ben's Air",
      kind: 'mac',
      connected: false,
      lent: { online: false, last_seen: hoursAgo(1.2) },
    });
    for (const node of [MINI, STUDIO]) d.admin.shares.set({ key: 'share', node }, 'team', OWNER);
    for (const { name, vendor } of d.accounts.list().accounts)
      if (vendor === 'claude') d.accounts.usageMoved(name, { machines: [MASTER_NODE, MINI, MACBOOK, AIR] });
    const need: LoginNeed = { machine: STUDIO, vendor: 'claude', accounts: ['alpha', 'beta'] };
    works(d, { id: 9601, agent: 'studio.lead', title: 'Review the workspace', device: MINI });
    works(d, { id: 9602, agent: 'studio.design', title: 'Group the bell by agent', device: AIR });
    works(d, { id: 9609, agent: 'studio.tests', title: 'Speed up the test run', device: AIR });
    works(d, { id: 9603, agent: 'studio.web', title: 'Badge colours in the sidebar', device: STUDIO, need });
    works(d, { id: 9604, agent: 'studio.review', title: 'Empty state on Requests', device: STUDIO, need });
    works(d, { id: 9605, agent: 'studio.notes', title: 'Release notes for the week', device: STUDIO, need });
    works(d, { id: 9606, agent: 'studio.docs', title: 'Settings page spacing', device: MACBOOK, move: { stage: 'draining' } });
    works(d, {
      id: 9607,
      agent: 'studio.usage',
      title: 'Dark mode on Usage',
      device: MACBOOK,
      move: { stage: 'reading' },
    });
    works(d, {
      id: 9608,
      agent: 'studio.search',
      title: 'Search in long chats',
      device: MACBOOK,
      move: { stage: 'reading', failed: 'Handline restarted during task move.' },
    });
  },
};
