import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('#src/ui/keys.ts', async (real) => ({ ...(await real<object>()), MAC: true }));
const { useKeyHints } = await import('#src/ui/keyHints.ts');
const { take, TYPED, WINDOW } = await import('#src/ui/windows.ts');

const key = (type: 'keydown' | 'keyup', name: string, held: KeyboardEventInit = {}) =>
  act(() => void window.dispatchEvent(new KeyboardEvent(type, { key: name, ...held })));
const wait = (ms: number) => act(() => void vi.advanceTimersByTime(ms));

let root: Root;
const drawn = document.createElement('div');
const Shown = () => useKeyHints() ?? 'none';

describe('the keys shown while Cmd is held', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    root = createRoot(drawn);
    act(() => root.render(<Shown />));
  });
  afterEach(() => {
    act(() => root.unmount());
    vi.useRealTimers();
  });

  it('stay when Option is added, and go back as it is let go', () => {
    key('keydown', 'Meta', { metaKey: true });
    wait(500);
    expect(drawn.textContent).toBe('mod');
    key('keydown', 'Alt', { metaKey: true, altKey: true });
    expect(drawn.textContent).toBe('both');
    key('keyup', 'Alt', { metaKey: true });
    expect(drawn.textContent).toBe('mod');
    key('keyup', 'Meta');
    expect(drawn.textContent).toBe('none');
  });

  it('show after a hold begun with both, and hide on another key', () => {
    key('keydown', 'Alt', { altKey: true });
    wait(500);
    expect(drawn.textContent).toBe('none');
    key('keydown', 'Meta', { metaKey: true, altKey: true });
    wait(500);
    expect(drawn.textContent).toBe('both');
    key('keydown', '™', { code: 'Digit2', metaKey: true, altKey: true });
    expect(drawn.textContent).toBe('none');
  });
});

describe('a window given the keys', () => {
  const pane = (html: string) => {
    const el = document.createElement('section');
    el.setAttribute(WINDOW, '');
    el.tabIndex = -1;
    el.innerHTML = html;
    document.body.append(el);
    // No layout here: every element is on screen.
    for (const x of [el, ...el.querySelectorAll('*')]) Object.assign(x, { getClientRects: () => [{}], checkVisibility: () => true });
    return el;
  };
  afterEach(() => document.body.replaceChildren());

  it('puts the cursor in the field it is typed in', () => {
    const chat = pane(`<input><div ${TYPED}><textarea></textarea></div>`);
    take(chat);
    expect(document.activeElement).toBe(chat.querySelector('textarea'));
  });

  it('passes over the terminal of a command inside a chat', () => {
    const chat = pane(`<div class="xterm"><textarea></textarea></div><div ${TYPED}><textarea id="box"></textarea></div>`);
    take(chat);
    expect(document.activeElement?.id).toBe('box');
  });

  it('puts it in a web page, not in the address', () => {
    const web = pane(`<input aria-label="Address"><textarea ${TYPED}></textarea>`);
    take(web);
    expect(document.activeElement).toBe(web.querySelector('textarea'));
  });

  it('holds them itself where its letter keys act', () => {
    const task = pane('<button data-shortcut="task.approve">Approve</button><textarea></textarea>');
    take(task);
    expect(document.activeElement).toBe(task);
  });
});
