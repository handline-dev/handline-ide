import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Attachments } from '#src/chat/attachments.tsx';
import { Composer } from '#src/chat/Composer.tsx';
import { Undo2 } from 'lucide-react';

vi.mock('@handline/app-data', async (real) => ({
  ...(await real<object>()),
  useAgents: () => ({ data: { agents: [] } }),
  useNameOf: () => (k: string) => k,
  useTagOf: () => (k: string) => k,
  useOwnerOf: () => (k: string) => k,
  useUploadImage: () => async () => ({ id: 'x' }),
  useDirectory: () => ({ agents: [], people: [], workspaces: [] }),
}));

const told = vi.hoisted(() => vi.fn());
vi.mock('#src/ui/toast.tsx', async (real) => ({ ...(await real<object>()), toast: told }));

let root: Root;
let el: HTMLDivElement;
beforeEach(() => {
  el = document.createElement('div');
  document.body.append(el);
  root = createRoot(el);
});
afterEach(() => {
  act(() => root.unmount());
  el.remove();
});

const attach = (over: Partial<Attachments> = {}) =>
  ({
    ids: [],
    sendable: true,
    uploads: [],
    folders: [],
    marked: { box: 'a', list: [], count: 0 },
    add() {},
    clear() {},
    remove() {},
    ...over,
  }) as unknown as Attachments;

function box(draft: string, over: { attach?: Attachments; locked?: boolean } = {}) {
  const on = { send: vi.fn(), empty: vi.fn(), draft: vi.fn() };
  act(() =>
    root.render(
      <Composer
        agent="task:1"
        draft={draft}
        setDraft={on.draft}
        attach={over.attach ?? attach()}
        locked={over.locked}
        onSend={on.send}
        sendLabel="Answer"
        onEmpty={{ label: 'Give back', icon: Undo2, run: on.empty }}
      />,
    ),
  );
  const send = el.querySelector<HTMLButtonElement>('button[type=submit]')!;
  return { on, send };
}

it('empty, the send button is the empty action and runs it; written, it is the label and sends', () => {
  const empty = box('');
  expect(empty.send.textContent).toBe('Give back');
  act(() => empty.send.click());
  expect(empty.on.empty).toHaveBeenCalledTimes(1);
  const written = box('B) one line');
  expect(written.send.textContent).toBe('Answer');
  act(() => written.send.click());
  expect(written.on.send).toHaveBeenCalledWith('B) one line', []);
  expect(written.on.empty).not.toHaveBeenCalled();
});

it('Enter and Cmd+Enter in an empty box do nothing: the empty action is its button alone', () => {
  const { on } = box('');
  for (const metaKey of [false, true])
    act(
      () =>
        void el
          .querySelector('textarea')!
          .dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', metaKey, bubbles: true, cancelable: true })),
    );
  expect(on.empty).not.toHaveBeenCalled();
  expect(on.send).not.toHaveBeenCalled();
});

it('a picture still going up, or a locked box, is not empty: nothing is given back', () => {
  const going = box('', { attach: attach({ sendable: false }) });
  expect(going.send.textContent).toBe('Answer');
  expect(going.send.disabled).toBe(true);
  const locked = box('', { locked: true });
  expect(locked.send.disabled).toBe(true);
  act(() => locked.send.click());
  expect(locked.on.empty).not.toHaveBeenCalled();
});

it('over the limit, send says so and keeps the words and the files; at the limit it goes', () => {
  const clear = vi.fn();
  const over = box('look', { attach: attach({ ids: ['a'], over: true, clear }) });
  expect(over.send.disabled).toBe(false);
  act(() => over.send.click());
  expect(told).toHaveBeenCalledWith('20 files at most', { tone: 'warning' });
  expect(over.on.send).not.toHaveBeenCalled();
  expect(over.on.draft).not.toHaveBeenCalled();
  expect(clear).not.toHaveBeenCalled();
  const fits = box('look', { attach: attach({ ids: ['a'], over: false, clear }) });
  act(() => fits.send.click());
  expect(fits.on.send).toHaveBeenCalledWith('look', ['a']);
  expect(clear).toHaveBeenCalledTimes(1);
});
