import { QueryClient, QueryObserver } from '@tanstack/react-query';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Event as WireEvent } from '@handline/client';
import { EVENT_REQUIRED } from '#src/generated/reads.ts';
import { applyEvent, createBridge, keyOf, qk, resume, resync, writes, type Ctx } from '#src/index.ts';

const D = 'd1';
let qc: QueryClient;
let c: Ctx;
beforeEach(() => {
  qc = new QueryClient();
  c = { qc, d: D, me: 'me', author: 'me', now: 't' };
});

// A test names the fields it cares about; the rest of what the contract requires of the event is filled with null.
const ev = (type: string, data: object, over: Partial<WireEvent> = {}): WireEvent => {
  const filled = { ...Object.fromEntries((EVENT_REQUIRED[type] ?? []).map((f) => [f, null])), ...data };
  return {
    cursor: 1,
    topic: 'agents',
    type,
    at: 't',
    actor: null,
    agent: null,
    title: null,
    target: null,
    data: filled,
    ...over,
  };
};
const apply = (type: string, data: object, over: Partial<WireEvent> = {}) => applyEvent(c, ev(type, data, over));
const agent = (name: string, state = 'idle') => ({
  key: name,
  name,
  state,
  role: '',
  model: null,
  effort: null,
  account: null,
  task: null,
});
const stale = (key: readonly unknown[]) => qc.getQueryState(key)?.isInvalidated === true;

it('a live Mac approval change rereads the pending asks to join and to share', () => {
  const keys = [keyOf(D, 'device.asks'), keyOf(D, 'device.share_asks')];
  for (const key of keys) qc.setQueryData(key, { asks: [] });
  apply('device.ask_changed', {}, { topic: 'device_asks', cursor: 0 });
  expect(keys.map(stale)).toEqual([true, true]);
});

describe('agents', () => {
  beforeEach(() => {
    qc.setQueryData(qk.agents(D), { agents: [agent('a'), agent('b')] });
    qc.setQueryData(qk.agent(D, 'a'), { ...agent('a'), session_open: false });
  });
  it('agent.changed replaces the row in the list and patches the detail when it is cached', () => {
    apply('agent.changed', agent('a', 'working'));
    expect(qc.getQueryData<{ agents: { name: string; state: string }[] }>(qk.agents(D))!.agents.map((x) => x.state)).toEqual([
      'working',
      'idle',
    ]);
    expect(qc.getQueryData<{ state: string; session_open: boolean }>(qk.agent(D, 'a'))).toMatchObject({
      state: 'working',
      session_open: false,
    });
  });
  it('agent.changed clears from the cached detail what the row leaves out, and keeps what only the detail holds', () => {
    const own = { session_open: true, terminal: 'w1', settings: { model: 'm' }, input_holders: [{ kind: 'daemon' }], cursor: 5 };
    qc.setQueryData(qk.agent(D, 'a'), { ...agent('a'), team: 3, hired_for: 7, ...own });
    const changed = ev('agent.changed', agent('a', 'working'), { cursor: 6 });
    applyEvent(c, changed);
    expect(qc.getQueryData(qk.agent(D, 'a'))).toEqual({ ...changed.data, ...own });
  });
  it('agent.detail puts what the detail adds in the cached detail, which is not read again', () => {
    apply('agent.changed', agent('a', 'working'));
    apply('agent.detail', { key: 'a', terminal: 'w1', session_open: true, prompt: { id: 'p1' } });
    expect(stale(qk.agent(D, 'a'))).toBe(false);
    expect(qc.getQueryData(qk.agent(D, 'a'))).toMatchObject({ state: 'working', terminal: 'w1', session_open: true, prompt: { id: 'p1' } });
    qc.setQueryData(qk.agent(D, 'a'), { ...agent('a'), session_unprompted: true });
    apply('agent.detail', { key: 'a', session_open: true });
    expect(qc.getQueryData(qk.agent(D, 'a'))).not.toHaveProperty('session_unprompted');
    apply('agent.detail', { key: 'b', terminal: 'w2' });
    expect(qc.getQueryData(qk.agent(D, 'b'))).toBeUndefined();
  });
  it('agent.changed reads an open detail again only from a daemon whose hello lacks patches, which sends no agent.detail', async () => {
    for (const patches of [true, false]) {
      qc.setQueryData(qk.agent(D, 'a'), agent('a'));
      const bridge = createBridge(qc, D, { me: () => 'me', patches: () => patches });
      const working = agent('a', 'working');
      bridge.push(ev('agent.changed', working));
      await Promise.resolve();
      expect(stale(qk.agent(D, 'a'))).toBe(!patches);
    }
  });
  it('agent.changed adds an agent the list did not have, and leaves an uncached detail uncached', () => {
    apply('agent.changed', agent('c'));
    expect(qc.getQueryData<{ agents: unknown[] }>(qk.agents(D))!.agents).toHaveLength(3);
    expect(qc.getQueryData(qk.agent(D, 'c'))).toBeUndefined();
  });
  it('an event without a field the contract requires reads everything again instead of editing', () => {
    applyEvent(c, { ...ev('agent.changed', agent('a', 'working')), data: { key: 'a', name: 'a' } });
    expect(qc.getQueryData<{ agents: { state: string }[] }>(qk.agents(D))!.agents.map((x) => x.state)).toEqual(['idle', 'idle']);
    expect(stale(qk.agents(D))).toBe(true);
  });
  it('agent.removed leaves the list and drops the detail', () => {
    apply('agent.removed', { key: 'a' }, { agent: 'a' });
    expect(qc.getQueryData<{ agents: { key: string }[] }>(qk.agents(D))!.agents.map((x) => x.key)).toEqual(['b']);
    expect(qc.getQueryData(qk.agent(D, 'a'))).toBeUndefined();
  });
  it('access.changed reads the always-allowed rules again', () => {
    qc.setQueryData(keyOf(D, 'access.list', { agent: 'a' }), { rules: [] });
    apply('access.changed', { agent: 'a', rules: [{ rule: 'Bash(npm test)', at: 't' }] });
    expect(stale(keyOf(D, 'access.list', { agent: 'a' }))).toBe(true);
  });
  it('screen.always_changed reads the always-allowed apps again', () => {
    qc.setQueryData(keyOf(D, 'screen.always', {}), { apps: [] });
    apply('screen.always_changed', {});
    expect(stale(keyOf(D, 'screen.always', {}))).toBe(true);
  });
});

describe('sandbox always list', () => {
  it('sandbox.always_changed reads the always-allowed sandbox entries again', () => {
    qc.setQueryData(keyOf(D, 'sandbox.always', { workspace: 'w1' }), { entries: [] });
    apply('sandbox.always_changed', {});
    expect(stale(keyOf(D, 'sandbox.always', { workspace: 'w1' }))).toBe(true);
  });
});

describe('tasks and inbox', () => {
  const task = (id: number, state = 'queued') => ({ id, title: `t${id}`, state });
  const ids = (key: readonly unknown[]) => qc.getQueryData<{ items: { id: number }[] }>(key as never)!.items.map((t) => t.id);
  it("task.changed keeps the spend a list's row was read with, which the event leaves null", () => {
    qc.setQueryData(qk.tasks(D), { items: [{ id: 7, title: 'was', state: 'doing', spent_usd: 3.2 }], more: false });
    apply('task.changed', { id: 7, title: 'now', state: 'doing', spent_usd: null }, { topic: 'tasks' });
    expect(qc.getQueryData(qk.tasks(D))).toMatchObject({ items: [{ title: 'now', spent_usd: 3.2 }] });
  });
  it('task.changed patches the cached task and each list by its own filter, reading no list again', () => {
    qc.setQueryData(qk.task(D, 7), { ...task(7), body: 'b' });
    const open = qk.tasks(D);
    const all = [...qk.tasks(D), { all: true }];
    const doing = [...qk.tasks(D), { state: 'doing' }];
    qc.setQueryData(open, { items: [task(9), task(7)], more: false });
    qc.setQueryData(all, { items: [task(9), task(7), task(3, 'done')], more: false });
    qc.setQueryData(doing, { items: [], more: false });
    apply('task.changed', task(7, 'doing'), { topic: 'tasks' });
    expect(qc.getQueryData(qk.task(D, 7))).toMatchObject({ state: 'doing', body: 'b' });
    expect(ids(doing)).toEqual([7]);
    expect(qc.getQueryData<{ items: { state: string }[] }>(open)!.items[1].state).toBe('doing');
    apply('task.changed', task(7, 'done'), { topic: 'tasks' });
    expect(ids(open)).toEqual([9]); // closed: out of the open list
    expect(ids(doing)).toEqual([]);
    expect(ids(all)).toEqual([9, 7, 3]);
    apply('task.changed', task(12), { topic: 'tasks' });
    expect(ids(open)).toEqual([12, 9]);
    for (const k of [open, all, doing]) expect(stale(k)).toBe(false);
  });
  it('a list read by number keeps its task when it closes, and takes in no other', () => {
    const some = [...qk.tasks(D), { ids: [7] }];
    qc.setQueryData(some, { items: [task(7)], more: false });
    apply('task.changed', task(7, 'done'), { topic: 'tasks' });
    expect(qc.getQueryData<{ items: { state: string }[] }>(some)!.items.map((t) => t.state)).toEqual(['done']);
    apply('task.changed', task(12), { topic: 'tasks' });
    expect(ids(some)).toEqual([7]);
  });
  it("task.changed reads that task's detail again, for a body the row does not carry, and only that task's", () => {
    qc.setQueryData(qk.task(D, 7), { ...task(7), body: 'old' });
    qc.setQueryData(qk.task(D, 8), { ...task(8), body: 'b' });
    apply('task.changed', task(7), { topic: 'tasks' });
    expect(stale(qk.task(D, 7))).toBe(true);
    expect(stale(qk.task(D, 8))).toBe(false);
  });
  it("a proposal asked on a task reads that task's detail again, and only that task's", () => {
    qc.setQueryData(qk.task(D, 7), task(7));
    qc.setQueryData(qk.task(D, 8), task(8));
    apply('proposal.settled', { proposal: { id: 'a', kind: 'run', task: 7 } }, { topic: 'proposals' });
    expect(stale(qk.task(D, 7))).toBe(true);
    expect(stale(qk.task(D, 8))).toBe(false);
  });
  it("task.changed reads that task's history again, and only that task's", () => {
    qc.setQueryData(qk.taskHistory(D, 7), { task: 7, rows: [] });
    qc.setQueryData(qk.taskHistory(D, 8), { task: 8, rows: [] });
    apply('task.changed', task(7, 'doing'), { topic: 'tasks' });
    expect(stale(qk.taskHistory(D, 7))).toBe(true);
    expect(stale(qk.taskHistory(D, 8))).toBe(false);
  });
  it('task.changed reads again who a comment on that task reaches, and only that task', () => {
    const mine = keyOf(D, 'task.comment.recipients', { task: 7, text: '' });
    const other = keyOf(D, 'task.comment.recipients', { task: 8, text: '' });
    for (const k of [mine, other]) qc.setQueryData(k, { recipients: [] });
    apply('task.changed', task(7, 'doing'), { topic: 'tasks' });
    expect([mine, other].map(stale)).toEqual([true, false]);
  });
  it("task.changed reads that task's code again, all of it and each commit read, and only that task's", () => {
    const all = keyOf(D, 'task.changes', { task: 7 });
    const one = keyOf(D, 'task.changes', { task: 7, commit: 'abc1' });
    const other = keyOf(D, 'task.changes', { task: 8 });
    for (const k of [all, one, other]) qc.setQueryData(k, { task: 0, commits: [], files: [], diff: '' });
    apply('task.changed', task(7, 'doing'), { topic: 'tasks' });
    expect([all, one, other].map(stale)).toEqual([true, true, false]);
  });
  it("a task or comment write reads the task's history again once it settles", () => {
    const touched = (method: string, p: object) => writes[method].touches!(D, p as never).map((k) => JSON.stringify(k));
    const history = JSON.stringify(qk.taskHistory(D, 7));
    for (const [method, p] of [
      ['task.edit', { task: 7, title: 'x' }],
      ['task.done', { task: 7 }],
      ['task.queue', { tasks: [7] }],
      ['task.comment.add', { task: 7, text: 'x' }],
      ['task.comment.edit', { task: 7, comment: 1, text: 'x' }],
      ['task.comment.delete', { task: 7, comment: 1 }],
    ] as const)
      expect(touched(method, p), method).toContain(history);
  });
  it('task.changed leaves a full page alone for a task that belongs on the next one, and reads a list it cannot judge', () => {
    const page = [...qk.tasks(D), { limit: 2 }];
    const under = [...qk.tasks(D), { under: 4 }];
    qc.setQueryData(page, { items: [task(9), task(7)], more: true });
    qc.setQueryData(under, { items: [task(5)], more: false });
    apply('task.changed', task(2), { topic: 'tasks' });
    expect(ids(page)).toEqual([9, 7]);
    expect(stale(under)).toBe(true);
  });
  const item = (id: number) => ({ id, kind: 'result', title: `i${id}`, read: false });
  it('inbox.added puts the item first in the unfiltered list and reads a filtered list again', () => {
    qc.setQueryData(qk.inbox(D), { items: [item(1)], more: false });
    qc.setQueryData(qk.inbox(D, { unread: true }), { items: [], more: false });
    apply('inbox.added', item(2), { topic: 'inbox' });
    expect(qc.getQueryData<{ items: { id: number }[] }>(qk.inbox(D))!.items.map((i) => i.id)).toEqual([2, 1]);
    expect(stale(qk.inbox(D, { unread: true }))).toBe(true);
    expect(stale(qk.inbox(D))).toBe(false);
  });
  it('an inbox event leaves the agent list and Requests alone: agent.changed and for_you bring what they show', () => {
    qc.setQueryData(qk.agents(D), { agents: [] });
    qc.setQueryData(qk.resource(D, 'requests.view'), { turn: [] });
    apply('inbox.changed', item(1), { topic: 'inbox' });
    expect(stale(qk.agents(D))).toBe(false);
    expect(stale(qk.resource(D, 'requests.view'))).toBe(false);
  });
  it('task.changed leaves Requests to for_you, and a chat that names the task takes its row and its title in place', () => {
    qc.setQueryData(qk.resource(D, 'requests.view'), { turn: [] });
    const chat = (id: number) => ({
      pages: [
        { messages: [{ id: 1, tasks: [{ id, title: 'old' }] }], items: [], tasks: [{ id, title: 'old', state: 'queued' }], more: false },
      ],
      pageParams: [undefined],
    });
    qc.setQueryData(qk.chatPage(D, 'a'), chat(7));
    qc.setQueryData(qk.chatPage(D, 'b'), chat(8));
    apply('task.changed', { ...task(7, 'doing'), title: 'new' }, { topic: 'tasks' });
    expect(stale(qk.resource(D, 'requests.view'))).toBe(false);
    const page = (agent: string) =>
      qc.getQueryData<{ pages: { messages: { tasks: { title: string }[] }[]; tasks: { state: string; title: string }[] }[] }>(
        qk.chatPage(D, agent),
      )!.pages[0];
    expect([page('a').tasks[0].state, page('a').tasks[0].title, page('a').messages[0].tasks[0].title]).toEqual(['doing', 'new', 'new']);
    expect([page('b').tasks[0].state, page('b').messages[0].tasks[0].title]).toEqual(['queued', 'old']);
    expect(stale(qk.chatPage(D, 'a'))).toBe(false);
  });
  it('inbox.changed replaces the item in place', () => {
    qc.setQueryData(qk.inbox(D), { items: [item(1), item(2)], more: false });
    apply('inbox.changed', { ...item(1), read: true }, { topic: 'inbox' });
    expect(qc.getQueryData<{ items: { id: number; read: boolean }[] }>(qk.inbox(D))!.items.map((i) => [i.id, i.read])).toEqual([
      [1, true],
      [2, false],
    ]);
  });
});

describe('accounts, status, operations, devices, prompts', () => {
  it('account.changed replaces the account', () => {
    qc.setQueryData(qk.accounts(D), { accounts: [{ name: 'x', label: 'old' }] });
    apply('account.changed', { name: 'x', label: 'new' }, { topic: 'accounts' });
    expect(qc.getQueryData<{ accounts: object[] }>(qk.accounts(D))!.accounts).toMatchObject([{ name: 'x', label: 'new' }]);
  });
  it('account.changed reads the accounts again when the login moved, so the email the login recorded shows', () => {
    qc.setQueryData(qk.accounts(D), { accounts: [{ name: 'x', login_state: 'needs_login', email: null }] });
    apply('account.changed', { name: 'x', login_state: 'needs_login', label: 'l' }, { topic: 'accounts' });
    expect(stale(qk.accounts(D))).toBe(false);
    apply('account.changed', { name: 'x', login_state: 'ok' }, { topic: 'accounts' });
    expect(stale(qk.accounts(D))).toBe(true);
  });
  it('status.changed sets the status', () => {
    apply('status.changed', { alive: true }, { topic: 'status' });
    expect(qc.getQueryData(qk.status(D))).toMatchObject({ alive: true });
  });
  it('operation.progress sets that operation', () => {
    apply('operation.progress', { id: 'op1', state: 'running' }, { topic: 'operations' });
    expect(qc.getQueryData(qk.operation(D, 'op1'))).toMatchObject({ id: 'op1', state: 'running' });
  });
  it("a prompt opening reads that agent's prompts again, and not its detail, which agent.detail brings; one closing reads every agent's prompts", () => {
    qc.setQueryData(qk.prompts(D, 'a'), { prompts: [] });
    qc.setQueryData(qk.prompts(D, 'b'), { prompts: [] });
    qc.setQueryData(qk.agent(D, 'a'), agent('a'));
    apply('for_you.opened', { item: { kind: 'prompt', id: 'p1', agent: 'a' }, count: 1 }, { topic: 'for_you', agent: 'founder' });
    expect(stale(qk.prompts(D, 'a'))).toBe(true);
    expect(stale(qk.agent(D, 'a'))).toBe(false);
    expect(stale(qk.prompts(D, 'b'))).toBe(false);
    apply('for_you.closed', { kind: 'prompt', id: 'p1', count: 0 }, { topic: 'for_you', agent: 'founder' });
    expect(stale(qk.prompts(D, 'b'))).toBe(true);
  });
  it("a prompt opening reads that agent's detail again from a daemon that sends no agent.detail", () => {
    qc.setQueryData(qk.agent(D, 'a'), agent('a'));
    const opened = ev('for_you.opened', { item: { kind: 'prompt', id: 'p1', agent: 'a' }, count: 1 }, { topic: 'for_you' });
    applyEvent({ ...c, rereads: true }, opened);
    expect(stale(qk.agent(D, 'a'))).toBe(true);
  });
  it('a for_you event without requests reads Requests again only from a daemon that does not carry them', () => {
    const view = keyOf(D, 'requests.view', { decided_limit: 10 });
    for (const rereads of [false, true]) {
      for (const type of ['for_you.opened', 'for_you.closed', 'for_you.changed']) {
        qc.setQueryData(view, { turn: [], cursor: 0 });
        applyEvent({ ...c, rereads }, ev(type, { item: { kind: 'task', id: '7', agent: 'a' }, count: 1 }, { topic: 'for_you' }));
        expect(stale(view)).toBe(rereads);
      }
    }
  });
  it('a for_you item that is not a prompt leaves the prompts alone', () => {
    qc.setQueryData(qk.prompts(D, 'a'), { prompts: [] });
    apply('for_you.opened', { item: { kind: 'task', id: '7', agent: 'a' }, count: 1 }, { topic: 'for_you' });
    expect(stale(qk.prompts(D, 'a'))).toBe(false);
  });
  it('people changing reads the sign-in again, which has no event of its own', () => {
    const signin = keyOf(D, 'signin.status');
    qc.setQueryData(signin, { state: 'refused' });
    apply('people.changed', {}, { topic: 'people' });
    expect(stale(signin)).toBe(true);
  });
  it('a pairing or a revoke reads the device list again', () => {
    qc.setQueryData(['d', D, 'devices'], { devices: [] });
    apply('device.paired', {}, { topic: 'devices' });
    expect(stale(['d', D, 'devices'])).toBe(true);
  });
  it('a machine changing reads the machines again, and the paired devices, whose connecting has no event', () => {
    const cli = keyOf(D, 'device.cli_update', { device: 'node', vendor: 'claude' });
    qc.setQueryData(cli, { action: null, command: '', output: '' });
    qc.setQueryData(['d', D, 'devices'], { devices: [] });
    qc.setQueryData(['d', D, 'nodes'], { nodes: [] });
    apply('nodes.changed', {}, { topic: 'nodes' });
    expect(stale(['d', D, 'devices'])).toBe(true);
    expect(stale(['d', D, 'nodes'])).toBe(true);
    expect(stale(cli)).toBe(true);
  });
  it("an office change reads that office, its changes and proposal previews again, and no other workspace's office", () => {
    const proposals = qk.resource(D, 'proposal.list');
    const requests = qk.resource(D, 'requests.view');
    qc.setQueryData(proposals, { proposals: [] });
    qc.setQueryData(requests, {});
    for (const w of ['a', 'b']) {
      qc.setQueryData(['d', D, 'office', w], { version: 1 });
      qc.setQueryData(['d', D, 'office-changes', w], { changes: [] });
    }
    apply('office.changed', { workspace: 'a', version: 2, change: 1, by: 'founder', said: '' }, { topic: 'office' });
    expect(stale(['d', D, 'office', 'a'])).toBe(true);
    expect(stale(['d', D, 'office-changes', 'a'])).toBe(true);
    expect(stale(['d', D, 'office', 'b'])).toBe(false);
    expect(stale(proposals)).toBe(true);
    expect(stale(requests)).toBe(true);
  });
});

describe('gap and reconnect', () => {
  it("mark every query of this daemon stale and no other daemon's (mounted ones read again: hooks.test)", async () => {
    const key = [...qk.agents(D)];
    const obs = qc.getQueryCache().build(qc, { queryKey: key, queryFn: () => ({ agents: [] }) });
    await obs.fetch();
    qc.setQueryData(['d', 'other', 'agents'], { agents: [] });
    resync(qc, D);
    expect(stale(key)).toBe(true);
    expect(qc.getQueryState(['d', 'other', 'agents'])?.isInvalidated).toBe(false);
  });
});

describe('an event the read already holds', () => {
  it('is left out of an entry read at or past its cursor, and applied to one read before it', () => {
    qc.setQueryData(qk.agents(D), { agents: [agent('a')], cursor: 10 });
    apply('agent.changed', agent('a', 'working'), { cursor: 10 });
    expect(qc.getQueryData<{ agents: { state: string }[] }>(qk.agents(D))!.agents[0].state).toBe('idle');
    apply('agent.changed', agent('a', 'working'), { cursor: 11 });
    expect(qc.getQueryData<{ agents: { state: string }[] }>(qk.agents(D))!.agents[0].state).toBe('working');
  });
  it('leaves a status the read already answered', () => {
    qc.setQueryData(qk.status(D), { alive: true, cursor: 20 });
    apply('status.changed', { alive: false }, { topic: 'status', cursor: 19 });
    expect(qc.getQueryData<{ alive: boolean }>(qk.status(D))!.alive).toBe(true);
  });
});

describe('resume', () => {
  const pages = (n: number) => ({
    pages: Array.from({ length: n }, () => ({ messages: [], more: true })),
    pageParams: Array.from({ length: n }, (_, i) => i || undefined),
  });
  const key = (agent: string) => qk.chatPage(D, agent);
  it('drops a chat to its first page unless the person is reading up in it, and reads every query again', () => {
    qc.setQueryData(key('a'), pages(3));
    qc.setQueryData(key('b'), pages(3));
    resume(qc, D, { held: new Set(['b']), replayed: false });
    expect(qc.getQueryData<{ pages: unknown[]; pageParams: unknown[] }>(key('a'))!.pages).toHaveLength(1);
    expect(qc.getQueryData<{ pageParams: unknown[] }>(key('a'))!.pageParams).toHaveLength(1);
    expect(qc.getQueryData<{ pages: unknown[] }>(key('b'))!.pages).toHaveLength(3);
    expect(stale(key('a'))).toBe(true);
  });
  it('after a replay reads again only what says no cursor: the events missed keep the rest current', () => {
    qc.setQueryData(key('a'), {
      pages: [
        { messages: [], more: true, cursor: 5 },
        { messages: [], more: false },
      ],
      pageParams: [undefined, 1],
    });
    qc.setQueryData(qk.agents(D), { agents: [], cursor: 5 });
    qc.setQueryData(keyOf(D, 'devices.list'), { devices: [] });
    qc.setQueryData(keyOf(D, 'settings.get'), { values: {} });
    qc.setQueryData(qk.status(D), { alive: true, cursor: 5 });
    resume(qc, D, { held: new Set(), replayed: true });
    expect(stale(qk.status(D))).toBe(true);
    expect(qc.getQueryData<{ pages: unknown[] }>(key('a'))!.pages).toHaveLength(1);
    expect([key('a'), qk.agents(D), keyOf(D, 'devices.list'), keyOf(D, 'settings.get')].map(stale)).toEqual([false, false, true, true]);
  });
});

describe('what a list or a conversation kept beside another kind holds', () => {
  it("a reconnect reads everything again with a task's own conversation cached", () => {
    qc.setQueryData(qk.work(D, 'seat', 7), { items: [], more: false });
    qc.setQueryData(qk.agents(D), { agents: [] });
    resume(qc, D, { held: new Set(), replayed: false });
    expect([qk.work(D, 'seat', 7), qk.agents(D)].map(stale)).toEqual([true, true]);
  });
  it('an item goes into the unfiltered list only', () => {
    const [unread, filtered] = [qk.inbox(D, { unread: true }), [...qk.hrs(D), { state: 'open' }]];
    for (const key of [qk.inbox(D), unread]) qc.setQueryData(key, { items: [], more: false });
    for (const key of [qk.hrs(D), filtered]) qc.setQueryData(key, { proposals: [] });
    apply('inbox.added', { id: 2 }, { topic: 'inbox' });
    apply('proposal.raised', { proposal: { id: 3 } }, { topic: 'proposals' });
    expect(qc.getQueryData(qk.inbox(D))).toMatchObject({ items: [{ id: 2 }] });
    expect(qc.getQueryData(qk.hrs(D))).toMatchObject({ proposals: [{ id: 3 }] });
    expect(qc.getQueryData(unread)).toMatchObject({ items: [] });
    expect(qc.getQueryData(filtered)).toMatchObject({ proposals: [] });
  });
});

describe('a proposal, whose event leaves its changes out', () => {
  const changes = [{ kind: 'context', agent: 'a', file: 'rules', before: 'old', after: 'new' }];
  const raised = (id: number) => apply('proposal.raised', { proposal: { id, subject: 's' } }, { topic: 'proposals', cursor: 5 });
  const open = async (held: object[]) => {
    const queryFn = vi.fn(() => Promise.resolve({ proposals: [{ id: 3, subject: 's', changes }], cursor: 9 }));
    qc.setQueryData(qk.hrs(D), { proposals: held, cursor: 1 });
    const off = new QueryObserver(qc, { queryKey: qk.hrs(D), queryFn, staleTime: Infinity }).subscribe(() => {});
    raised(3);
    await vi.waitFor(() => expect(qc.isFetching()).toBe(0));
    off();
    return queryFn;
  };
  it('raised while the list is open: the list is read again for its before and after', async () => {
    const queryFn = await open([]);
    expect(queryFn).toHaveBeenCalledTimes(1);
    expect(qc.getQueryData(qk.hrs(D))).toMatchObject({ proposals: [{ id: 3, changes }] });
  });
  it('already in the list with them: they stay, and nothing is read', async () => {
    const queryFn = await open([{ id: 3, subject: 's', changes }]);
    expect(queryFn).not.toHaveBeenCalled();
    expect(qc.getQueryData(qk.hrs(D))).toMatchObject({ proposals: [{ id: 3, changes }] });
  });
  it('open again with another subject: the text of the one before does not stay as its own', async () => {
    const queryFn = await open([{ id: 3, subject: 'before', state: 'applying', changes: [{ ...changes[0], after: 'old' }] }]);
    expect(queryFn).toHaveBeenCalledTimes(1);
    expect(qc.getQueryData(qk.hrs(D))).toMatchObject({ proposals: [{ id: 3, changes }] });
  });
  it.each([
    { kind: 'context', from: 'open', to: 'rejected', otherSteps: [] },
    { kind: 'bundle', from: 'applying', to: 'approved', otherSteps: [{ kind: 'rename', agent: 'a', diff: 'Rename' }] },
  ])('reads the settled comparison for a cached $kind proposal', async ({ kind, from, to, otherSteps }) => {
    const proposal = { id: 3, kind, subject: 's' };
    const settled = { ...proposal, state: to };
    const settledChanges = [...otherSteps, { ...changes[0], before: 'edited while pending' }];
    const queryFn = vi.fn(async () => ({ proposals: [{ ...settled, changes: settledChanges }], cursor: 9 }));
    const key = qk.hrs(D);
    qc.setQueryData(key, { proposals: [{ ...proposal, state: from, changes: [...otherSteps, ...changes] }], cursor: 1 });
    const off = new QueryObserver(qc, { queryKey: key, queryFn, staleTime: Infinity }).subscribe(() => {});
    try {
      apply('proposal.settled', { proposal: settled }, { topic: 'proposals', cursor: 5 });
      expect(qc.getQueryData(key)).toMatchObject({ proposals: [settled] });
      expect(qc.getQueryData<{ proposals: object[] }>(key)?.proposals[0]).not.toHaveProperty('changes');
      await vi.waitFor(() => expect(qc.getQueryData(key)).toMatchObject({ proposals: [{ ...settled, changes: settledChanges }] }));
      expect(queryFn).toHaveBeenCalledTimes(1);
    } finally {
      off();
    }
  });
});

describe('an event while an entry it may concern is first read', () => {
  const cases: [string, readonly unknown[], () => void][] = [
    ['the accounts, for a login', qk.accounts(D), () => apply('account.changed', { name: 'x', login_state: 'ok' }, { topic: 'accounts' })],
  ];
  for (const [name, queryKey, change] of cases)
    it(`reads it once more when the answer is from before it: ${name}`, async () => {
      const answers: (() => void)[] = [];
      const messages = [{ id: 1, tasks: [{ id: 7, title: 'old' }] }];
      const answer = { pages: [{ messages, more: false }], accounts: [{ name: 'x', login_state: 'needs_login' }] };
      const queryFn = () => new Promise<object>((r) => void answers.push(() => r(answer)));
      const off = new QueryObserver(qc, { queryKey, queryFn }).subscribe(() => {});
      change();
      answers[0]();
      await vi.waitFor(() => expect(answers).toHaveLength(2));
      off();
    });
});

describe('the bridge', () => {
  it('applies events together in a microtask, in the order they came', async () => {
    qc.setQueryData(qk.agents(D), { agents: [agent('a')] });
    const bridge = createBridge(qc, D, { me: () => 'me', patches: () => true });
    const one = agent('a', 'one');
    const two = agent('a', 'two');
    bridge.push(ev('agent.changed', one));
    bridge.push(ev('agent.changed', two));
    expect(qc.getQueryData<{ agents: { state: string }[] }>(qk.agents(D))!.agents[0].state).toBe('idle');
    await Promise.resolve();
    expect(qc.getQueryData<{ agents: { state: string }[] }>(qk.agents(D))!.agents[0].state).toBe('two');
  });

  it('holds events that follow a batch within a frame and applies them together at its end', async () => {
    vi.useFakeTimers();
    try {
      qc.setQueryData(qk.agents(D), { agents: [agent('a')] });
      const bridge = createBridge(qc, D, { me: () => 'me', patches: () => true });
      const state = () => qc.getQueryData<{ agents: { state: string }[] }>(qk.agents(D))!.agents[0].state;
      const one = agent('a', 'one');
      const two = agent('a', 'two');
      const three = agent('a', 'three');
      bridge.push(ev('agent.changed', one));
      await Promise.resolve();
      expect(state()).toBe('one');
      vi.advanceTimersByTime(4);
      bridge.push(ev('agent.changed', two));
      vi.advanceTimersByTime(4);
      bridge.push(ev('agent.changed', three));
      await Promise.resolve();
      expect(state()).toBe('one');
      vi.advanceTimersByTime(8);
      expect(state()).toBe('three');
    } finally {
      vi.useRealTimers();
    }
  });

  it('waits again after a draw longer than a frame, so what arrived meanwhile is not applied back to back', async () => {
    vi.useFakeTimers();
    try {
      qc.setQueryData(qk.agents(D), { agents: [agent('a')] });
      const bridge = createBridge(qc, D, { me: () => 'me', patches: () => true });
      const state = () => qc.getQueryData<{ agents: { state: string }[] }>(qk.agents(D))!.agents[0].state;
      const one = agent('a', 'one');
      const two = agent('a', 'two');
      bridge.push(ev('agent.changed', one));
      await Promise.resolve();
      vi.setSystemTime(Date.now() + 340); // the draw: the clock moves, no timer has run
      bridge.push(ev('agent.changed', two));
      await Promise.resolve();
      expect(state()).toBe('one');
      vi.advanceTimersByTime(20);
      expect(state()).toBe('two');
    } finally {
      vi.useRealTimers();
    }
  });
});
