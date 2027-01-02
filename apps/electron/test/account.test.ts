import assert from 'node:assert/strict';
import test from 'node:test';
import type { ShellCluster } from '@handline/app-core/shared';
import { keepHandoff, peekHandoff } from '#src/handoff-codes.ts';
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
    look: async () => ({ ok: true, handoff: { email: 'member@example.com', provider: 'google', team: 'Solar Meadow', role: 'member' } }),
    redeemHandoff: async () => signedIn,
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

const CODE = 'a-one-time-code-of-enough-length';

test('a team link keeps its code in the app: the page gets the team and name only, and a look spends nothing', async () => {
  keepHandoff(TEAM, CODE);
  const seen: string[] = [];
  const { account } = app({
    look: async (code, id) => {
      seen.push(`${code} ${id}`);
      return { ok: true, handoff: { email: 'a@example.com', provider: 'google', team: 'Solar Meadow', role: 'member' } };
    },
  });
  assert.deepEqual(await account.handoffLook(TEAM), {
    ok: true,
    email: 'a@example.com',
    provider: 'google',
    team: 'Solar Meadow',
    role: 'member',
  });
  assert.deepEqual(seen, [`${CODE} ${TEAM}`]);
  assert.equal(peekHandoff(TEAM), CODE);
});

test('a team with no code is no_link, and a code the server refuses is expired and forgotten', async () => {
  const none = app();
  assert.deepEqual(await none.account.handoffLook('00000000-0000-4000-8000-000000000000'), { ok: false, code: 'no_link' });
  keepHandoff(TEAM, CODE);
  const { account } = app({ look: async () => ({ ok: false, code: 'signin_failed' }) });
  assert.deepEqual(await account.handoffLook(TEAM), { ok: false, code: 'expired' });
  assert.equal(peekHandoff(TEAM), null);
  keepHandoff(TEAM, CODE);
  const down = app({ look: async () => ({ ok: false, code: 'unavailable' }) });
  assert.deepEqual(await down.account.handoffLook(TEAM), { ok: false, code: 'unavailable' });
  assert.equal(peekHandoff(TEAM), CODE, 'a network failure keeps the code for another try');
});

test('Join spends the code once, signs in and opens that team; a used code is expired', async () => {
  keepHandoff(TEAM, CODE);
  const calls: string[] = [];
  const { account } = app({
    redeemHandoff: async (code, id) => {
      calls.push(`spend ${code} ${id}`);
      return calls.length === 1 ? signedIn : { ok: false, code: 'signin_failed' };
    },
    open: async (id) => {
      calls.push(`open ${id}`);
      return { ok: true, status: 'ready', id: id ?? TEAM };
    },
  });
  assert.deepEqual(await account.handoffJoin(TEAM), { ok: true, status: 'ready', id: TEAM });
  assert.deepEqual(calls, [`spend ${CODE} ${TEAM}`, `open ${TEAM}`]);
  assert.equal(peekHandoff(TEAM), null);
  assert.deepEqual(await account.handoffJoin(TEAM), { ok: false, code: 'no_link' });
  keepHandoff(TEAM, CODE);
  assert.deepEqual(await account.handoffJoin(TEAM), { ok: false, code: 'expired' });
});

test('a sign-in with an invite ticket goes to the browser with it, even when signed in, and opens the team the answer names', async () => {
  const tickets: (string | undefined)[] = [];
  const opened: (string | undefined)[] = [];
  const { account } = app({
    session: async () => signedIn,
    browser: async (_wait, invite) => {
      tickets.push(invite);
      return { code: 'once', verifier: 'verifier', finish: () => {} };
    },
    redeem: async () => ({ ...signedIn, joined: TEAM }),
    open: async (id) => {
      opened.push(id);
      return { ok: true, status: 'ready', id: id ?? TEAM };
    },
  });
  const result = await account.signIn('a-ticket-value');
  assert.equal(result.ok && result.joined, TEAM);
  assert.deepEqual(tickets, ['a-ticket-value']);
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(opened, [TEAM]);
  assert.deepEqual((await account.signIn()).ok, true); // no ticket: an account already signed in is not sent to the browser again
  assert.equal(tickets.length, 1);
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

test('a sign-out the server has not taken is sent again at launch and after each retry_in_s, until nothing is owed', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const out = { ok: true as const, account: null };
  const answers = [null, { ...out, retry_in_s: 600 }, null, { ...out, retry_in_s: null }];
  let asked = 0;
  const { account } = app({
    session: async () => {
      const answer = answers[asked++];
      if (!answer) throw new Error('hl failed');
      return answer;
    },
  });
  const after = async (ms: number) => {
    t.mock.timers.tick(ms);
    await new Promise((done) => setImmediate(done));
    return asked;
  };
  account.start();
  assert.equal(await after(0), 1);
  assert.equal(await after(60_000), 2);
  assert.equal(await after(599_999), 2);
  assert.equal(await after(1), 3);
  assert.equal(await after(60_000), 4);
  assert.equal(await after(24 * 3_600_000), 4);
});
