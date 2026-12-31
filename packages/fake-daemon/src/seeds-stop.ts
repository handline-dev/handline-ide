// Seeds for the bar over an agent's message box: a stop that ended, and a move that did not happen.
import type { FakeDaemon } from '#src/daemon.ts';
import { AGENTS } from '#src/fixtures.ts';
import { task } from '#src/seedkit.ts';
import { newSession, type Session } from '#src/session.ts';

const ARCH = 'handline.architect'; // local-ref-ok

const minutesAgo = (min: number) => new Date(Date.now() - min * 60_000).toISOString();

/** An agent the daemon has stopped trying to run, with a task waiting on it. */
function stopped(d: FakeDaemon, name: string, work: { id: number; stop: NonNullable<Session['stop']> }) {
  const { id, stop } = work;
  const s = newSession({ ...AGENTS[0], name, task: null, session: null }, d.iso());
  s.open = false;
  s.state = 'stalled';
  s.stop = stop;
  d.sessions.set(name, s);
  task(d, id, { id, from: 'human', to: name, title: `Work for ${name}`, state: 'queued' });
}

const KINDS = ['stuck', 'start', 'wake', 'handoff'] as const;

export const STOP_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** One agent that stopped answering, with a task waiting. */
  'stopped-agent': (d) => stopped(d, 'studio.steady', { id: 9801, stop: { kind: 'stuck', since: minutesAgo(25) } }),
  /** Seven agents the daemon has stopped trying to run, of every kind of stop. */
  'stopped-agents': (d) => {
    for (let i = 0; i < 7; i++)
      stopped(d, `studio.stopped${i + 1}`, { id: 9811 + i, stop: { kind: KINDS[i % KINDS.length], since: minutesAgo(10 + i * 7) } });
  },
  /** A stopped agent whose Restart is refused: its machine is offline. */
  'stopped-agent-refused': (d) =>
    stopped(d, 'studio.steady', { id: 9801, stop: { kind: 'start', since: minutesAgo(25), refuse: 'Mac mini is offline' } }),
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
