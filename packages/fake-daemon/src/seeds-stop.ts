// Seeds for the bar over an agent's message box: a stop that ended, and a move that did not happen.
import type { FakeDaemon } from '#src/daemon.ts';

const ARCH = 'handline.architect'; // local-ref-ok

const minutesAgo = (min: number) => new Date(Date.now() - min * 60_000).toISOString();

export const STOP_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** A stop that asked for a person and ended: its record stays in the chat with when it began and ended. */
  'stop-ended': (d) =>
    void d.chat.seedItem(ARCH, {
      at: minutesAgo(3),
      kind: 'stopped',
      stopped: {
        kind: 'stuck',
        title: 'Stopped answering',
        since: minutesAgo(12),
        ended_at: minutesAgo(3),
        detail: 'no output for 20 minutes',
      },
    }),
  /** A move that could not run, on the agent's view as well as its chat. */
  'move-failed': (d) => {
    const failed = { to: 'gamma', reason: 'gamma is at its usage limit', at: minutesAgo(10) };
    d.chat.seedItem(ARCH, { at: failed.at, kind: 'move_failed', move_failed: { to: failed.to, reason: failed.reason } });
    const s = d.sessions.get(ARCH)!;
    s.fx.view = { ...s.fx.view, move_failed: failed };
  },
};
