import { act } from 'react';
import { afterEach, expect, it, vi } from 'vitest';
import { keyOf, usePendingVerdicts, useRead, useVerdict } from '#src/index.ts';
import { DAEMON, mount, openStore, probe, refuse, sleep, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

const yes = { ok: true, ready: 1, said: '' };
const now = () => Promise.resolve(true);

async function screen(reply: Parameters<typeof stubClient>[0]) {
  const stub = stubClient(reply);
  const store = openStore(stub);
  const verdict = probe(() => useVerdict(7));
  const pending = probe(() => usePendingVerdicts());
  const view = probe(() => useRead('requests.view', { decided_limit: 10 }));
  const { qc } = await mount(store, [verdict.node, pending.node, view.node]);
  return { stub, store, qc, verdict, pending, view };
}

it('an answer settles only once the Requests rows are read again, so a row hidden until then does not come back', async () => {
  let okd = false;
  const { qc, verdict, view } = await screen((m) => {
    if (m === 'requests.view')
      return { turn: okd ? [] : [{ task: 7 }], later: [], decided: [], decided_more: false, counts: { turn: 0, new: 0 } };
    if (m === 'task.ok') okd = true;
    return {};
  });
  await until(() => view.get().data, 'the first read');
  await act(() => verdict.get().answer({ ...yes, confirm: now }));
  expect(qc.getQueryData<{ turn: unknown[] }>(keyOf(DAEMON, 'requests.view', { decided_limit: 10 }))?.turn).toEqual([]);
});

it('is pending from the press, sends nothing while it waits or once taken back, and a second press is none', async () => {
  const { stub, verdict, pending } = await screen(() => ({}));
  let end = (_: boolean) => {};
  const confirm = vi.fn(() => new Promise<boolean>((r) => (end = r)));
  const first = verdict.get().answer({ ok: false, ready: 1, said: 'smaller', confirm });
  await until(() => pending.get().has(7), 'the pending answer');
  expect(pending.get().get(7)).toMatchObject({ ok: false, said: 'smaller' });
  expect(await verdict.get().answer({ ...yes, confirm: now })).toBe(false);
  end(false);
  expect(await first).toBe(false);
  await until(() => !pending.get().size, 'none pending');
  expect(stub.count('task.redo') + stub.count('task.ok')).toBe(0);
});

it('a confirmed answer leaves in the same turn, with no timer waited for', async () => {
  const { stub, verdict } = await screen(() => ({}));
  let end = (_: boolean) => {};
  const sent = verdict.get().answer({ ...yes, confirm: () => new Promise<boolean>((r) => (end = r)) });
  await sleep(5);
  end(true);
  for (let i = 0; i < 50; i++) await Promise.resolve();
  expect(stub.count('task.ok')).toBe(1);
  await act(() => sent);
});

it('a refusal ends it and is the caller’s to say, with no error line beside it', async () => {
  const { store, verdict, pending } = await screen((m) => {
    if (m === 'task.ok') throw refuse('a newer result came');
    return {};
  });
  const said = vi.spyOn(store, 'reportError');
  await act(() => expect(verdict.get().answer({ ...yes, confirm: now })).rejects.toThrow('a newer result came'));
  await until(() => !pending.get().size, 'none pending');
  expect(said).not.toHaveBeenCalled();
});
