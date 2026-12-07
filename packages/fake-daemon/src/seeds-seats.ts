// Seeds for an agent's seats: an agent at rest while its seats work.
import type { FakeDaemon } from '#src/daemon.ts';
import { task } from '#src/seedkit.ts';
import { identOf } from '#src/names.ts';
import { newSession } from '#src/session.ts';

const ME = 'human';
const AUD = 'handline.auditor'; // local-ref-ok, a fake agent's key

export const SEAT_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** Usage on the live board's shape: seats-busy's temps spent on two accounts, a removed agent's use, accounts labelled apart from their
   * keys, and alpha's week reset an hour ago. */
  'usage-real': (d) => {
    SEAT_SEEDS['seats-busy'](d);
    d.knobs.usageReal = true;
    const at = new Date(Date.now() + 167 * 3_600_000).toISOString();
    d.accounts.usageMoved('alpha', { label: 'work', weekly: { used_pct: 0, resets_at: at, source: 'measured' } });
  },
  /** The auditor rests while two of its seats (a5, a6; auditor-2, auditor-3) work on tasks of their own: its row counts them and lists them. */
  'seats-busy': (d) => {
    const ago = (m: number) => new Date(Date.now() - m * 60_000).toISOString();
    const own = d.sessions.get(AUD)!;
    const idle = newSession({ ...own.fx, state: 'idle', wall: undefined, task: null }, ago(30));
    d.sessions.set(AUD, idle);
    const { workspace } = identOf(AUD);
    for (const [seat, name, id, title, kind, step] of [
      ['a5', 'auditor-2', 9470, 'Settings page spacing', 'opus high', 'Edit apps/web/src/settings/Section.tsx'],
      ['a6', 'auditor-3', 9471, 'Dark mode on Usage', 'sonnet medium', 'Bash pnpm --dir apps/web typecheck'],
    ] as const) {
      task(d, id, { id, from: ME, to: seat, title, state: 'doing' });
      const hired = newSession(
        {
          ...own.fx,
          name: seat,
          state: 'running',
          wall: undefined,
          task: { id, title },
          view: {
            hired_from: AUD,
            name,
            workspace,
            kind,
            status: { state: 'running', reason: 'tool', text: step, until: null, since: ago(1), tasks: [] },
          },
        },
        ago(4),
      );
      d.sessions.set(seat, hired);
    }
  },
};
