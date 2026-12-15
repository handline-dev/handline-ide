// Seeds for an agent's seats: an agent at rest while its seats work.
import type { FakeDaemon } from '#src/daemon.ts';
import { task } from '#src/seedkit.ts';
import { identOf } from '#src/names.ts';
import { newSession } from '#src/session.ts';

const ME = 'human';
const AUD = 'handline.auditor'; // local-ref-ok, a fake agent's key

/** The reader's own seat of the auditor cannot start, for the reason given: its chat shows that in the message box's place. */
const seatWait = (wait: 'no_account' | 'machine_off' | 'not_allowed') => (d: FakeDaemon) => {
  const own = d.sessions.get(AUD)!;
  // At rest: a seat that cannot start is not being woken.
  const view = {
    ...own.fx.view,
    seat_wait: wait,
    seat_login: wait === 'no_account' ? { vendor: 'claude', account: null } : null,
    status: undefined,
    background: [],
  };
  d.sessions.set(AUD, newSession({ ...own.fx, state: 'idle', wall: undefined, task: null, view }, new Date().toISOString()));
};

/** Each changes the auditor for everyone, so `all` leaves them out. */
export const SEAT_BY_NAME = ['seat-no-account', 'seat-machine-off', 'seat-not-allowed'];

export const SEAT_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  'seat-no-account': seatWait('no_account'),
  'seat-machine-off': seatWait('machine_off'),
  'seat-not-allowed': seatWait('not_allowed'),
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
