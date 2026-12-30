// Seeds for an account switch under way: each phase the working line draws, and the offer when no account has room.
import type { FakeDaemon } from '#src/daemon.ts';
import { SCREEN_LOGIN_SEEDS } from '#src/seeds-screen-login.ts';
import { SCREEN_WINDOW_SEEDS } from '#src/seeds-screen-window.ts';

type Seed = (d: FakeDaemon) => void;

const ARCH = 'handline.architect'; // local-ref-ok

const inTwoHours = () => new Date(Date.now() + 2 * 3_600_000).toISOString();

/** Puts the architect, on alpha at its 5-hour limit, in an account switch. */
function switching(
  d: FakeDaemon,
  sw: { phase: 'saving' | 'switching' | 'starting' | 'waiting'; to: string | null; until?: string; waits?: string },
): void {
  const s = d.sessions.get(ARCH)!;
  const since = new Date(Date.now() - 20_000).toISOString();
  s.fx.account = sw.to === 'beta' && sw.phase === 'starting' ? 'beta' : 'alpha';
  s.fx.view = { ...s.fx.view, account_switch: { cause: 'usage', from: 'alpha', since, until: null, ...sw } };
}

/** The architect waiting at alpha's 5-hour limit, as limit_wait tells it: what a switch can take, and what else there is. */
function limited(d: FakeDaemon, can: { accounts?: string[]; other_tools?: string[]; first_reset?: boolean }): void {
  const s = d.sessions.get(ARCH)!;
  const since = new Date(Date.now() - 60_000).toISOString();
  const until = inTwoHours();
  switching(d, { phase: 'waiting', to: null, until });
  s.fx.view = {
    ...s.fx.view,
    status: { state: 'stopped', reason: 'wall', text: "waiting for alpha's 5h window (100%)", since, until, tasks: [] },
    limit_wait: {
      account: 'alpha',
      since,
      until,
      accounts: can.accounts ?? [],
      other_tools: can.other_tools ?? [],
      first_reset: can.first_reset ? { account: 'alpha', until } : null,
    },
  };
}

export const SWITCH_SEEDS: Record<string, Seed> = {
  ...SCREEN_LOGIN_SEEDS,
  ...SCREEN_WINDOW_SEEDS,
  /** The architect's account switch at each phase: what the working line draws from limit to the new session. */
  'switch-saving': (d) => switching(d, { phase: 'saving', to: null, waits: 'background: xcodebuild test' }),
  /** A due compact that has waited 34 minutes for the architect's turn to end. */
  'compact-waiting': (d) => {
    const s = d.sessions.get(ARCH)!;
    s.fx.view = { ...s.fx.view, compact_waiting_since: new Date(Date.now() - 34 * 60_000).toISOString() };
  },
  'switch-switching': (d) => switching(d, { phase: 'switching', to: 'beta' }),
  'switch-starting': (d) => switching(d, { phase: 'starting', to: 'beta' }),
  'switch-waiting': (d) => limited(d, { accounts: ['beta'] }),
  /** The five waits at a limit: an account has room, several have, only another tool has, nothing has, pinned. */
  'limit-room': (d) => limited(d, { accounts: ['beta'] }),
  'limit-rooms': (d) => {
    d.accounts.add({ name: 'delta' }); // gamma is logged out, so no switch takes it
    d.accounts.add({ name: 'omega', vendor: 'codex' });
    limited(d, { accounts: ['beta', 'delta'], other_tools: ['omega'] });
  },
  'limit-other-tool': (d) => {
    d.accounts.add({ name: 'omega', vendor: 'codex' });
    d.accounts.add({ name: 'sigma', vendor: 'codex' });
    limited(d, { other_tools: ['omega', 'sigma'], first_reset: true });
  },
  'limit-nothing': (d) => limited(d, { first_reset: true }),
  'limit-pinned': (d) => limited(d, {}),
  /** The same wait with no account to spare: the card offers beta, and agent.switch_now takes it. */
  'switch-offer': (d) => {
    limited(d, { accounts: ['beta'] });
    const s = d.sessions.get(ARCH)!;
    const since = new Date(Date.now() - 60_000).toISOString();
    s.fx.view = {
      ...s.fx.view,
      needs_you: {
        kind: 'switch_offer',
        since,
        title: 'Every account is at its limit',
        text: 'beta is the closest, and may reach its limit again soon.',
        source: 'daemon',
        account: 'beta',
      },
    };
  },
};
