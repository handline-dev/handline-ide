import assert from 'node:assert/strict';
import test from 'node:test';
import type { ShellCluster } from '@handline/app-core/shared';
import { AppAccount, type AccountSession, type AccountTeam } from '#src/account.ts';
import { browserSignInCancel, BrowserSignInCancelled } from '#src/browser-signin.ts';
import type { Settings } from '#src/mode.ts';

const TEAM = '54d1776b-335d-426a-a9f5-55aecc0b1ed6';
const signedIn: AccountSession = { ok: true, account: { email: 'member@example.com', clusters: [] } };

function app(deps: Partial<ConstructorParameters<typeof AppAccount>[0]> = {}) {
  let settings: Settings = { openAtLogin: true };
  const file = { read: () => settings, write: (next: Settings) => (settings = next) };
  const defaults: ConstructorParameters<typeof AppAccount>[0] = {
    file,
    session: async () => ({ ok: true, account: null }),
    browser: async () => ({ code: 'once', verifier: 'verifier', finish: () => {} }),
    redeem: async () => signedIn,
    open: async () => ({ ok: true, status: 'ready', id: TEAM }),
    signOut: async () => ({ ok: true }),
    listed: () => [],
    adopt: async () => {},
  };
  return { account: new AppAccount({ ...defaults, ...deps }), file, defaults };
}

test('one browser serves a repeated sign-in and receives the result of the redeem', async () => {
  let opens = 0;
  const finished: boolean[] = [];
  const { account } = app({
    browser: async () => {
      opens++;
      return { code: 'once', verifier: 'verifier', finish: (ok) => finished.push(ok) };
    },
    redeem: async (code, verifier) => {
      assert.deepEqual([code, verifier], ['once', 'verifier']);
      return signedIn;
    },
  });
  const original = account.signIn();
  assert.equal(account.signIn(), original);
  assert.deepEqual(await original, signedIn);
  assert.deepEqual(finished, [true]);
  assert.equal(opens, 1);
  const cancelled = app({ browser: async () => Promise.reject(new BrowserSignInCancelled()) });
  assert.deepEqual(await cancelled.account.signIn(), { ok: false, code: 'cancelled' });

  const early = app({
    session: async () => {
      browserSignInCancel();
      throw new Error('session check failed');
    },
    browser: async () => assert.fail('the browser should stay closed'),
  });
  assert.deepEqual(await early.account.signIn(), { ok: false, code: 'cancelled' });
});

test('an offline join is kept, retries the same team and adopts the engine once', async () => {
  let attempts = 0;
  const adopted: string[] = [];
  const first = app({
    open: async (id) => {
      assert.equal(id, TEAM);
      attempts++;
      return { ok: true, status: 'offline', id };
    },
  });
  const opening = first.account.open(TEAM);
  assert.equal(first.account.open(TEAM), opening);
  assert.deepEqual(await opening, { ok: true, status: 'offline', id: TEAM });
  assert.deepEqual(first.file.read().pendingAccountTeams, [TEAM]);
  assert.equal(attempts, 1);

  const reopened = new AppAccount({
    ...first.defaults,
    open: async (id): Promise<AccountTeam> => ({ ok: true, status: 'ready', id: id! }),
    adopt: async (id) => {
      adopted.push(id);
    },
    listed: () => adopted.map((id): ShellCluster => ({ id, name: 'Blue', token: '', daemon: '', master: false, reachable: true })),
  });
  assert.deepEqual(await reopened.open(TEAM), { ok: true, status: 'ready', id: TEAM });
  assert.deepEqual(first.file.read().pendingAccountTeams, []);
  assert.deepEqual(await reopened.open(TEAM), { ok: true, status: 'already_joined', id: TEAM });
  assert.deepEqual(adopted, [TEAM]);
});
