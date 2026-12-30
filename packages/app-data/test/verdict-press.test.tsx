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
  expect(v.get().keptNote('back')).toBe('smaller');
  expect(stub.count('task.redo')).toBe(0);
});

it('a Send back taken back gives its words to what put them back', async () => {
  const { v } = await screen();
  const undone = vi.fn();
  const going = vi.fn();
  await act(async () => v.get().sendBack('smaller', { going, undone }));
  await act(async () => offers[0].undo());
  expect(undone).toHaveBeenCalledOnce();
  expect(going).not.toHaveBeenCalled();
});

it('once sent its words go, read as they are when it goes', async () => {
  const { stub, v } = await screen();
  let words = 'smaller';
  await act(async () => {
    v.get().sendBack('smaller', { note: () => words });
    words = 'smaller, and blue';
  });
  await act(async () => leave());
  await until(() => stub.count('task.redo') === 1 && !v.get().keptNote('back'), 'the send back');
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

it('an Approve takes words, given back by an Undo and apart from a Send back’s; a plain one sends none', async () => {
  const { stub, v } = await screen();
  await act(async () => v.get().approveWith('good'));
  await act(async () => offers[0].undo());
  expect(v.get().keptNote('approve')).toBe('good');
  expect(v.get().keptNote('back')).toBeUndefined();
  await act(async () => v.get().approveWith('good'));
  await act(async () => leave());
  await until(() => stub.count('task.ok') === 1 && !v.get().keptNote('approve'), 'the approve');
  await act(async () => v.get().approve());
  await act(async () => leave());
  await until(() => stub.count('task.ok') === 2, 'the plain approve');
  const [withNote, plain] = stub.calls.filter((c) => c.method === 'task.ok').map((c) => c.params);
  expect(withNote).toMatchObject({ task: 7, ready: 3, note: 'good' });
  expect(plain).not.toHaveProperty('note');
});

it('a Send back that went drops the words of an Approve taken back before it', async () => {
  const { stub, v } = await screen();
  await act(async () => v.get().approveWith('good'));
  await act(async () => offers[0].undo());
  await act(async () => v.get().sendBack('smaller'));
  await act(async () => leave());
  await until(() => stub.count('task.redo') === 1 && v.get().keptNote('approve') === undefined, 'the send back');
});

it('an Approve with words says once whether they went: not after an Undo or a refusal', async () => {
  let no = true;
  const { v } = await screen((m) => {
    if (m === 'task.ok' && no) throw refuse('a newer result came');
    return {};
  });
  const undone = vi.fn();
  const sent = vi.fn();
  const going = vi.fn();
  await act(async () => v.get().approveWith('good', { going, undone, sent }));
  await act(async () => offers[0].undo());
  expect(undone).toHaveBeenCalledOnce();
  await act(async () => v.get().approveWith('good', { going, undone, sent }));
  await act(async () => leave());
  await until(() => undone.mock.calls.length === 2, 'the refusal');
  expect(going).toHaveBeenCalledOnce(); // its time to undo was over before the no
  no = false;
  await act(async () => v.get().approveWith('good', { going, undone, sent }));
  await act(async () => leave());
  await until(() => sent.mock.calls.length, 'the approve');
  expect(undone).toHaveBeenCalledTimes(2);
  expect(undone.mock.calls).toEqual([[], [expect.objectContaining({ code: 'refused' })]]); // the error, and none for an Undo
});
