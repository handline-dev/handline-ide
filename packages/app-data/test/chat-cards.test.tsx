import { act, useState } from 'react';
import { afterEach, expect, it } from 'vitest';
import { useTasks } from '#src/index.ts';
import { mount, openStore, probe, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

it('the chat cards read keeps its last answer while a new card list is read, so the chat is never hidden again', async () => {
  let release = () => {};
  const stub = stubClient((m, p) => {
    if (m !== 'tasks.list') return {};
    const ids = (p as { ids: number[] }).ids;
    const items = ids.map((id) => ({ id }));
    return ids.length === 1 ? { items } : new Promise((r) => (release = () => r({ items })));
  });
  let setIds: (ids: number[]) => void = () => {};
  const cards = probe(() => {
    const [ids, set] = useState([1]);
    setIds = set;
    return useTasks({ ids }, { keepRows: true });
  });
  await mount(openStore(stub), cards.node);
  await until(() => cards.get().data, 'the first read');
  act(() => setIds([1, 2]));
  await until(() => stub.calls.filter((c) => c.method === 'tasks.list').length === 2, 'the second read');
  expect(cards.get().data?.items).toHaveLength(1);
  act(() => release());
  await until(() => cards.get().data?.items.length === 2, 'the new answer');
});
