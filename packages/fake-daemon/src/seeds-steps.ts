// Seeds for a turn's steps in the chat: an agent mid-turn with each kind of step.
import type { TranscriptItem } from '@handline/client';
import type { FakeDaemon } from '#src/daemon.ts';

const ARCH = 'handline.architect';

export const STEP_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** The architect's session is on a machine silent for 12 minutes: its chat foot offers to start it elsewhere. */
  'held-offline': (d) => {
    const s = d.sessions.get(ARCH)!;
    const silent_since = Math.floor(Date.now() / 1000) - 12 * 60;
    s.fx.view = { ...s.fx.view, held_on: { node: 'n2', machine: 'mac-mini', silent_since, restart_here: true } };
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
      from: 'handline.ui',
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
      [1.5, { kind: 'tool', tool: 'Bash', text: 'pnpm --dir apps/web dev', running: true }],
      [1, { kind: 'tool', tool: 'Bash', text: 'go test ./internal/daemon -run TestPause -count=30', running: true }],
    ];
    for (const [min, it] of steps) d.chat.seedItem(ARCH, { at: iso(min), kind: 'tool', ...it });
    d.chat.setWorking(ARCH, true, 'Working');
    const s = d.sessions.get(ARCH)!;
    s.fx.view = { ...s.fx.view, doing: { text: 'Bash Run the two pause tests 30 times under load', at: iso(1) } };
  },
  /** A turn like a landing one: thinking and three commands, what it says, then three more with the last still running. */
  'many-steps': (d) => {
    const iso = (s: number) => new Date(Date.now() + (60 - s) * 10).toISOString();
    const steps: [number, Partial<TranscriptItem>][] = [
      [50, { kind: 'thinking', text: 'Main moved; rebase before raising the push again.' }],
      [
        48,
        {
          kind: 'tool',
          tool: 'Bash',
          text: 'git fetch -q && git merge-base --is-ancestor origin/main aa3c08fa && echo ANCESTOR',
          output: 'ANCESTOR',
        },
      ],
      [44, { kind: 'tool', tool: 'Bash', text: 'hl propose run "git push origin aa3c08fa:main"', output: 'proposal 5f853499 raised' }],
      [40, { kind: 'tool', tool: 'Bash', text: 'hl task comment T10067 add "Rebased again to aa3c08fa"', output: 'comment added' }],
      [
        38,
        {
          kind: 'reply',
          id: 900_010,
          text: 'I rebased the branch again onto main; `tools/check.sh` passed and the push waits for your approval.',
        },
      ],
      [30, { kind: 'tool', tool: 'Read', text: 'apps/web/src/chat/StepRows.tsx' }],
      [20, { kind: 'tool', tool: 'Bash', text: 'git fetch -q origin && git rebase origin/main', output: 'Successfully rebased' }],
      [10, { kind: 'tool', tool: 'Bash', text: 'tools/check.sh > /tmp/check.log 2>&1; tail -1 /tmp/check.log', running: true }],
    ];
    // After the other seeds, so the transcript's last page holds the whole turn.
    setTimeout(() => {
      steps.forEach(([sec, it], n) => d.chat.seedItem(ARCH, { at: iso(sec), kind: 'tool', id: 900_021 + 2 * n, ...it }));
      d.chat.seed(ARCH, { from: ARCH, to: 'human', body: 'Rebased again; the push waits for your approval.', at: iso(36), landing: 'delivered' });
    });
  },
};
