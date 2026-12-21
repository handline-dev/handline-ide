import { expect, test } from 'vitest';
import { loggedIn, nextLogin, notLoggedIn, rowsOf, settled } from '#src/workspace/moveLogins.ts';

const need = (vendor: string, accounts: string[], agent_count = 1) => ({ login_need: { machine: 'mini', vendor, accounts }, agent_count });
const ANY = need('claude', ['alpha', 'beta'], 3);
const PINNED = need('claude', ['beta']);
const NONE = need('codex', []);

test("rows start ticked on the daemon's first account and run in order, unticked ones left out", () => {
  const rows = rowsOf([ANY, NONE]);
  expect(rows.map((r) => [r.account, r.agents, r.on])).toEqual([
    ['alpha', 3, true],
    [undefined, 1, true],
  ]);
  expect(nextLogin(rows)).toBe(0);
  expect(nextLogin([{ ...rows[0], on: false }, rows[1]])).toBe(1);
  expect(nextLogin(rows.map((r) => ({ ...r, on: false })))).toBe(-1);
});

test('one login does every row its account would do for, and no other', () => {
  const rows = rowsOf([ANY, PINNED, NONE]);
  expect(loggedIn(rows, 0, 'beta').map((r) => !!r.done)).toEqual([true, true, false]);
  expect(loggedIn(rows, 0, 'alpha').map((r) => !!r.done)).toEqual([true, false, false]);
});

test('a need the daemon no longer names is done once an account of it is logged in there, and only then', () => {
  const rows = rowsOf([ANY, PINNED, NONE]);
  expect(settled(rows, [], []).map((r) => !!r.done)).toEqual([false, false, false]);
  const there = [{ name: 'alpha', vendor: 'claude' }];
  expect(settled(rows, [PINNED, NONE], there).map((r) => !!r.done)).toEqual([true, false, false]);
  expect(settled(rows, [ANY, PINNED], [{ name: 'sigma', vendor: 'codex' }]).map((r) => !!r.done)).toEqual([false, false, true]);
});

test('a need whose accounts changed keeps its row and tick, with a pick that still does; a new need is a new row', () => {
  const rows = rowsOf([ANY]).map((r) => ({ ...r, account: 'beta', on: false }));
  expect(settled(rows, [need('claude', ['beta', 'gamma'], 2)], [])[0]).toMatchObject({ account: 'beta', agents: 2, on: false });
  expect(settled(rows, [need('claude', ['alpha'])], [])[0]).toMatchObject({ account: 'alpha', on: false });
  expect(settled(rows, [ANY, NONE], []).map((r) => [r.vendor, r.on])).toEqual([
    ['claude', false],
    ['codex', true],
  ]);
});

test('an account added but never logged in is the one the next try logs in', () => {
  expect(settled(rowsOf([NONE]), [need('codex', ['sigma'])], [])[0]).toMatchObject({ accounts: ['sigma'], account: 'sigma' });
});

test('a failed login keeps the account it added, for the next try; a cancelled one keeps nothing', () => {
  const rows = rowsOf([NONE]);
  expect(notLoggedIn(rows, 0, { account: 'sigma', failed: 'expired' })[0]).toMatchObject({
    accounts: ['sigma'],
    account: 'sigma',
    failed: 'expired',
  });
  expect(notLoggedIn(rows, 0, { account: 'sigma' })[0]).toMatchObject({ accounts: [], account: undefined });
});
