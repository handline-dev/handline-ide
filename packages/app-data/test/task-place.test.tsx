// A task's move is on its way for every view of the task from the press, not only for the view that sent it.
import type { TaskDetail } from '@handline/client';
import { act } from 'react';
import { afterEach, expect, it } from 'vitest';
import { useStartNow, useTaskPlace } from '#src/index.ts';
import { mount, openStore, probe, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

const node = (id: string, name: string) => ({ id, name, online: true, self: id === 'main', person: 'me' });
const task = (id: number) => ({ id, state: 'doing', device: 'main', to: 'a1' }) as unknown as TaskDetail;

it('is moving in the view that did not press, while the daemon has not answered, and not for another task', async () => {
  let answer = (_: unknown) => {};
  const c = stubClient((m) => {
    if (m === 'node.status') return { nodes: [node('main', 'mac'), node('mini', 'Mac mini')] };
    if (m === 'people.list') return { people: [] };
    if (m === 'agents.list') return { agents: [], cursor: 1 };
    if (m === 'task.places') return { can_move: true, shared: null, places: [{ node: 'mini', shared: false, logged_in: true }] };
    if (m === 'task.move') return new Promise((r) => (answer = r));
    return {};
  });
  const row = probe(() => useTaskPlace(task(7))?.runOn);
  const sheet = probe(() => useTaskPlace(task(7))?.runOn);
  const other = probe(() => useTaskPlace(task(8))?.runOn);
  const views = (
    <>
      {row.node}
      {sheet.node}
      {other.node}
    </>
  );
  await mount(openStore(c), views);
  await until(() => sheet.get()?.own.length, 'the choices');
  await act(async () => sheet.get()?.move('mini'));
  await until(() => row.get()?.moving, 'the move in the other view');
  expect(c.count('task.move')).toBe(1);
  expect([sheet.get()?.moving, other.get()?.moving]).toEqual([true, false]);
  await act(async () => answer({ action: { id: 1, kind: 'task_move', state: 'done' } }));
  await until(() => row.get()?.moving === false, 'the end of the press');
});

it('sends a waiting task that has no device from an empty one', async () => {
  const c = stubClient((m) => {
    if (m === 'node.status') return { nodes: [node('mini', 'Mac mini')] };
    if (m === 'people.list') return { people: [] };
    if (m === 'agents.list') return { agents: [], cursor: 1 };
    if (m === 'task.places')
      return {
        can_move: true,
        wait_reason: 'Mac mini is at its CPU limit',
        shared: null,
        places: [{ node: 'mini', shared: true, logged_in: true, unavailable_reason: null }],
      };
    if (m === 'task.move') return { action: { id: 1, kind: 'task_move', state: 'running' } };
    return {};
  });
  const waiting = { id: 9, state: 'queued', device: null, to: 'a1', blockers: [] } as unknown as TaskDetail;
  const start = probe(() => useStartNow(waiting));
  await mount(openStore(c), start.node);
  await until(() => start.get(), 'Start now');
  await act(async () => start.get()?.start('mini'));
  await until(() => c.count('task.move'), 'the send');
  expect(c.calls.find((x) => x.method === 'task.move')?.params).toMatchObject({ task: 9, from: '', to: 'mini' });
});
