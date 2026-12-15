import { act, useState } from 'react';
import { afterEach, expect, it } from 'vitest';
import { useTasksById } from '#src/index.ts';
import { mount, openStore, probe, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

it('a chat reads only the tasks an older page brings, and keeps the rows it has meanwhile', async () => {
  let release = () => {};
  const stub = stubClient((m, p) => {
    if (m !== 'tasks.list') return {};
    const ids = (p as { ids: number[] }).ids;
    const items = ids.map((id) => ({ id }));
    return ids.includes(1) ? { items } : new Promise((r) => (release = () => r({ items })));
  });
  let setIds: (ids: number[]) => void = () => {};
  const cards = probe(() => {
    const [ids, set] = useState([1]);
    setIds = set;
    return useTasksById(ids);
  });
  await mount(openStore(stub), cards.node);
  await until(() => cards.get().ready, 'the first read');
  act(() => setIds([1, 2]));
  const reads = () => stub.calls.filter((c) => c.method === 'tasks.list');
  await until(() => reads().length === 2, 'the second read');
  expect(reads()[1].params).toEqual({ ids: [2] });
  expect(cards.get()).toEqual({ items: [{ id: 1 }], ready: false });
  act(() => release());
  await until(() => cards.get().ready, 'the new answer');
  expect(cards.get().items).toHaveLength(2);
});
