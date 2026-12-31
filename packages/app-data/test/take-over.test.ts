import { act } from 'react';
import { afterEach, expect, test } from 'vitest';
import { RpcError } from '@handline/client';
import { moveEach, startsOver, tasksWait, useTakeOver } from '#src/take-over.ts';
import { mount, openStore, probe, refuse, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

const tasks = [1, 2, 3].map((task) => ({ task, from: 'air' }));
const refusing = (no: number[]) => async (t: { task: number }) => {
  if (no.includes(t.task)) throw new RpcError('refused', 'refused', { gate: 'device', reason: 'No room there.' });
};

test('the tasks refused stay, with how many and why, and one refusal does not stop the rest', async () => {
  const tried: number[] = [];
  const move = refusing([1, 3]);
  const some = await moveEach(tasks, (t) => {
    tried.push(t.task);
    return move(t);
  });
  expect(tried).toEqual([1, 2, 3]);
  expect(some).toEqual({ stay: [tasks[0], tasks[2]], said: '2 tasks did not move: No room there.' });
  expect(await moveEach(tasks, refusing([1, 2, 3]))).toEqual({ stay: tasks, said: 'No room there.' });
  expect(await moveEach(tasks, refusing([]))).toEqual({ stay: [], said: '' });
  const lost = () => Promise.reject(new RpcError('transport', 'closed')); // no answer, so no reason to say
  expect((await moveEach(tasks.slice(0, 1), lost)).said).toBe('1 task did not move');
});

test('the words count the tasks', () => {
  expect([tasksWait(1), tasksWait(2)]).toEqual(['1 task waits', '2 tasks wait']);
  expect(startsOver('Air')).toBe('Uncommitted work on Air may be lost.');
});

test('a refusal goes when another device is picked, not when the same one is, and a pick during a move does nothing', async () => {
  let answer: (e: Error) => void = () => {};
  const node = (id: string) => ({ id, name: id, online: true, self: false, person: 'me' });
  const place = (id: string) => ({ node: id, shared: false, logged_in: true });
  const client = stubClient((method) => {
    if (method === 'node.status') return { nodes: [node('mini'), node('studio')] };
    if (method === 'task.places') return { can_move: true, shared: null, places: [place('mini'), place('studio')] };
    if (method === 'task.move') return new Promise((_, reject) => (answer = reject));
    return {};
  });
  const takeOver = probe(() => useTakeOver(tasks.slice(0, 1)));
  await mount(openStore(client), takeOver.node);
  await until(() => takeOver.get().choices?.length === 2, 'the devices');
  await act(async () => takeOver.get().pick('mini'));
  await act(async () => void takeOver.get().go());
  await act(async () => takeOver.get().pick('studio'));
  await act(async () => answer(refuse('No room there.')));
  await until(() => takeOver.get().refusal, 'the refusal');
  await act(async () => takeOver.get().pick('mini'));
  expect([takeOver.get().picked, takeOver.get().refusal]).toEqual(['mini', 'No room there.']);
  await act(async () => takeOver.get().pick('studio'));
  expect([takeOver.get().picked, takeOver.get().refusal]).toEqual(['studio', '']);
});

test('Take over starts on the first device that can be picked, and on none when none can', async () => {
  const node = (id: string) => ({ id, name: id, online: true, self: false, person: 'me' });
  const place = (id: string) => ({ node: id, shared: false, logged_in: true, unavailable_reason: null });
  let online = true;
  const client = stubClient((method) => {
    if (method === 'node.status')
      return {
        nodes: [
          { ...node('mini'), online: false },
          { ...node('studio'), online },
        ],
      };
    if (method === 'task.places') return { can_move: true, shared: null, places: [place('mini'), place('studio')] };
    return {};
  });
  const takeOver = probe(() => useTakeOver(tasks.slice(0, 1)));
  await mount(openStore(client), takeOver.node);
  await until(() => takeOver.get().choices?.length === 2, 'the devices');
  expect(takeOver.get().picked).toBe('studio');
  await unmount();
  online = false;
  const none = probe(() => useTakeOver(tasks.slice(0, 1)));
  await mount(openStore(client), none.node);
  await until(() => none.get().choices?.length === 2, 'the devices');
  expect(none.get().picked).toBeUndefined();
});
