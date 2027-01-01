import { act } from 'react';
import { afterEach, beforeEach, expect, it } from 'vitest';
import { useChat, useChatReadMarks, useUnreadStart } from '#src/index.ts';
import { mount, openStore, probe, stubClient, unmount, until } from '#test/harness.tsx';

const A = 'team.a';
const at = (seconds: number) => new Date(Date.now() + seconds * 1000).toISOString();
/** A message sent `ago` seconds ago. */
const line = (id: number, ago = 60) => ({ id, from: A, to: 'human', body: `m${id}`, at: at(-ago), state: 'done', tasks: [] });
type Line = ReturnType<typeof line>;

let seen = 0;
let pages: Line[][] = [];
/** What a read of the newest page waits for. */
let held: Promise<void> | undefined;
/** Pages newest first, as chat.page gives them; `before` is the index of the next. */
function daemon() {
  return stubClient(async (method, params) => {
    if (method === 'agents.list') return { agents: [{ key: A, name: 'a', founder_seen: seen, founder_unread: 0 }], cursor: 1 };
    if (method === 'chat.page') {
      const i = Number(params.before ?? 0);
      if (!i) await held;
      const more = i + 1 < pages.length;
      const working = { turn_running: false };
      return { messages: pages[i], items: [], tasks: [], working, more, before: more ? String(i + 1) : null, from: `t${i}`, cursor: 1 };
    }
    if (method === 'inbox.list') return { items: [] };
    return {};
  });
}
let count = 0;
beforeEach(() => {
  count = 0;
});
afterEach(unmount);

async function open(stub = daemon()) {
  const v = probe(() => {
    const chat = useChat(A);
    useChatReadMarks(A, chat);
    return { chat, ...useUnreadStart(A, chat, count) };
  });
  const store = openStore(stub);
  await mount(store, v.node);
  await until(() => v.get().chat.status === 'ready', 'the chat');
  const hear = (m: Line, cursor: number) =>
    act(async () => {
      stub.emit({ type: 'chat.line', topic: 'chat', agent: A, cursor, data: { message: m } });
      await new Promise((r) => setTimeout(r, 40));
    });
  return { v, stub, store, hear };
}

it('starts at the first message past the read point', async () => {
  seen = 3;
  pages = [[line(2), line(3), line(4), line(5)]];
  const { v } = await open();
  await until(() => v.get().start === 4, 'the line');
});

it('does not show an error when automatic read marks fail', async () => {
  seen = 0;
  pages = [[line(4)]];
  const stub = stubClient((method) => {
    if (method === 'agents.list') return { agents: [{ key: A, founder_seen: 0 }], cursor: 1 };
    if (method === 'chat.page') return { messages: pages[0], items: [], tasks: [], working: {}, more: false, from: 't0', cursor: 1 };
    if (method === 'inbox.list') return { items: [{ id: 5, agent: A, kind: 'say', read: false }] };
    if (method === 'chat.seen' || method === 'inbox.mark_read') throw new Error('read failed');
    return {};
  });
  const { store } = await open(stub);
  await until(() => stub.count('chat.seen') > 0 && stub.count('inbox.mark_read') > 0, 'both read marks');
  await act(async () => new Promise((resolve) => setTimeout(resolve, 40)));
  expect(store.error).toBeNull();
});

it('a message sent before the chat opened but heard after is unread; one sent while it is open is not', async () => {
  seen = 3;
  pages = [[line(2), line(3)]];
  const { v, hear } = await open();
  await hear(line(4, -30), 2);
  expect(v.get().start).toBe(null);
  await hear(line(5, 30), 3);
  expect(v.get().start).toBe(5);
  await hear(line(6, 20), 4);
  expect(v.get().start).toBe(5);
});

it('tells of each unread message that comes in after the first, not of one sent while the chat is open', async () => {
  seen = 3;
  pages = [[line(2), line(3)]];
  const { v, hear } = await open();
  await hear(line(4, 30), 2);
  await hear(line(5, 29), 3);
  expect(v.get()).toMatchObject({ start: 4, last: 5 });
  await hear(line(6, -30), 4);
  expect(v.get()).toMatchObject({ start: 4, last: 5 });
});

it('reads older pages until the first unread message is in', async () => {
  seen = 3;
  pages = [
    [line(8), line(9)],
    [line(6), line(7)],
    [line(3), line(4)],
    [line(1), line(2)],
  ];
  const { v, stub } = await open();
  await until(() => v.get().start === 4, 'the line');
  expect(stub.count('chat.page')).toBe(3);
});

it('reads the older pages also when the chat is being read again as it opens', async () => {
  seen = 3;
  pages = [
    [line(8), line(9)],
    [line(3), line(4)],
  ];
  const stub = daemon();
  const { v, hear } = await open(stub);
  await until(() => v.get().start === 4, 'the line');
  // The next visit begins while the first page is on its way again, and that read brings nothing new.
  seen = 4;
  pages = [
    [line(8), line(9)],
    [line(4), line(5)],
  ];
  let release = () => {};
  held = new Promise((r) => (release = r));
  await act(async () => stub.reconnect());
  await until(() => stub.count('agents.list') === 2, 'the read point');
  count = 1;
  await hear({ ...line(10), from: 'human', to: A }, 2);
  held = undefined;
  await act(async () => release());
  await until(() => v.get().start === 5, 'the second line');
});

it('a return to the app moves the line only when something came meanwhile', async () => {
  seen = 3;
  pages = [[line(3), line(4)]];
  const { v, stub, hear } = await open();
  await until(() => v.get().start === 4, 'the line');
  seen = 4;
  await act(async () => stub.gap());
  await until(() => stub.count('agents.list') === 2, 'the read point');
  count = 1;
  await act(async () => v.get().chat.refetch());
  expect(v.get().start).toBe(4);
  await hear(line(5), 3);
  expect(v.get().start).toBe(5);
});
