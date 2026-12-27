import assert from 'node:assert/strict';
import test from 'node:test';
import type { ShellCluster } from '@handline/app-core/shared';
import { AppAccount, type AccountSession, type AccountTeam } from '#src/account.ts';
import { beginBrowserSignIn, browserSignIn, BrowserSignInCancelled } from '#src/browser-signin.ts';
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
      await early.account.cancelSignIn();
      throw new Error('session check failed');
    },
    browser: async () => assert.fail('the browser should stay closed'),
  });
  assert.deepEqual(await early.account.signIn(), { ok: false, code: 'cancelled' });
});

test('account cancel closes the browser wait and allows sign-in again', async () => {
  let opened!: () => void;
  const browserOpened = new Promise<void>((resolve) => (opened = resolve));
  let attempts = 0;
  const { account } = app({
    browser: (wait) =>
      ++attempts === 1
        ? browserSignIn({ server: 'https://example.com', device: 'Desk', wait, open: opened })
        : Promise.resolve({ code: 'retry', verifier: 'verifier', finish: () => {} }),
    redeem: async (code) => {
      assert.equal(code, 'retry');
      return signedIn;
    },
  });
  const signingIn = account.signIn();
  await browserOpened;
  assert.deepEqual(await account.cancelSignIn(), { ok: true });
  assert.deepEqual(await signingIn, { ok: false, code: 'cancelled' });
  assert.deepEqual(await account.signIn(), signedIn);

  const other = beginBrowserSignIn();
  try {
    await account.cancelSignIn();
    assert.equal(other.signal.aborted, false);
  } finally {
    other.done();
  }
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

test('an approval stays open across repeated opens, cancels on Back, and adopts only after approval', async () => {
  const teams = [{ id: TEAM, owner: false, person: 'p2' }];
  const adopted: string[] = [];
  let attempts = 0;
  let approve!: (result: AccountTeam) => void;
  const { account, file } = app({
    session: async () => ({ ok: true, account: { email: 'member@example.com', clusters: teams } }),
    begin: ({ id, owner, show, signal }) => {
      assert.equal(id, TEAM);
      assert.equal(owner, false);
      attempts++;
      show({ code: String(attempts).padStart(6, '0'), expiresAt: '2026-01-01T00:00:00Z', approvers: [{ name: 'Desk', kind: 'mac' }] });
      return new Promise((resolve) => {
        approve = resolve;
        signal.addEventListener('abort', () => resolve({ ok: false, code: 'cancelled' }), { once: true });
      });
    },
    adopt: async (id) => adopted.push(id),
  });
  const first = await account.open(TEAM);
  assert.equal(first.ok && first.status === 'approval' && first.code, '000001');
  assert.deepEqual(await account.open(TEAM), first);
  assert.deepEqual(file.read().pendingAccountTeams, []);
  const firstWait = account.waitForApproval();
  assert.deepEqual(await account.cancelApproval(), { ok: true });
  assert.deepEqual(await firstWait, { ok: false, code: 'cancelled' });
  assert.deepEqual(adopted, []);

  const second = await account.open(TEAM);
  assert.equal(second.ok && second.status === 'approval' && second.code, '000002');
  const secondWait = account.waitForApproval();
  approve({ ok: true, status: 'ready', id: TEAM });
  assert.deepEqual(await secondWait, { ok: true, status: 'ready', id: TEAM });
  assert.deepEqual(adopted, [TEAM]);
});

test('Back cancels a queued approval before account lookup completes', async () => {
  let returnSession!: (session: AccountSession) => void;
  const session = new Promise<AccountSession>((resolve) => (returnSession = resolve));
  let asked = false;
  const { account } = app({
    session: () => session,
    begin: async () => {
      asked = true;
      return { ok: false, code: 'approval_required' };
    },
  });
  const opening = account.open(TEAM);
  await Promise.resolve();
  await account.cancelApproval();
  returnSession(signedIn);
  assert.deepEqual(await opening, { ok: false, code: 'cancelled' });
  assert.equal(asked, false);
});

test('Back cannot undo an approval whose join was already kept', async () => {
  let approved!: (value: AccountTeam) => void;
  let finishAdopting!: () => void;
  const joining = new Promise<AccountTeam>((resolve) => (approved = resolve));
  const adoption = new Promise<void>((resolve) => (finishAdopting = resolve));
  let adopted!: () => void;
  const startedAdopting = new Promise<void>((resolve) => (adopted = resolve));
  const { account } = app({
    session: async () => signedIn,
    begin: ({ show }) => {
      show({ code: '004200', expiresAt: '2026-01-01T00:00:00Z', approvers: [{ name: 'Desk', kind: 'mac' }] });
      return joining;
    },
    adopt: () => {
      adopted();
      return adoption;
    },
  });
  await account.open(TEAM);
  const ready = { ok: true, status: 'ready', id: TEAM } as const;
  approved(ready);
  await startedAdopting;
  const cancelled = account.cancelApproval();
  finishAdopting();
  await cancelled;
  assert.deepEqual(await account.waitForApproval(), ready);
});

test('opening with no team named prefers a team the account was invited to, else its own', async () => {
  const opened: string[] = [];
  const withTeams = (clusters: { id: string; owner: boolean; person: string }[]) =>
    app({
      session: async () => ({ ok: true, account: { email: 'member@example.com', clusters } }),
      open: async (id = '') => {
        opened.push(id);
        return { ok: true, status: 'ready', id };
      },
    }).account;
  await withTeams([
    { id: 'own', owner: true, person: 'p1' },
    { id: TEAM, owner: false, person: 'p2' },
  ]).open(undefined);
  await withTeams([
    { id: 'own', owner: true, person: 'p1' },
    { id: 'second', owner: true, person: 'p1' },
  ]).open(undefined);
  assert.deepEqual(opened, [TEAM, 'own']);
  assert.deepEqual(await withTeams([]).open(undefined), { ok: false, code: 'no_team' });
});
