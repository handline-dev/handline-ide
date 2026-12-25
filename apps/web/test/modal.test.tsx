import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type * as AppData from '@handline/app-data';
import type * as Modal from '#src/ui/modal.tsx';

vi.mock('@handline/app-data', async (orig) => ({
  ...(await orig<typeof AppData>()),
  useRead: () => ({ data: undefined }),
}));

const toast = vi.hoisted(() => vi.fn());
vi.mock('#src/ui/toast.tsx', async (orig) => ({ ...(await orig<object>()), toast }));

// The modal store is module state: a fresh module per test keeps tests apart.
let m: typeof Modal;
let root: Root;

beforeEach(async () => {
  vi.resetModules();
  toast.mockClear();
  m = await import('#src/ui/modal.tsx');
  const el = document.createElement('div');
  document.body.append(el);
  root = createRoot(el);
  await act(async () => root.render(<m.ModalHost />));
});

afterEach(async () => {
  await act(async () => root.unmount());
  document.body.innerHTML = '';
});

const flush = () => act(async () => new Promise((r) => setTimeout(r, 20)));
const dialogs = () => [...document.querySelectorAll('[role="dialog"], [role="alertdialog"]')];
const button = (text: string) => [...document.querySelectorAll('button')].reverse().find((b) => b.textContent === text)!;
const escape = () =>
  act(async () => {
    (document.activeElement ?? document.body).dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  });

describe('modal', () => {
  it('confirm resolves true on Confirm and false on Cancel', async () => {
    let p!: Promise<boolean>;
    await act(async () => void (p = m.confirm({ title: 'Sure' })));
    await flush();
    await act(async () => button('Confirm').click());
    expect(await p).toBe(true);

    await act(async () => void (p = m.confirm({ title: 'Sure' })));
    await flush();
    await act(async () => button('Cancel').click());
    expect(await p).toBe(false);
  });

  it('an alert closes with OK, where a confirm keeps Confirm', async () => {
    let p!: Promise<void>;
    await act(async () => void (p = m.alert({ title: 'Saved' })));
    await flush();
    await act(async () => button('OK').click());
    await p;
    expect(dialogs()).toHaveLength(0);
  });

  it('confirm with a call stays open, its button busy, until the call answers; a refusal is a card in it', async () => {
    let fail!: (e: Error) => void;
    let p!: Promise<boolean>;
    await act(async () => void (p = m.confirm({ title: 'Sure', run: () => new Promise((_, j) => (fail = j)) })));
    await flush();
    await act(async () => button('Confirm').click());
    const ok = [...document.querySelectorAll('button')].find((b) => b.getAttribute('aria-busy') === 'true');
    expect(ok?.disabled).toBe(true);
    expect(dialogs()).toHaveLength(1);
    await act(async () => fail(new Error('no')));
    await flush();
    expect(dialogs()).toHaveLength(1);
    expect(toast).not.toHaveBeenCalled();
    expect(document.querySelector('[role=alert]')?.textContent).toContain('no');
    await act(async () => button('Cancel').click());
    expect(await p).toBe(false);
  });

  it('prompt with a call keeps its button busy until the call answers, and a refusal is a card in it', async () => {
    let fail!: (e: Error) => void;
    const sent: string[] = [];
    let p!: Promise<string | undefined>;
    await act(
      async () =>
        void (p = m.prompt({
          title: 'Rename',
          initial: 'lead',
          submitText: 'Rename',
          run: (v) => {
            sent.push(v);
            return new Promise((_, j) => (fail = j));
          },
        })),
    );
    await flush();
    const input = document.querySelector('input')!;
    const type = (text: string) =>
      act(async () => {
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, text);
        input.dispatchEvent(new Event('input', { bubbles: true }));
      });
    const enter = () => act(async () => void input.form!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true })));
    // The name it has, or none, is nothing to send, by the button or by Enter.
    for (const same of ['lead', ' ']) {
      await type(same);
      expect(button('Rename').disabled).toBe(true);
      await enter();
    }
    expect(sent).toEqual([]);
    await type('captain');
    await act(async () => button('Rename').click());
    expect(sent).toEqual(['captain']);
    expect(button('Rename').getAttribute('aria-busy')).toBe('true');
    await act(async () => fail(new Error('taken')));
    await flush();
    expect(dialogs()).toHaveLength(1);
    expect(toast).not.toHaveBeenCalled();
    expect(document.querySelector('[role=alert]')?.textContent).toContain('taken');
    await act(async () => (document.querySelector('button[aria-label="Close"]') as HTMLButtonElement).click());
    expect(await p).toBeUndefined();
  });

  it('Escape resolves undefined', async () => {
    let p!: Promise<string | undefined>;
    await act(async () => void (p = m.openModal<string>(() => <m.ModalFrame title="T" />)));
    await flush();
    await escape();
    expect(await p).toBeUndefined();
  });

  it('canClose false keeps the modal open', async () => {
    let settled = false;
    await act(async () => void m.openModal(() => <m.ModalFrame title="T" />, { canClose: () => false }).then(() => (settled = true)));
    await flush();
    await escape();
    await flush();
    expect(settled).toBe(false);
    expect(dialogs()).toHaveLength(1);
  });

  it('a second close while the guard is asking shows the guard once', async () => {
    const guard = vi.fn(() => new Promise<boolean>((r) => setTimeout(() => r(true), 30)));
    let close!: Modal.Close<string>;
    let p!: Promise<string | undefined>;
    await act(
      async () =>
        void (p = m.openModal<string>(
          (c) => {
            close = c;
            return <m.ModalFrame title="T" />;
          },
          { canClose: guard },
        )),
    );
    await flush();
    await act(async () => {
      close();
      close();
    });
    expect(await p).toBeUndefined();
    expect(guard).toHaveBeenCalledTimes(1);
  });

  it('abort closes it and the listener is removed on close', async () => {
    const ac = new AbortController();
    const remove = vi.spyOn(ac.signal, 'removeEventListener');
    let p!: Promise<unknown>;
    await act(async () => void (p = m.openModal(() => <m.ModalFrame title="T" />, { signal: ac.signal })));
    await flush();
    await act(async () => ac.abort());
    expect(await p).toBeUndefined();
    expect(remove).toHaveBeenCalledWith('abort', expect.any(Function));
  });

  it('a modal opened after an await draws in the scope named, not the one pressed last', async () => {
    const drawn: string[] = [];
    m.scopeModals((scope, node) => {
      drawn.push(scope);
      return node;
    });
    m.pressedIn('cluster-a');
    const named = m.pressedScope();
    m.pressedIn('');
    await act(async () => void m.openModal(() => <m.ModalFrame title="T" />, { scope: named }));
    await flush();
    expect(drawn.at(-1)).toBe('cluster-a');
  });

  it('stacked: Escape closes only the top modal', async () => {
    let settledA = false;
    let b!: Promise<unknown>;
    await act(async () => void m.openModal(() => <m.ModalFrame title="A" />).then(() => (settledA = true)));
    await flush();
    await act(async () => void (b = m.openModal(() => <m.ModalFrame title="B" />)));
    await flush();
    await escape();
    expect(await b).toBeUndefined();
    await flush();
    expect(settledA).toBe(false);
  });

  it('warns when no ModalHost is mounted', async () => {
    await act(async () => root.unmount());
    const err = vi.spyOn(console, 'error').mockImplementation(() => {});
    void m.openModal(() => null);
    expect(err).toHaveBeenCalledWith(expect.stringContaining('no <ModalHost />'));
    err.mockRestore();
    root = createRoot(document.createElement('div')); // afterEach unmounts it
  });
});
