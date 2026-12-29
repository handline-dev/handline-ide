import { act } from 'react';
import { afterEach, expect, it } from 'vitest';
import { Store } from '@handline/app-core/shared';
import { setup } from '@handline/fake-daemon/helpers';
import { useChat, useOfflineCopy, useOfflineDoor } from '#src/index.ts';
import { heldNewer, pageOfCopy, withCopy } from '#src/offline/page.ts';
import { mount, probe, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

const AGENT = 'handline.term-build'; // a fixture agent, local-ref-ok

/** A row numbered `seq`, written at second 100 + seq. */
const row = (seq: number, kind: string, body: object) => ({ id: seq, seq, at: 100 + seq, kind, body: JSON.stringify(body) });

const COPY = {
  matched_at: '2026-01-01T00:00:00Z',
  behind_s: 0,
  says: [{ id: 7, ts: 100, from: 'p1', to: AGENT, body: 'go', state: 'done' }],
  transcript: [
    row(1, 'tool_use', { tool_use: { id: 'u', tool: 'Bash', input: { command: '\nls -l\npwd', description: 'List' } } }),
    row(2, 'tool_result', { tool_result: { tool_use_id: 'u', ok: false } }),
    row(3, 'text', { text: 'done' }),
    row(4, 'text', { text: 'a subagent', parent: 'u' }),
    row(5, 'thinking', { text: 'hm', parent: 'u' }),
  ],
};

it("reads the copy as a page: the daemon's item ids, a call with its result, no subagent's text", () => {
  const page = pageOfCopy(COPY);
  expect(page.messages).toMatchObject([{ id: 7, at: '1970-01-01T00:01:40Z', landing: 'delivered', kind: 'say' }]);
  expect(page.items).toEqual([
    { id: 101_300_001, at: '1970-01-01T00:01:41Z', kind: 'tool', tool: 'Bash', text: 'ls -l', description: 'List', failed: true },
    { id: 103_000_006, at: '1970-01-01T00:01:43Z', kind: 'reply', text: 'done' },
    { id: 105_300_005, at: '1970-01-01T00:01:45Z', kind: 'thinking', parent: 101_300_001 },
  ]);
});

it('adds the lines not held and never replaces a held one', () => {
  const page = pageOfCopy(COPY);
  const held = { pages: [{ ...page, messages: [{ ...page.messages[0], body: 'newer' }], items: [] }], pageParams: [undefined] };
  const [merged] = withCopy(held, page).pages;
  expect(merged.messages.map((m) => m.body)).toEqual(['newer']);
  expect(merged.items).toHaveLength(3);
});

it('tells which is newer by the lines, and leaves out what never reached the agent or its call', () => {
  const page = pageOfCopy(COPY);
  const pages = (p: typeof page) => ({ pages: [p], pageParams: [undefined] });
  expect(heldNewer(pages(page), page)).toBe(false);
  const later = { ...page.messages[0], id: 8, at: '1970-01-01T00:03:00Z' };
  expect(heldNewer(pages({ ...page, messages: [later] }), page)).toBe(true);
  const waiting = pages({ ...page, messages: [{ ...later, id: -1 }], items: [] });
  expect(heldNewer(waiting, page)).toBe(false);
  expect(withCopy(waiting, page).pages[0].items).toHaveLength(3);
  const said = { ...COPY.says[0], state: 'denied' };
  const orphan = row(9, 'thinking', { text: 'hm', parent: 'gone' });
  expect(pageOfCopy({ ...COPY, says: [said], transcript: [orphan] })).toMatchObject({ messages: [], items: [] });
});

it('shows the chat from the copy while the main computer is away, and reads it again when it is back', async () => {
  const { daemon, client } = setup();
  daemon.chat.send({ agent: AGENT, body: 'hi', request_id: 'r1' }, 'p1');
  const store = new Store(client);
  await store.start();
  daemon.offlineDoor.mainAway();
  const p = probe(() => ({ door: useOfflineDoor(), copy: useOfflineCopy(AGENT), chat: useChat(AGENT) }));
  await mount(store, p.node);
  await until(() => p.get().copy.status === 'copy', 'the copy');
  expect(p.get().door).toBe(true);
  expect(p.get().copy).toMatchObject({ newer: 'copy' });
  await until(() => p.get().chat.messages.length > 0, 'the lines');

  act(() => daemon.offlineDoor.mainBack());
  await until(() => !p.get().door && client.state === 'open', 'the daemon');
  expect(p.get().copy.status).toBe('off');
  client.close();
});

it('says none when this Mac may not answer from a copy', async () => {
  const { daemon, client } = setup();
  daemon.offlineDoor.mainAway({ copy: false });
  const store = new Store(client);
  const p = probe(() => useOfflineCopy(AGENT));
  await mount(store, p.node);
  await act(() => store.start().catch(() => {}));
  await until(() => p.get().status === 'none', 'the refusal');
  client.close();
});
