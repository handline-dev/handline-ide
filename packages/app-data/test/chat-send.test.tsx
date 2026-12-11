// Sending in a chat against the fake daemon: the row shows at once, the daemon's row replaces it, a refusal stays as a failed row.
import { act } from 'react';
import { afterEach, describe, expect, it } from 'vitest';
import { setup } from '@handline/fake-daemon/helpers';
import { Store } from '@handline/app-core/shared';
import { useChat, useChatActions } from '#src/index.ts';
import { mount, probe, sleep, unmount, until } from '#test/harness.tsx';

afterEach(unmount);
const ARCH = 'handline.architect'; // local-ref-ok: the fake daemon's seeded agent

async function connected() {
  const s = setup();
  const store = new Store(s.client);
  await store.start();
  return { ...s, store };
}

describe('chat send, against the fake daemon', () => {
  const view = () => probe(() => ({ chat: useChat(ARCH), act: useChatActions(ARCH) }));
  const mine = (c: { messages: { body: string; id: number; state: string; sending_reason: string | null }[] }, body: string) =>
    c.messages.filter((m) => m.body === body);

  it("shows the row at once, then the daemon's row replaces it: one row, a real id", async () => {
    const { store, daemon } = await connected();
    const v = view();
    await mount(store, v.node);
    await until(() => v.get().chat.status === 'ready', 'the conversation');
    daemon.knobs.latency(400);
    act(() => v.get().act.send('hello there'));
    await until(() => mine(v.get().chat, 'hello there').length === 1, 'the row before the daemon answers');
    expect(mine(v.get().chat, 'hello there')[0].id).toBeLessThan(0);
    await until(() => mine(v.get().chat, 'hello there')[0].id > 0, "the daemon's number");
    await sleep(30);
    expect(mine(v.get().chat, 'hello there')).toHaveLength(1);
  });

  it('a refused send stays as a failed row with its text and the reason; Retry sends it again, Discard drops it', async () => {
    const { store, daemon } = await connected();
    const v = view();
    await mount(store, v.node);
    await until(() => v.get().chat.status === 'ready', 'the conversation');
    daemon.knobs.refuse({ method: 'chat.send', gate: 'state', reason: 'the agent is parked', hint: 'hl wake' });
    act(() => v.get().act.send('keep me'));
    await until(() => mine(v.get().chat, 'keep me')[0]?.state === 'failed', 'the failed row');
    const row = mine(v.get().chat, 'keep me')[0];
    expect(row.sending_reason).toBe('the agent is parked (hl wake)');
    expect(store.error).toBe("Couldn't send: the agent is parked");
    daemon.knobs.clear();
    act(() => v.get().act.retry(row.id));
    await until(() => mine(v.get().chat, 'keep me').length === 1 && mine(v.get().chat, 'keep me')[0].id > 0, 'the retried row, numbered');
    daemon.knobs.refuse({ method: 'chat.send', gate: 'state', reason: 'no', hint: undefined, times: 1 });
    act(() => v.get().act.send('drop me'));
    await until(() => mine(v.get().chat, 'drop me')[0]?.state === 'failed', 'the second failure');
    act(() => v.get().act.discard(mine(v.get().chat, 'drop me')[0].id));
    await until(() => mine(v.get().chat, 'drop me').length === 0, 'the discard');
  });

  it("the daemon's event for the message arrives before the reply and replaces the optimistic row, leaving one", async () => {
    const { store, daemon } = await connected();
    const v = view();
    await mount(store, v.node);
    await until(() => v.get().chat.status === 'ready', 'the conversation');
    act(() => v.get().act.send('race'));
    await until(() => mine(v.get().chat, 'race').length === 1 && mine(v.get().chat, 'race')[0].id > 0, 'one real row');
    daemon.settle();
    await until(() => mine(v.get().chat, 'race')[0].state === 'delivered', 'the later events');
    expect(mine(v.get().chat, 'race')).toHaveLength(1);
  });
});
