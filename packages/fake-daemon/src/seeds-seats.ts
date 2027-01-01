// Seeds for an agent's seats: an agent at rest while its seats work.
import type { FakeDaemon } from '#src/daemon.ts';
import { task } from '#src/seedkit.ts';
import { OWNER, identOf } from '#src/names.ts';
import { newSession } from '#src/session.ts';

const ME = OWNER;
const AUD = 'handline.auditor'; // local-ref-ok, a fake agent's key
const MOVED = 'handline.ui'; // local-ref-ok
const LEAD = 'handline.lead'; // local-ref-ok

/** The reader's own seat of the auditor cannot start, for the reason given: its chat shows that in the message box's place. */
const seatWait = (wait: 'no_account' | 'machine_off' | 'not_allowed') => (d: FakeDaemon) => {
  const own = d.sessions.get(AUD)!;
  // At rest: a seat that cannot start is not being woken.
  const view = {
    ...own.fx.view,
    seat_wait: wait,
    needs_login: wait === 'no_account' ? { machine: d.spaces.machineOf(AUD), vendor: 'claude', accounts: [] } : null,
    status: undefined,
    background: [],
  };
  d.sessions.set(AUD, newSession({ ...own.fx, state: 'idle', wall: undefined, task: null, view }, new Date().toISOString()));
};

/** One agent has moved to Codex and one helper of the auditor runs on it, with its account logged in: both tools show (menus, marks, accounts). */
const bothTools = (d: FakeDaemon) => {
  SEAT_SEEDS['seats-busy'](d);
  const at = (h: number) => new Date(Date.now() + h * 3_600_000).toISOString();
  d.accounts.add({
    name: 'sigma',
    vendor: 'codex',
    email: 'sigma@example.com',
    plan: 'Plus',
    five_hour: { used_pct: 2, resets_at: at(9.3), source: 'measured' },
    windows: [{ window: '1d', minutes: 1440, pct: 2, effective: 2, source: 'measured', reset: null }],
  });
  for (const v of d.admin.vendors) v.installed = true;
  const seat = d.sessions.get('a6')!;
  seat.fx = { ...seat.fx, model: 'gpt-5.6-sol', view: { ...seat.fx.view, kind: 'codex gpt-5.6-sol medium' } };
  seat.settings = { ...seat.settings, model: 'gpt-5.6-sol', vendor: 'codex' };
  const moved = d.sessions.get(MOVED)!;
  moved.fx = { ...moved.fx, model: 'gpt-6-luna', account: 'sigma' };
  moved.settings = { ...moved.settings, model: 'gpt-6-luna', vendor: 'codex' };
  d.chat.seedItem(MOVED, {
    at: new Date(Date.now() - 60_000).toISOString(),
    kind: 'tool_moved',
    tool_moved: { from: 'Claude Code', to: 'Codex', by: ME },
  });
};

/** Each changes the auditor, or the accounts, for everyone, so `all` leaves them out. */
export const SEAT_BY_NAME = ['both-tools', 'usage-tools', 'seat-no-account', 'seat-machine-off', 'seat-not-allowed', 'stopped-helper'];

export const SEAT_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** The auditor's prompt cache has lapsed (cache_expired): a send into its chat draws the cache-expired line above the message at once. */
  'cache-expired': (d) => {
    const s = d.sessions.get(AUD)!;
    s.fx.view = { ...s.fx.view, cache_expired: true };
    d.chat.seedItem(AUD, { kind: 'reply', text: 'The release notes are checked.', at: new Date(Date.now() - 40 * 60_000).toISOString() });
  },
  'both-tools': bothTools,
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
  /** Usage with both tools: the Claude pair alpha and beta, omega a Codex Pro 100 with only a week, last read at its turn two hours ago, and
   * rho a Codex account never read. */
  'usage-tools': (d) => {
    d.accounts.listedOnly = true;
    const at = new Date(Date.now() + 96 * 3_600_000).toISOString();
    const weekly = { used_pct: 22, resets_at: at, source: 'measured' };
    d.accounts.add({ name: 'omega', vendor: 'codex', plan: 'Pro 100', age_s: 2 * 3600, weekly });
    d.accounts.add({ name: 'rho', vendor: 'codex' });
  },
  /** The auditor rests while two of its seats (a5, a6; auditor-2, auditor-3) work on tasks of their own: its row counts them and lists them. */
  'seats-busy': (d) => {
    const ago = (m: number) => new Date(Date.now() - m * 60_000).toISOString();
    const own = d.sessions.get(AUD)!;
    const idle = newSession({ ...own.fx, state: 'idle', wall: undefined, task: null }, ago(30));
    d.sessions.set(AUD, idle);
    const { workspace } = identOf(AUD);
    for (const [seat, name, id, title, model, effort, step] of [
      ['a5', 'auditor-2', 9470, 'Settings page spacing', 'opus', 'high', 'Edit apps/web/src/settings/Section.tsx'],
      ['a6', 'auditor-3', 9471, 'Dark mode on Usage', 'sonnet', 'medium', 'Bash pnpm --dir apps/web typecheck'],
    ] as const) {
      task(d, id, { id, from: ME, to: seat, title, state: 'doing' });
      const hired = newSession(
        {
          ...own.fx,
          name: seat,
          state: 'running',
          model,
          effort,
          wall: undefined,
          task: { id, title },
          view: {
            hired_from: AUD,
            name,
            workspace,
            kind: `${model} ${effort}`,
            status: { state: 'running', reason: 'tool', text: step, until: null, since: ago(1), tasks: [] },
          },
        },
        ago(4),
      );
      d.sessions.set(seat, hired);
    }
  },
  /** auditor-2 (a5, a seats-busy temp; Town: the auditor's office, at the spare table) has done two tasks before the one it holds: its
   *  chat holds three task starts with its work between them. */
  'temp-history': (d) => {
    if (!d.sessions.has('a5')) SEAT_SEEDS['seats-busy'](d);
    const ago = (m: number) => new Date(Date.now() - m * 60_000).toISOString();
    const start = (id: number, title: string, at: number) => {
      if (id !== 9470) task(d, id, { id, from: LEAD, to: 'a5', title, state: 'done' });
      d.chat.seed('a5', {
        from: LEAD,
        to: 'a5',
        kind: 'task',
        tasks: [{ id, title }],
        body: `T${id} ${title}`,
        at: ago(at),
        landing: 'delivered',
      });
    };
    start(9466, 'Badge colours in the sidebar', 2 * 1440);
    d.chat.seedItem('a5', { kind: 'tool', tool: 'Read', text: 'src/sidebar/Badge.tsx', at: ago(2 * 1440 - 2) });
    d.chat.seed('a5', {
      from: 'a5',
      to: LEAD,
      body: 'The badge used the accent colour; it now takes the muted one. Handed to lander.',
      at: ago(2 * 1440 - 9),
      landing: 'delivered',
    });
    start(9468, 'Empty state on Requests', 1440);
    d.chat.seedItem('a5', { kind: 'tool', tool: 'Edit', text: 'src/requests/Empty.tsx', at: ago(1440 - 4) });
    d.chat.seed('a5', {
      from: 'a5',
      to: LEAD,
      body: 'Requests shows one line and no card when nothing waits. Handed to lander.',
      at: ago(1440 - 12),
      landing: 'delivered',
    });
    start(9470, 'Settings page spacing', 5);
    d.chat.seedItem('a5', { kind: 'tool', tool: 'Edit', text: 'src/settings/Section.tsx', at: ago(1) });
  },
  /** auditor-2 (a5) stopped answering, and had once before: its chat holds that record, and the daemon's stop stands now. */
  'stopped-helper': (d) => {
    SEAT_SEEDS['seats-busy'](d);
    const ago = (m: number) => new Date(Date.now() - m * 60_000).toISOString();
    d.chat.seedItem('a5', { kind: 'tool', tool: 'Edit', text: 'src/settings/Section.tsx', at: ago(70) });
    d.chat.seedItem('a5', {
      at: ago(40),
      kind: 'stopped',
      stopped: {
        kind: 'stuck',
        title: 'Stopped answering',
        since: ago(72),
        ended_at: ago(40),
        detail: 'no output for 20 minutes',
      },
    });
    const s = d.sessions.get('a5')!;
    // A long title: the row's words stay whole beside it.
    d.tasks.find(9470).title =
      'Settings page spacing: even out the gaps between sections, rows and their controls on every tab, in light and dark';
    const since = ago(25);
    const text = 'No output for 20 minutes';
    s.state = 'stalled';
    s.open = false;
    s.stop = { kind: 'stuck', since };
    s.fx.view = {
      ...s.fx.view,
      status: { state: 'blocked', reason: 'stalled', text: `Stopped answering: ${text}`, until: null, since, tasks: [] },
      needs_you: { kind: 'stuck', since, title: 'Stopped answering', text, source: 'daemon', detail: 'no output for 20 minutes' },
    };
  },
};
