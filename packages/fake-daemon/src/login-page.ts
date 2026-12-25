import type { Account, LastAction } from '@handline/contract';
import { nextActionId } from '#src/actioncancel.ts';

/** The one-time code a fake codex login shows. */
export const DEVICE_CODE = 'FAKE-1234';

/** What a started login's reply says of the page to sign in on. */
export function loginPage({ vendor, login_id, remote }: { vendor?: string; login_id: string; remote: boolean }) {
  if (vendor === 'codex') return { url: 'https://auth.example/codex/device', device_code: DEVICE_CODE };
  const url = `https://login.example/authorize?login=${login_id}`;
  // The CLI opens its own page on the daemon's machine only.
  return remote ? { url } : { url, browser_opened: true };
}

/** The account's last login as accounts.list's last_action tells it: running while the login waits, then how it ended. */
export function loginAction(before: LastAction | undefined, state: string, reason?: string): LastAction {
  const at = Math.floor(Date.now() / 1000);
  const running = state === 'waiting' || state === 'code_sent';
  if (running && before?.state === 'running') return before;
  const began = before?.state === 'running' ? before : { id: nextActionId(), started_at: at };
  if (running) return { ...began, kind: 'login', state: 'running', stage: 'waiting', said: '', cancellable: true };
  const ended = { done: 'Logged in.', failed: reason ?? 'The login failed.', cancelled: 'The login was cancelled.' }[state] ?? '';
  return {
    ...began,
    kind: 'login',
    state: state === 'done' ? 'done' : state === 'cancelled' ? 'cancelled' : 'failed',
    stage: 'waiting',
    said: ended,
    cancellable: false,
    ended_at: at,
  };
}

/** A login's move as the account row keeps it: the login itself, and the last action that says how it stands or ended. */
export function loginMove(r: Account, login: NonNullable<Account['login']>): Pick<Account, 'login' | 'last_action'> {
  return { login, last_action: loginAction(r.last_action, login.state, login.reason) };
}
