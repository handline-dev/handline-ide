import { expect, test } from 'vitest';
import type { Account } from '@handline/client';
import { loggedInOn, loggingInOn, loginNeedText, taskDeviceOf } from '#src/index.ts';

const account = (over: Partial<Account>) =>
  ({ name: 'alpha', machines: [], login_state: 'ok', login: null, ...over }) as unknown as Account;
const here = { id: 'self', self: true };
const mini = { id: 'mini', self: false };

test("logged in: the daemon's own device by its login state, another by the machines it names", () => {
  expect(loggedInOn(account({}), here)).toBe(true);
  expect(loggedInOn(account({ login_state: 'needs_login' }), here)).toBe(false);
  expect(loggedInOn(account({}), mini)).toBe(false);
  expect(loggedInOn(account({ machines: ['mini'], login_state: 'needs_login' }), mini)).toBe(true);
});

test("a running login is its machine's, the daemon's own when it names none", () => {
  const login = { login_id: 'l1', state: 'waiting' } as Account['login'];
  expect([loggingInOn(account({ login }), here), loggingInOn(account({ login }), mini)]).toEqual([true, false]);
  const there = account({ login: { ...login!, machine: 'mini' } });
  expect([loggingInOn(there, here), loggingInOn(there, mini)]).toEqual([false, true]);
});

test('a missing tool is to be installed; otherwise an account or its login is missing', () => {
  const need = { machine: 'mini', vendor: 'claude', accounts: [] as string[] };
  expect(loginNeedText({ ...need, tool_missing: true }, 'Mini')).toEqual({
    missing: 'Install Claude Code on Mini',
    needs: 'Install Claude Code',
  });
  expect(loginNeedText(need, 'Mini').missing).toBe('Mini needs a Claude account');
  expect(loginNeedText({ ...need, accounts: ['alpha'] }, 'Mini').needs).toBe('Needs a Claude login');
});

test("a task's device: none without a task, unknown until read, kept when a reread fails", () => {
  const read = { data: { device: 'mini' }, isError: false };
  expect(taskDeviceOf(undefined, read)).toBe(null);
  expect(taskDeviceOf(1, { isError: false })).toBe(undefined);
  expect(taskDeviceOf(1, { isError: true })).toBe(null);
  expect(taskDeviceOf(1, { data: {}, isError: false })).toBe(null);
  expect(taskDeviceOf(1, { ...read, isError: true })).toBe('mini');
});
