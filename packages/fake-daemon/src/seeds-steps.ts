// Seeds for a turn's steps in the chat: an agent mid-turn with each kind of step.
import type { TranscriptItem } from '@handline/client';
import type { FakeDaemon } from '#src/daemon.ts';

const ARCH = 'handline.architect';
const UI = 'handline.ui'; // local-ref-ok: a fake agent
const LANDER = 'handline.lander'; // local-ref-ok: a fake agent

export const STEP_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** The architect's session is on a machine silent for 12 minutes: its chat foot says so. */
  'held-offline': (d) => {
    const s = d.sessions.get(ARCH)!;
    const silent_since = Math.floor(Date.now() / 1000) - 12 * 60;
    s.fx.view = { ...s.fx.view, held_on: { node: 'n2', machine: 'mac-mini', silent_since } };
  },
  /** Tasks given to the architect, one assigned and one handed on, and a turn running 4 minutes on the one it holds (T8705). */
  'start-card': (d) => {
    const iso = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    d.tasks.seed({ id: 1683, from: 'handline', to: ARCH, title: 'Chat plan, second pass', state: 'done' });
    d.chat.seed(ARCH, {
      from: 'handline',
      to: ARCH,
      kind: 'task',
      tasks: [{ id: 1683, title: 'Chat plan, second pass' }],
      body: 'T1683 Chat plan, second pass',
      at: iso(40),
      landing: 'delivered',
    });
    d.chat.seed(ARCH, {
      from: UI,
      to: ARCH,
      kind: 'task',
      tasks: [{ id: 1684, title: 'Web UI design' }],
      body: 'T1684 handed to you: Web UI design',
      at: iso(4),
      landing: 'delivered',
    });
    d.tasks.seed({ id: 1685, from: 'handline', to: ARCH, title: 'Pause tests: wait past the until', state: 'queued' });
    d.chat.seedItem(ARCH, {
      at: iso(20),
      kind: 'task_event',
      task_event: { event: 'unblocked', task: 1685, closed_task: 1683, request: null, evidence: null, who: 'handline.auditor' },
    });
    const AGENT_CALL = 900_003; // a tool call, as the daemon numbers it: its subagent's steps name it as their parent
    const steps: [number, Partial<TranscriptItem>][] = [
      [3.9, { kind: 'tool', tool: 'Read', text: 'go/internal/daemon/pause_test.go' }],
      [3.8, { kind: 'thinking', text: 'The until is compared before it is rounded, so a wake at .999 lands a second early.' }],
      [
        3.5,
        {
          kind: 'reply',
          id: 900_000 /* even: a session's own text, as the daemon numbers it */,
          text: 'The check fires 1 ms before the until; running the two tests under load.',
        },
      ],
      [
        3,
        {
          kind: 'tool',
          tool: 'Bash',
          text: 'go test ./internal/daemon -run TestPause -count=30',
          output:
            '--- FAIL: TestPauseUntil (0.00s)\n    pause_test.go:88: woke at 10:00:00, want 10:00:01\nFAIL\nFAIL\thandline/internal/daemon\t0.41s',
        },
      ],
      [
        2.5,
        {
          kind: 'tool',
          tool: 'Edit',
          text: 'go/internal/daemon/pause.go',
          diff: {
            hunks: [
              { old_start: 41, new_start: 41, lines: [' \tnow := clock.Now()', '-\tif now.Before(until) {', '+\tif !now.After(until) {'] },
            ],
            dropped_lines: 0,
          },
          added: 1,
          removed: 1,
        },
      ],
      [
        2.2,
        {
          kind: 'tool',
          id: AGENT_CALL,
          tool: 'Agent',
          text: 'Check the other callers of until',
          output: 'Only pause.go compares before rounding.',
        },
      ],
      [2.1, { kind: 'tool', tool: 'Grep', text: 'Before\\(until', parent: AGENT_CALL, output: 'go/internal/daemon/pause.go:42' }],
      [2, { kind: 'tool', tool: 'Read', text: 'go/internal/daemon/pause.go', parent: AGENT_CALL }],
      [1.5, { kind: 'tool', tool: 'Bash', text: 'pnpm --dir apps/web dev', description: 'Start the web dev server', running: true }],
      [1.3, { kind: 'tool', tool: 'Read', text: 'go/internal/daemon/pause.go' }],
      [
        1.2,
        {
          kind: 'tool',
          tool: 'Edit',
          text: 'go/internal/daemon/pause_test.go',
          diff: {
            hunks: [{ old_start: 88, new_start: 88, lines: ['-\twant := until', '+\twant := until.Truncate(time.Second)'] }],
            dropped_lines: 0,
          },
          added: 1,
          removed: 1,
        },
      ],
      [
        1,
        {
          kind: 'tool',
          tool: 'Bash',
          text: 'go test ./internal/daemon -run TestPause -count=30',
          description: 'Run the two pause tests 30 times under load',
          running: true,
        },
      ],
    ];
    for (const [min, it] of steps) d.chat.seedItem(ARCH, { at: iso(min), kind: 'tool', ...it });
    d.chat.setWorking(ARCH, { running: true, line: 'Working' });
    const s = d.sessions.get(ARCH)!;
    s.fx.view = { ...s.fx.view, doing: { text: 'Bash Run the two pause tests 30 times under load', at: iso(1) } };
  },
  /** One task in three parts of the architect's chat, and three tasks opened one after another (HANDLINE_FAKE_SEEDS=task-parts). */
  'task-parts': (d) => {
    const iso = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    const say = (min: number, body: string) => d.chat.seed(ARCH, { from: 'human', to: ARCH, body, at: iso(min), landing: 'delivered' });
    const open = (min: number, [id, title]: [number, string], { to, handed = false }: { to: string; handed?: boolean }) => {
      d.tasks.seed({ id, from: ARCH, to, title, state: 'doing' });
      d.chat.seed(ARCH, {
        from: ARCH,
        to,
        kind: 'task',
        tasks: [{ id, title }],
        body: handed ? `T${id} handed to ${to}` : `T${id} opened for ${to}: ${title}`,
        at: iso(min),
        landing: 'delivered',
      });
    };
    const step = (min: number, text: string) => d.chat.seedItem(ARCH, { at: iso(min), kind: 'tool', tool: 'Bash', text });
    const comment = (min: number, task: number, text: string) =>
      d.chat.seedItem(ARCH, {
        at: iso(min),
        kind: 'task_comment',
        text,
        task_comment: { task, comment: min, kind: 'note', who: ARCH, text },
      });
    say(60, 'Split the chat paging work.');
    open(58, [1740, 'Chat: group rows inside one part'], { to: UI });
    step(57, 'git log --oneline -5');
    say(40, 'How is the paging going?');
    step(39, 'hl task show T1740'); // local-ref-ok: a fake step
    step(38.5, 'hl task comment T1740 add "Rows keep their ids"'); // local-ref-ok: a fake step
    step(38.4, 'hl say human "Opened four tasks"'); // local-ref-ok: a fake step
    step(38.3, 'hl say lander "Ready soon"'); // local-ref-ok: a fake step
    comment(38, 1740, 'The rows must not change when an older page lands.');
    open(37, [1741, 'Chat: the scroll keeps one line by its id'], { to: UI });
    open(36, [1742, 'Chat: drop the held skeleton'], { to: UI });
    open(35, [1743, 'Chat: reply words come with the line'], { to: UI });
    say(20, 'Land it when it is green.');
    step(19, 'git fetch'); // local-ref-ok: a fake step
    step(18.5, 'hl task handoff T1740 lander "Green"'); // local-ref-ok: a fake step
    open(18, [1740, 'Chat: group rows inside one part'], { to: LANDER, handed: true });
  },
};
