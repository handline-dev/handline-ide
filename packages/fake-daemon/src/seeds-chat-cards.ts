// Seeds for chat cards a picture needs in a given state: a failed ! command, a refused proposal, a task card joined to another with activity.
import type { CommandRun } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';
import { OWNER as ME } from '#src/names.ts';

type Seed = (d: FakeDaemon) => void;

const ARCH = 'handline.architect'; // local-ref-ok: a fixture agent name
const AUD = 'handline.auditor'; // local-ref-ok: a fixture agent name
const UI = 'handline.ui'; // local-ref-ok: a fixture agent name

export const CARD_SEEDS: Record<string, Seed> = {
  /** A `!` command that ended failed: exit 1 with its output kept on the card. (Typing `!false` or `!exit 2` in a chat fails one live.) */
  'bang-failed': (d) => {
    const at = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    const output = '$ npm test\nFAIL src/board.test.ts\n  ✕ keeps the column order (4 ms)\nTests: 1 failed, 11 passed\nexit 1';
    const request = d.chat.seed(ARCH, { from: ME, to: ARCH, body: '!npm test', at: at(3), landing: 'delivered' });
    const run: CommandRun = {
      block: `${request}:1000`,
      terminal: '%sh91',
      started_at: at(3),
      state: 'failed',
      exit: 1,
      seconds: 6,
      output,
    };
    d.chat.change(d.chat.find(request), { runs: [run] });
  },

  /** A bundle the architect proposed whose apply was refused at step 2 of 3: open again with the daemon's sentence as its error. */
  'proposal-refused': (d) => {
    d.script.proposals.raise({
      id: 971,
      kind: 'bundle',
      agent: '3 changes',
      title: 'bundle 3 changes',
      diff: 'settings harbor: session_mode: shared -> own\nsettings caricat: cpu_limit_pct: 75 -> 50\nretire agent taro',
      changes: [
        { kind: 'settings', agent: 'harbor', diff: 'session_mode: shared -> own' },
        { kind: 'settings', agent: 'caricat', diff: 'cpu_limit_pct: 75 -> 50' },
        { kind: 'retire', agent: 'taro', diff: 'retire agent taro' },
      ],
      requested_by: ARCH,
      reason: 'Harbor runs on its own now, and taro has had no work since its project folded.',
      error:
        'step 2 of 3 (settings caricat) failed: agent.yaml is locked by another process. Nothing was changed: the steps before it were put back.',
    });
  },

  /** Two task cards one right under the other, sharing a border: one of a task the architect opened, then one of a task the auditor handed it, with
   * the architect's changes to it (a card of a later part joins the one above). */
  'task-card-joined': (d) => {
    const at = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    const title = 'Board: a column header that stays on scroll';
    d.tasks.seed({ id: 1741, from: ARCH, to: UI, title: 'Board: keep the column order after a drag', state: 'doing' });
    d.tasks.seed({ id: 1742, from: AUD, to: ARCH, title, state: 'doing' });
    d.chat.seedItem(ARCH, {
      at: at(9),
      kind: 'task_event',
      task_event: {
        event: 'opened',
        task: 1741,
        request: null,
        evidence: null,
        who: ARCH,
        assignee: UI,
        title: 'Board: keep the column order after a drag',
      },
    });
    d.chat.seed(ARCH, { from: AUD, to: ARCH, kind: 'task', tasks: [{ id: 1742, title }], body: title, at: at(6), landing: 'delivered' });
    d.chat.seedItem(ARCH, {
      at: at(4),
      kind: 'task_event',
      task_event: {
        event: 'changed',
        task: 1742,
        request: null,
        evidence: null,
        who: ARCH,
        title,
        change: 'assigned to ui, priority 2 -> 1',
      },
    });
    d.chat.seedItem(ARCH, {
      at: at(2),
      kind: 'task_event',
      task_event: { event: 'changed', task: 1742, request: null, evidence: null, who: ARCH, title, change: 'title changed' },
    });
  },

  /** A message of the founder's taken up with `hl task request`, which draws the task's card, then a `hl task new` that was refused. */
  'task-request-card': (d) => {
    const at = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    const title = 'Requests: mark the rows with something new';
    d.tasks.seed({ id: 1720, from: ME, to: UI, title, state: 'doing' });
    d.chat.seed(ARCH, { from: ME, to: ARCH, body: 'Mark the new rows in Requests.', at: at(6), landing: 'delivered' });
    d.chat.seedItem(ARCH, { kind: 'tool', tool: 'Bash', text: 'hl task request msg_12', at: at(5) });
    d.chat.seedItem(ARCH, {
      at: at(5),
      kind: 'task_event',
      task_event: { event: 'opened', task: 1720, request: null, evidence: null, who: ARCH, assignee: UI, title },
    });
    d.chat.seedItem(ARCH, {
      kind: 'tool',
      tool: 'Bash',
      text: 'hl task new --assign ui -t 1h "Blue dot on new rows"',
      failed: true,
      at: at(3),
    });
  },
};
