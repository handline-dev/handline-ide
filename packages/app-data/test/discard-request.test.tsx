import { afterEach, expect, test } from 'vitest';
import { discardQuestion, useDiscardQuestion } from '#src/discard-request.ts';
import { mount, openStore, probe, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

const title = (requests: number, open: number) => discardQuestion({ requests, open, working: [] })?.title;
const line = (...working: string[]) => discardQuestion({ requests: 1, open: 5, working })?.line;

test('it counts the open tasks that go with one request or several, and asks nothing with none', () => {
  expect(title(1, 0)).toBeUndefined();
  expect(title(1, 1)).toBe('Discard this request and its open task?');
  expect(title(1, 4)).toBe('Discard this request and its 4 open tasks?');
  expect(title(3, 0)).toBeUndefined();
  expect(title(3, 1)).toBe('Discard 3 requests and their open task?');
  expect(title(3, 4)).toBe('Discard 3 requests and their 4 open tasks?');
});

test('the line names one or two agents at work, and counts more', () => {
  expect(line()).toBe('');
  expect(line('ada')).toBe('ada is working on one now');
  expect(line('ada', 'ada')).toBe('ada is working on 2 now');
  expect(line('ada', 'bo')).toBe('ada and bo are working on 2 now');
  expect(line('ada', 'bo', 'cy')).toBe('3 agents are working on them now');
});

test('it counts all open work of the requests, drafts too, and names who works on it now', async () => {
  const open = [
    { id: 1, request: 1 },
    { id: 2, request: 1, acting: 'a1' },
    { id: 3, request: 1 },
    { id: 9, request: 8 },
  ];
  // Another person's request: not in this person's list of those in progress.
  const theirs = [
    { id: 7, request: 6, state: 'doing', acting: 'a1' },
    { id: 8, request: 6, state: 'doing', acting: 'p2' },
  ];
  const client = stubClient((method, params) => {
    if (method === 'agents.list') return { agents: [{ key: 'a1', name: 'ada', workspace: 'w1' }] };
    if (method === 'people.list') return { people: [] };
    if (method === 'workspaces.list') return { workspaces: [] };
    if (method === 'requests.view') {
      const running = [1, 2].map((task) => ({ task, title: '', agent: 'a1' }));
      return { turn: [], counts: { turn: 0 }, in_progress: [{ task: 1, running, stopped: [], next: null }] };
    }
    if (method !== 'tasks.list') return {};
    if (params.request === 6) return { items: params.state === 'open' ? theirs : [] };
    if (params.request !== 1) return { items: [{ id: 5, request: 5 }].filter(() => params.state === 'open') };
    return { items: params.state === 'draft' ? [{ id: 4, request: 1 }] : open };
  });
  let named = '';
  const h = probe(() => ({ ask: useDiscardQuestion() }));
  await mount(await openStore(client), h.node);
  await until(() => {
    void h
      .get()
      .ask([1])
      .then((q) => (named = q?.line ?? ''));
    return named === 'ada is working on one now';
  }, 'the names');
  expect((await h.get().ask([1]))?.title).toBe('Discard this request and its 3 open tasks?');
  expect((await h.get().ask([1, 5]))?.title).toBe('Discard 2 requests and their 3 open tasks?');
  expect(await h.get().ask([6])).toEqual({ title: 'Discard this request and its 2 open tasks?', line: 'ada is working on one now' });
  expect(await h.get().ask([5])).toBeNull();
});
