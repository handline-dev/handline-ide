import { act } from 'react';
import { QueryObserver } from '@tanstack/react-query';
import { afterEach, describe, expect, it } from 'vitest';
import { setup } from '@handline/fake-daemon/helpers';
import { Store } from '@handline/app-core/shared';
import { RpcError } from '@handline/client';
import {
  NOT_FOR_STRUCTURED,
  applyEvent,
  keyOf,
  makeQueryClient,
  qk,
  useAgents,
  useDirectory,
  usePending,
  useRead,
  useWrite,
  writes,
  type WriteMethod,
} from '#src/index.ts';
import { task, taskSeed, AUTHORED } from '#test/authored-writes.ts';
import { DAEMON as D, mount, openStore, probe, refuse, sleep, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);
const ARCH = 'handline.architect';
const PARKED = 'handline.term-build';

const clone = <T,>(x: T): T => structuredClone(x);
function deferred() {
  let reject!: (e: unknown) => void, resolve!: (v: unknown) => void;
  const promise = new Promise((res, rej) => {
    resolve = res;
    return (reject = rej);
  });
  return { promise, resolve, reject };
}

describe('every authored write: the change is on screen before the daemon answers, and a refusal puts the cache back', () => {
  it('covers every authored row of the table', () => {
    const rows = [...new Set(AUTHORED.map((r) => r[0]))].sort();
    expect(rows).toEqual(
      Object.entries(writes)
        .filter(([, s]) => s.kind === 'authored')
        .map(([m]) => m)
        .sort(),
    );
  });

  for (const [method, params, seed, changes] of AUTHORED) {
    it(method, async () => {
      const wait = deferred();
      const stub = stubClient(() => wait.promise);
      const store = openStore(stub);
      const w = probe(() => useWrite(method as WriteMethod, 'target'));
      const { qc } = await mount(store, w.node);
      for (const [key, data] of seed) qc.setQueryData(key, clone(data));
      const before = seed.map(([key]) => qc.getQueryData(key));
      act(() => w.get().mutate(params as never));
      await until(() => stub.count(method) === 1, 'the call');
      const during = seed.map(([key]) => qc.getQueryData(key));
      if (changes) expect(during, 'the edit shows at once').not.toEqual(before);
      else expect(during, 'a verb the daemon decides edits nothing').toEqual(before);
      expect(w.get().isPending).toBe(true);
      wait.reject(refuse('the daemon said no', 'state', 'try later'));
      await until(() => w.get().isError, 'the refusal');
      const after = seed.map(([key]) => qc.getQueryData(key));
      if (method === 'chat.send') expect(JSON.stringify(after)).toContain('"state":"failed"');
      else expect(after, 'the snapshot is back, deep equal').toEqual(before);
      if (method === 'chat.send') expect(store.error, 'its row says it').toBeNull();
      else expect(store.error).toMatch(new RegExp(`${writes[method].label}: the daemon said no \\(try later\\)`));
    });
  }
});

describe('writes', () => {
  it('keeps finished requests while the call and its confirming read are pending', async () => {
    const call = deferred();
    const read = deferred();
    const stub = stubClient(() => call.promise);
    const w = probe(() => useWrite('requests.seen_all', 'all'));
    const { qc } = await mount(openStore(stub), w.node);
    const key = keyOf(D, 'requests.view', { decided_limit: 10 });
    const old = { turn: [], alerts: [], later: [], decided: [], counts: { new: 1 }, ended: [{ task: 7 }], cursor: 1 };
    const fresh = { ...old, counts: { new: 1 }, ended: [{ task: 8 }], cursor: 5 };
    qc.setQueryData(key, old);
    const observer = new QueryObserver(qc, { queryKey: key, queryFn: () => read.promise, staleTime: Infinity });
    const unsubscribe = observer.subscribe(() => {});
    act(() => w.get().mutate({}));
    await until(() => stub.count('requests.seen_all') === 1, 'the call');
    expect(w.get().isPending).toBe(true);
    expect(qc.getQueryData(key)).toEqual(old);
    call.resolve({});
    await until(() => qc.getQueryState(key)?.fetchStatus === 'fetching', 'the confirming read');
    expect(w.get().isPending).toBe(true);
    expect(qc.getQueryData(key)).toEqual(old);
    const event = {
      cursor: 6,
      topic: 'for_you' as const,
      type: 'for_you.changed',
      at: 't',
      actor: null,
      agent: 'founder',
      title: null,
      target: null,
      data: { requests: { at: 5, view: { order: { turn: [], alerts: [], later: [] }, rows: {}, counts: old.counts, ended: old.ended } } },
    };
    applyEvent({ qc, d: D, me: 'me', author: 'me', now: 't' }, event);
    read.resolve(fresh);
    await until(() => w.get().isSuccess, 'the confirmed write');
    expect(qc.getQueryData(key)).toEqual(fresh);
    applyEvent({ qc, d: D, me: 'me', author: 'me', now: 't' }, event);
    expect(qc.getQueryData(key)).toEqual(fresh);
    unsubscribe();
  });

  it('keeps finished requests on refusal', async () => {
    const call = deferred();
    const stub = stubClient(() => call.promise);
    const w = probe(() => useWrite('requests.seen_all', 'all'));
    const { qc } = await mount(openStore(stub), w.node);
    const key = qk.resource(D, 'requests.view');
    const before = { ended: [{ task: 7 }], counts: { new: 1 } };
    qc.setQueryData(key, before);
    act(() => w.get().mutate({}));
    await until(() => stub.count('requests.seen_all') === 1, 'the call');
    expect(w.get().isPending).toBe(true);
    expect(qc.getQueryData(key)).toEqual(before);
    call.reject(refuse());
    await until(() => w.get().isError, 'the refusal');
    expect(qc.getQueryData(key)).toEqual(before);
  });

  it('a look set shows at once on the agent and its seat, with its kind of top and its skin', async () => {
    const wait = deferred();
    const stub = stubClient(() => wait.promise);
    const w = probe(() => useWrite('setting.set', 'a'));
    const { qc } = await mount(openStore(stub), w.node);
    qc.setQueryData(qk.agents(D), { agents: [{ key: 'a' }, { key: 'a-2', hired_from: 'a' }, { key: 'b' }] });
    act(() => w.get().mutate({ key: 'look', agent: 'a', value: 'hood/red/tan/hoodie/fair' } as never));
    await until(() => stub.count('setting.set') === 1, 'the call');
    const look = { head: 'hood', top: 'red', bottom: 'tan', kind: 'hoodie', skin: 'fair' };
    expect(qc.getQueryData(qk.agents(D))).toEqual({ agents: [{ key: 'a', look }, { key: 'a-2', hired_from: 'a', look }, { key: 'b' }] });
    wait.resolve({});
  });

  it('an automatic mark that is accepted leaves the error line alone', async () => {
    const store = openStore(stubClient(() => ({ accepted: true })));
    store.fail('old');
    const w = probe(() => useWrite('chat.seen', 'a'));
    await mount(store, w.node);
    act(() => w.get().mutate({ agent: 'a', through: 1 } as never));
    await until(() => w.get().isSuccess, 'success');
    expect(store.error).toBe('old');
  });

  it('a write that is accepted keeps its edit and clears the error line', async () => {
    const stub = stubClient(() => ({ accepted: true }));
    const store = openStore(stub);
    store.fail('old');
    const w = probe(() => useWrite('setting.set'));
    const { qc } = await mount(store, w.node);
    qc.setQueryData(qk.agent(D, 'a'), { name: 'a', settings: { model: 'sonnet' } });
    act(() => w.get().mutate({ key: 'model', agent: 'a', value: 'opus' }));
    await until(() => w.get().isSuccess, 'success');
    expect(qc.getQueryData<{ settings: { model: string } }>(qk.agent(D, 'a'))!.settings.model).toBe('opus');
    expect(store.error).toBeNull();
  });

  it('setting.set shows a value set to its default as not changed', async () => {
    const store = openStore(stubClient(() => new Promise(() => {})));
    const w = probe(() => useWrite('setting.set'));
    const { qc } = await mount(store, w.node);
    const key = ['d', D, 'settings_list', { agent: 'a' }];
    qc.setQueryData(key, { scope: 'agent', target: 'a', settings: [{ key: 'effort', value: 'high', default: 'low', differs: true }] });
    act(() => w.get().mutate({ key: 'effort', agent: 'a', value: 'low' }));
    await until(() => qc.getQueryData<{ settings: { differs: boolean }[] }>(key)!.settings[0].differs === false, 'the edit');
  });

  it('setting.set at the cluster shows the value on settings.get at once', async () => {
    const store = openStore(stubClient(() => new Promise(() => {})));
    const w = probe(() => useWrite('setting.set'));
    const { qc } = await mount(store, w.node);
    const key = qk.resource(D, 'settings.get');
    qc.setQueryData(key, { values: { push_sound: true } });
    act(() => w.get().mutate({ key: 'push_sound', value: false }));
    await until(() => qc.getQueryData<{ values: { push_sound: boolean } }>(key)!.values.push_sound === false, 'the edit');
  });

  it("a machine's cellular and CPU limits show on its own row at once; a CPU limit's reset is its default", async () => {
    const store = openStore(stubClient(() => new Promise(() => {})));
    const w = probe(() => useWrite('setting.set'));
    const { qc } = await mount(store, w.node);
    const key = qk.resource(D, 'node.status');
    type Row = { cellular_limit: boolean; cpu_limit_pct: number | null };
    const rows = () => qc.getQueryData<{ nodes: Row[] }>(key)!.nodes;
    qc.setQueryData(key, {
      nodes: [
        { id: 'm', device: null, self: true, cellular_limit: true, cpu_limit_pct: 50 },
        { id: 'n-1', device: 'd-1', self: false, cellular_limit: true, cpu_limit_pct: null },
      ],
    });
    act(() => w.get().mutate({ key: 'cellular_limit', value: false, device: 'n-1' }));
    await until(() => !rows()[1].cellular_limit, 'the cellular limit');
    act(() => w.get().mutate({ key: 'cpu_limit_pct', value: 25, device: 'd-1' }));
    await until(() => rows()[1].cpu_limit_pct === 25, 'the limit');
    expect(rows()[0]).toMatchObject({ cellular_limit: true, cpu_limit_pct: 50 });
    act(() => w.get().mutate({ key: 'cpu_limit_pct', reset: true, device: '' }));
    await until(() => rows()[0].cpu_limit_pct === 90, 'the default limit on the master');
    expect(rows()[1].cpu_limit_pct).toBe(25);
  });

  it('proposal.withdraw is a decided write from the UI: it calls the daemon, shows pending, and a refusal says why', async () => {
    const wait = deferred();
    const stub = stubClient(() => wait.promise);
    const store = openStore(stub);
    const w = probe(() => ({ write: useWrite('proposal.withdraw', 'proposal'), pending: usePending('proposal.withdraw') }));
    await mount(store, w.node);
    expect(writes['proposal.withdraw'].kind).toBe('decided');
    act(() => w.get().write.mutate({ proposal: 4 }));
    await until(() => stub.count('proposal.withdraw') === 1, 'the call');
    expect(stub.calls.find((c) => c.method === 'proposal.withdraw')!.params).toEqual({ proposal: 4 });
    expect(w.get().pending).toEqual([{ proposal: 4 }]);
    wait.reject(refuse('that proposal is already decided', 'state', 'it cannot be taken back'));
    await until(() => w.get().write.isError, 'the refusal');
    expect(w.get().pending).toEqual([]);
    expect(store.error).toMatch(/withdraw: that proposal is already decided \(it cannot be taken back\)/);
  });

  it('a read the write cancelled for its guess is read again once the write settles, not before', async () => {
    const wait = deferred();
    const stub = stubClient(() => wait.promise);
    const w = probe(() => useWrite('setting.set', 'a'));
    const { qc } = await mount(openStore(stub), w.node);
    const reads: boolean[] = [];
    let answered = false;
    const obs = new QueryObserver(qc, {
      queryKey: qk.agent(D, 'a'),
      queryFn: () => {
        reads.push(answered);
        return new Promise(() => {});
      },
      initialData: { name: 'a', settings: { model: 'sonnet' } },
      staleTime: Infinity,
    });
    const off = obs.subscribe(() => {});
    void obs.refetch();
    expect(reads).toEqual([false]);
    act(() => w.get().mutate({ key: 'model', agent: 'a', value: 'opus' }));
    await until(() => stub.count('setting.set') === 1, 'the call');
    await sleep(10);
    expect(reads, 'no read while the write is out').toHaveLength(1);
    answered = true;
    wait.resolve({ accepted: true });
    await until(() => reads.length === 2, 'the read after the write');
    expect(qc.getQueryData<{ settings: { model: string } }>(qk.agent(D, 'a'))!.settings.model).toBe('opus');
    off();
  });

  it("a refusal does not put an old value over an event that arrived while the write was in flight (the daemon's event wins)", async () => {
    const wait = deferred();
    const stub = stubClient(() => wait.promise);
    const w = probe(() => useWrite('task.done', 'target'));
    const { qc } = await mount(openStore(stub), w.node);
    for (const [key, data] of taskSeed) qc.setQueryData(key, clone(data));
    act(() => w.get().mutate({ task: 7, evidence: 'ok' }));
    await until(() => stub.count('task.done') === 1, 'the call');
    expect(qc.getQueryData<{ state: string }>(qk.task(D, 7))!.state).toBe('done');
    act(() => stub.emit({ type: 'task.changed', topic: 'tasks', data: task(7, 'blocked') }));
    await until(() => qc.getQueryData<{ state: string }>(qk.task(D, 7))!.state === 'blocked', 'the event');
    wait.reject(refuse('the daemon said no', 'state', 'try later'));
    await until(() => w.get().isError, 'the refusal');
    expect(qc.getQueryData<{ state: string }>(qk.task(D, 7))!.state).toBe('blocked');
  });

  it('a second press of the same write while it is in flight sends nothing; a different one, or the same after it settled, does', async () => {
    const wait = deferred();
    const stub = stubClient(() => wait.promise);
    const w = probe(() => useWrite('task.done', 'target'));
    await mount(openStore(stub), w.node);
    act(() => {
      w.get().mutate({ task: 7, evidence: 'ok' });
      w.get().mutate({ task: 7, evidence: 'ok' });
    });
    await until(() => stub.count('task.done') === 1, 'the call');
    act(() => w.get().mutate({ task: 8, evidence: 'ok' }));
    wait.resolve({});
    await sleep(50);
    expect(stub.count('task.done')).toBe(2);
    act(() => w.get().mutate({ task: 7, evidence: 'ok' }));
    await until(() => stub.count('task.done') === 3, 'the same write again after it settled');
  });

  it('a refused write can be pressed again', async () => {
    let n = 0;
    const stub = stubClient(() => {
      if (n++ === 0) throw refuse('no');
      return {};
    });
    const w = probe(() => useWrite('task.done', 'target'));
    await mount(openStore(stub), w.node);
    act(() => w.get().mutate({ task: 7, evidence: 'ok' }));
    await until(() => w.get().isError, 'the refusal');
    act(() => w.get().mutate({ task: 7, evidence: 'ok' }));
    await until(() => stub.count('task.done') === 2, 'the second press');
  });

  it('a write is never retried, even when the connection drops', async () => {
    const stub = stubClient(() => {
      throw new RpcError('transport', 'connection lost');
    });
    const w = probe(() => useWrite('inbox.mark_read'));
    await mount(openStore(stub), w.node);
    act(() => w.get().mutate({ ids: [1] }));
    await until(() => w.get().isError, 'the failure');
    await sleep(50);
    expect(stub.count('inbox.mark_read')).toBe(1);
  });

  it('never sends a structured agent a terminal write: both are refused before the wire, a terminal agent is not', async () => {
    const stub = stubClient();
    const qc = makeQueryClient();
    const row = (name: string) => ({ key: name, name, structured: false });
    qc.setQueryData(qk.agents(D), { agents: [{ ...row('s.one'), structured: true }, row('t.one')] });
    const both = NOT_FOR_STRUCTURED;
    expect(both).toEqual(['input.take', 'input.release']);
    const w = probe(() => ({
      take: useWrite('input.take', 's.one'),
      release: useWrite('input.release', 's.one'),
      mine: useWrite('input.take', 't.one'),
    }));
    await mount(openStore(stub), w.node, qc);
    act(() => {
      w.get().take.mutate({ agent: 's.one' });
      w.get().release.mutate({ agent: 's.one' });
      w.get().mine.mutate({ agent: 't.one' });
    });
    await until(() => w.get().release.isError && w.get().mine.isSuccess, 'the guard');
    for (const m of both) expect(stub.count(m)).toBe(m === 'input.take' ? 1 : 0); // the one take is the terminal agent's
    expect(w.get().take.isError).toBe(true);
  });

  it('writes on one target run in order; writes on two targets do not wait for each other', async () => {
    const log: string[] = [];
    const stub = stubClient(async (m, p) => {
      log.push(`start ${p.agent}${p.n}`);
      await new Promise((r) => setTimeout(r, p.n === 1 ? 60 : 5));
      log.push(`end ${p.agent}${p.n}`);
      return {};
    });
    const a = probe(() => useWrite('input.take', 'a'));
    const b = probe(() => useWrite('input.take', 'b'));
    await mount(
      openStore(stub),
      <>
        {a.node}
        {b.node}
      </>,
    );
    act(() => {
      a.get().mutate({ agent: 'a', n: 1 } as never);
      a.get().mutate({ agent: 'a', n: 2 } as never);
      b.get().mutate({ agent: 'b', n: 2 } as never);
    });
    await until(() => log.includes('end a2'), 'both writes of a');
    expect(log.indexOf('end a1')).toBeLessThan(log.indexOf('start a2'));
    expect(log.indexOf('end b2')).toBeLessThan(log.indexOf('end a1'));
  });

  it('an answer to a prompt that has ended takes only that card away, and raises no error', async () => {
    const current = { id: 'p2', agent: 'a', kind: 'permission', lines: [], options: [] };
    const ended = { id: 'p1', answer_label: 'Allowed', answer_by: 'laptop' };
    const stub = stubClient(() => {
      throw new RpcError('refused', 'this prompt ended', { code: 'refused', gate: 'settled', prompt: ended });
    });
    const w = probe(() => useWrite('prompt.answer', 'a'));
    const store = openStore(stub);
    const { qc } = await mount(store, w.node);
    qc.setQueryData(qk.prompts(D, 'a'), { prompts: [{ ...current, id: 'p1' }, current] });
    qc.setQueryData(qk.agent(D, 'a'), { prompt: { ...current, id: 'p1' } });
    act(() => w.get().mutate({ agent: 'a', prompt: 'p1', choice: '1' }));
    await until(() => w.get().isError, 'the refusal');
    expect(qc.getQueryData(qk.prompts(D, 'a'))).toEqual({ prompts: [current] });
    expect(qc.getQueryData(qk.agent(D, 'a'))).toEqual({ prompt: null });
    expect(store.error).toBeNull();
    expect(stub.count('prompt.answer')).toBe(1);
  });
});

describe('alerts', () => {
  it('of several dismissed at once, only the refused one comes back', async () => {
    const ids = ['disk', 'login', 'stall'];
    const alert = (id: string) => ({ source: 'machine', id });
    const gone = new Set<string>();
    const stub = stubClient(async (m, p) => {
      if (m === 'requests.view') return { alerts: ids.filter((id) => !gone.has(id)).map(alert) };
      await new Promise((r) => setTimeout(r, 30));
      if (p.id === 'login') throw refuse('no');
      gone.add(String(p.id));
      return {};
    });
    const v = probe(() => ({ view: useRead('requests.view', { decided_limit: 10 }), dismiss: useWrite('warning.dismiss') }));
    await mount(openStore(stub), v.node);
    const shown = () => v.get().view.data?.alerts.map((a) => a.id);
    await until(() => shown()?.length === 3, 'the alerts');
    act(() => ids.forEach((id) => v.get().dismiss.mutate({ id })));
    await until(() => shown()?.length === 0, 'none shown');
    await until(() => shown()?.join() === 'login', 'the refused one back');
  });
});

describe('a command block', () => {
  it('shows its run at the answer, once, and as stopped at a close', async () => {
    const stub = stubClient(() => ({ terminal: '%7' }));
    const w = probe(() => ({ open: useWrite('shell.open', 'a'), close: useWrite('shell.close', 'a') }));
    const { qc } = await mount(openStore(stub), w.node);
    qc.setQueryData(qk.chatPage(D, 'a'), { pages: [{ items: [{ id: 7 }], more: false }], pageParams: [undefined] });
    const run = () => qc.getQueryData<{ pages: { items: { runs?: object[] }[] }[] }>(qk.chatPage(D, 'a'))!.pages[0].items[0].runs;
    await act(() => w.get().open.mutateAsync({ agent: 'a', command: 'make', block: 'r7:0' }));
    expect(run()).toMatchObject([{ block: 'r7:0', terminal: '%7', state: 'running' }]);
    await act(() => w.get().close.mutateAsync({ terminal: '%7' }));
    expect(run()).toMatchObject([{ block: 'r7:0', state: 'stopped' }]);
    await act(() => w.get().open.mutateAsync({ agent: 'a', command: 'make', block: 'r7:0' }));
    expect(run()).toMatchObject([{ state: 'stopped' }]);
  });
});

describe('a write that confirms', () => {
  it('stays pending until what it changed is read again', async () => {
    const wait = deferred();
    let answered = false;
    const stub = stubClient((m) => {
      if (m !== 'proposal.list') return {};
      return answered ? wait.promise : { proposals: [{ id: 1, state: 'open' }] };
    });
    const v = probe(() => ({
      list: useRead('proposal.list', {}),
      decide: useWrite('proposal.decide'),
      pending: usePending('proposal.decide'),
    }));
    await mount(openStore(stub), v.node);
    await until(() => v.get().list.data, 'the proposals');
    answered = true;
    act(() => v.get().decide.mutate({ proposal: 1, decision: 'reject' }));
    await until(() => stub.count('proposal.list') === 2, 'the second read');
    expect(v.get().pending).toHaveLength(1);
    wait.resolve({ proposals: [{ id: 1, state: 'rejected' }] });
    await until(() => !v.get().pending.length, 'the mark gone');
    expect(v.get().list.data?.proposals[0].state).toBe('rejected');
  });
});

async function connected() {
  const s = setup();
  const store = new Store(s.client);
  await store.start();
  return { ...s, store };
}

describe('a decided write, against the fake daemon with latency and a refusal', () => {
  it('leaves the cache alone while it waits, shows a pending mark, and on refusal the mark goes and the reason shows', async () => {
    const { store, daemon } = await connected();
    const v = probe(() => ({ agents: useAgents(), write: useWrite('session.start', PARKED), pending: usePending('session.start') }));
    const { qc } = await mount(store, v.node);
    await until(() => v.get().agents.data, 'the agents');
    const held = qc.getQueryData(qk.agents(D));
    const before = clone(held);
    daemon.knobs.latency(300);
    daemon.knobs.refuse({ method: 'session.start', gate: 'wall', reason: 'the usage limit is hit', hint: 'wait for the reset' });
    act(() => v.get().write.mutate({ agent: PARKED }));
    await until(() => v.get().pending.length === 1, 'the pending mark');
    expect(qc.getQueryData(qk.agents(D))).toEqual(before);
    await until(() => v.get().write.isError, 'the refusal');
    expect(v.get().pending).toEqual([]);
    expect(qc.getQueryData(qk.agents(D))).toEqual(before);
    expect(store.error).toBe("Couldn't start: the usage limit is hit (wait for the reset)");
  });
});

describe('workspace writes, against the fake daemon', () => {
  it('a rename shows in the directory, and a delete with an agent running closes it and the workspace goes', async () => {
    const { store, daemon } = await connected();
    const v = probe(() => ({ dir: useDirectory(), rename: useWrite('workspace.set'), remove: useWrite('workspace.delete') }));
    await mount(store, v.node);
    await until(() => v.get().dir.workspaces.some((w) => w.name === 'handline'), 'the workspaces');
    for (const s of daemon.sessions.values()) s.open = false;
    act(() => v.get().rename.mutate({ workspace: 'handline', name: 'hl' }));
    await until(() => v.get().dir.workspaces.some((w) => w.name === 'hl'), 'the new name');
    daemon.sessions.get(ARCH)!.open = true;
    act(() => v.get().remove.mutate({ workspace: 'hl' }));
    await until(() => !v.get().dir.workspaces.some((w) => w.name === 'hl'), 'the workspace gone');
    expect(v.get().remove.isError).toBe(false);
  });
});

describe("an agent's writes", () => {
  it('a Stop goes while its wake is still out, and two messages still go in order', async () => {
    const wake = deferred();
    const first = deferred();
    const stub = stubClient((m, p) => (m === 'session.start' ? wake.promise : m === 'chat.send' && p.text === 'one' ? first.promise : {}));
    const w = probe(() => ({
      start: useWrite('session.start', 'a'),
      stop: useWrite('session.interrupt', 'a'),
      send: useWrite('chat.send', 'a'),
    }));
    await mount(openStore(stub), w.node);
    const sent = () => stub.calls.map((c) => c.method).filter((m) => m !== 'agents.list');
    act(() => w.get().start.mutate({ agent: 'a' }));
    await until(() => sent().includes('session.start'), 'the wake out');
    act(() => w.get().stop.mutate({ agent: 'a' }));
    await until(() => sent().includes('session.interrupt'), 'the Stop out while the wake waits');
    wake.resolve({});
    act(() => w.get().send.mutate({ agent: 'a', text: 'one' } as never));
    act(() => w.get().send.mutate({ agent: 'a', text: 'two' } as never));
    await until(() => stub.calls.some((c) => c.params.text === 'one'), 'the first message out');
    expect(stub.calls.some((c) => c.params.text === 'two')).toBe(false);
    first.resolve({});
    await until(() => stub.calls.some((c) => c.params.text === 'two'), 'the second after it');
  });
});
