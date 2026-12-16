import { act } from 'react';
import { afterEach, expect, it, vi } from 'vitest';
import { useVerdictPress } from '#src/index.ts';
import { mount, openStore, probe, refuse, stubClient, unmount, until } from '#test/harness.tsx';
import { leave, offers } from '#test/port.ts';

afterEach(unmount);

const ready = { id: 7, title: 'The box', review: { comment: 3, ready: true } } as Parameters<typeof useVerdictPress>[0];

async function screen(reply: Parameters<typeof stubClient>[0] = () => ({})) {
  const stub = stubClient(reply);
  const on = { pressed: vi.fn(), refused: vi.fn() };
  const v = probe(() => useVerdictPress(ready, on));
  await mount(openStore(stub), v.node);
  return { stub, on, v };
}

it('a Send back taken back keeps its words for the next one, and sends nothing', async () => {
  const { stub, on, v } = await screen();
  await act(async () => v.get().sendBack('smaller'));
  expect(on.pressed).toHaveBeenCalledOnce();
  expect(offers[0].label).toBe('Sent back T7 The box');
  await act(async () => offers[0].undo());
  expect(v.get().keptNote()).toBe('smaller');
  expect(stub.count('task.redo')).toBe(0);
});

it('once sent its words go, read as they are when it goes', async () => {
  const { stub, v } = await screen();
  let words = 'smaller';
  await act(async () => {
    v.get().sendBack('smaller', () => words);
    words = 'smaller, and blue';
  });
  await act(async () => leave());
  await until(() => stub.count('task.redo') === 1 && !v.get().keptNote(), 'the send back');
  expect(stub.calls.find((c) => c.method === 'task.redo')?.params).toMatchObject({ task: 7, ready: 3, note: 'smaller, and blue' });
});

it("the daemon's no reaches the screen", async () => {
  const { on, v } = await screen((m) => {
    if (m === 'task.ok') throw refuse('a newer result came');
    return {};
  });
  await act(async () => v.get().approve());
  await act(async () => leave());
  await until(() => on.refused.mock.calls.length, 'the refusal');
});
