import { act, useState } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Attachments } from '#src/chat/attachments.tsx';
import { Composer } from '#src/chat/Composer.tsx';
import { Store } from '@handline/app-core/shared';
import { DaemonProvider } from '@handline/app-react';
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
const drawn = vi.hoisted(() => vi.fn());
vi.mock('#src/chat/marked.tsx', async (real) => ({ ...(await real<object>()), useBakeMarked: () => drawn }));
const failed = vi.hoisted(() => vi.fn());
vi.mock('#src/ui/toastFailed.ts', () => ({ toastFailed: failed }));

let root: Root;
let el: HTMLDivElement;
let store: Store;
beforeEach(() => {
  el = document.createElement('div');
  document.body.append(el);
  root = createRoot(el);
  store = new Store({} as never);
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
      <DaemonProvider store={store} connect={false}>
        <Composer
          agent="task:1"
          draft={draft}
          setDraft={on.draft}
          attach={over.attach ?? attach()}
          locked={over.locked}
          onSend={on.send}
          sendLabel="Answer"
          onEmpty={{ label: 'Give back', icon: Undo2, run: on.empty }}
        />
      </DaemonProvider>,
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

function drawingBox() {
  let finish!: (result: { text: string; ids: string[] }) => void;
  let refuse!: (error: Error) => void;
  drawn.mockReturnValueOnce(
    new Promise((resolve, reject) => {
      finish = resolve;
      refuse = reject;
    }),
  );
  const sent = vi.fn();
  const gone = vi.fn();
  const clear = vi.fn();
  const now = {} as { files: string[]; addNext: () => void };
  function Probe() {
    const [draft, setDraft] = useState('First draft');
    const [files, setFiles] = useState(['old-file']);
    const [marked, setMarked] = useState(true);
    Object.assign(now, {
      files,
      addNext: () => {
        setDraft('Next draft');
        setFiles((current) => [...current, 'next-file']);
      },
    });
    const takeOut = () => {
      setFiles([]);
      setMarked(false);
      return {
        gone,
        back: () => {
          setFiles((current) => [...files, ...current]);
          setMarked(true);
        },
      };
    };
    const pictures = marked ? [{ key: 1, name: 'marked.png', source: new Blob(), url: 'blob:one', marks: [] }] : [];
    const attachments = attach({ ids: files, marked: { ...attach().marked, list: pictures }, takeOut, clear });
    const props = { agent: 'agent', draft, setDraft, attach: attachments, onSend: sent };
    return (
      <>
        <Composer {...props} />
        <Composer {...props} />
      </>
    );
  }
  act(() =>
    root.render(
      <DaemonProvider store={store} connect={false}>
        <Probe />
      </DaemonProvider>,
    ),
  );
  const [send, beside] = el.querySelectorAll<HTMLButtonElement>('button[type=submit]');
  const text = el.querySelector<HTMLTextAreaElement>('textarea')!;
  act(() => send.click());
  expect(text.value).toBe('');
  expect(text.readOnly).toBe(false);
  act(() => now.addNext());
  expect(send.disabled).toBe(true);
  expect(beside.disabled).toBe(true);
  act(() => beside.click());
  expect(sent).not.toHaveBeenCalled();
  return { finish, refuse, sent, gone, clear, now, text };
}

it('sends only the original attachments and words once the marked pictures are ready', async () => {
  const { finish, sent, gone, clear, now, text } = drawingBox();
  await act(async () => finish({ text: 'First draft with marks', ids: ['marked'] }));
  expect(sent).toHaveBeenCalledExactlyOnceWith('First draft with marks', ['marked', 'old-file']);
  expect(gone).toHaveBeenCalledOnce();
  expect(clear).not.toHaveBeenCalled();
  expect(now.files).toEqual(['next-file']);
  expect(text.value).toBe('Next draft');
});

it('restores the original attachments and words ahead of the new draft when drawing fails', async () => {
  const { refuse, sent, gone, clear, now, text } = drawingBox();
  const error = new Error('Could not draw');
  await act(async () => refuse(error));
  expect(failed).toHaveBeenCalledWith('The marked pictures did not go', error);
  expect(sent).not.toHaveBeenCalled();
  expect(gone).not.toHaveBeenCalled();
  expect(clear).not.toHaveBeenCalled();
  expect(now.files).toEqual(['old-file', 'next-file']);
  expect(text.value).toBe('First draft\nNext draft');
});
