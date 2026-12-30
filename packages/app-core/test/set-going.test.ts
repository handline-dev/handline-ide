import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { AgentView } from '@handline/client';
import { setGoingOf } from '#src/set-going.ts';
import { agentTerminal } from '#src/agent-terminal.ts';

// The terminal fixes are hidden from the screens; their rules are tested as they work when shown.
agentTerminal.on = true;

type A = Parameters<typeof setGoingOf>[0];
const since = '2026-01-01T00:00:00Z';
const need = (kind: string, source = 'daemon') => ({ kind, since, title: 't', text: null, source }) as AgentView['needs_you'];
const waiting = { account: 'alpha', since, until: null, accounts: ['beta'], other_tools: [], first_reset: null };
const go = (over: Partial<A>, act: string, flags: { login?: boolean } = {}) =>
  setGoingOf({ state: 'idle', ...over }, act, { login: false, ...flags });

const off = { state: 'off', reason: 'none', text: '', until: null, since, tasks: [] } as A['status'];
const clock = { state: 'waiting', reason: 'clock', text: '', until: null, since, tasks: [] } as A['status'];

test('a sleeping agent with no session is woken; a parked one, which may hold its session and wakes by its clock, is not', () => {
  assert.equal(go({ state: 'no_terminal' }, 'asleep'), 'wake');
  assert.equal(go({ state: 'closed', status: off }, 'asleep'), 'wake');
  assert.equal(go({ state: 'parked', status: clock }, 'asleep'), null);
});

test('a stopped agent: a failed start tries again, before a login', () => {
  assert.equal(go({ needs_you: need('start_failed') }, 'error', { login: true }), 'retry');
  assert.equal(go({ needs_you: need('no_session') }, 'error'), 'retry');
});

test('a need the daemon raised gets its fix though the daemon draws the agent as waiting for a person', () => {
  assert.equal(go({ state: 'stalled', needs_you: need('start_failed') }, 'you'), 'retry');
  assert.equal(go({ needs_you: need('trust') }, 'you'), 'terminal');
  assert.equal(go({ needs_you: need('dialog', 'hook') }, 'you'), null);
});

test('a stopped agent: its account to log in to, then the terminal for a dialog or a trust screen', () => {
  assert.equal(go({ needs_you: need('trust') }, 'error', { login: true }), 'login');
  assert.equal(go({ needs_you: need('trust') }, 'error'), 'terminal');
  assert.equal(go({ needs_you: need('dialog') }, 'error'), 'terminal');
});

test('a stalled agent the daemon raised nothing for is tried again; a need a hook raised is not the daemon one', () => {
  assert.equal(go({ state: 'stalled' }, 'error'), 'retry');
  const status = { state: 'stopped', reason: 'stalled', text: '', until: null, since, tasks: [] } as A['status'];
  assert.equal(go({ status }, 'error'), 'retry');
  assert.equal(go({ needs_you: need('dialog', 'hook') }, 'error'), null);
});

test('an agent waiting at a limit is switched, never woken, and only to what the daemon offers', () => {
  assert.equal(go({ limit_wait: waiting }, 'held'), 'switch');
  assert.equal(go({ state: 'parked', status: clock, limit_wait: waiting }, 'asleep'), 'switch');
  assert.equal(go({ state: 'no_terminal', limit_wait: { ...waiting, accounts: [], other_tools: ['omega'] } }, 'asleep'), 'switch_tool');
  assert.equal(go({ state: 'no_terminal', limit_wait: { ...waiting, accounts: [] } }, 'asleep'), null);
  assert.equal(go({}, 'held'), null);
});

test('an agent at work or starting is offered nothing; one at rest or waiting for an answer, nothing unless the daemon raised a need', () => {
  for (const act of ['working', 'waking'])
    assert.equal(go({ state: 'stalled', needs_you: need('start_failed'), limit_wait: waiting }, act, { login: true }), null);
  for (const act of ['resting', 'you']) assert.equal(go({ state: 'stalled', status: off }, act), null);
});

test('a chat-only agent is never sent to a terminal: a trust screen offers no way', () => {
  assert.equal(go({ needs_you: need('trust') }, 'held'), 'terminal');
  assert.equal(go({ needs_you: need('trust'), chat_only: true }, 'held'), null);
});
