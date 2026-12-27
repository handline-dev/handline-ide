import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, expect, it } from 'vitest';
import { Quotable } from '#src/ui/Quotable.tsx';

let root: Root | undefined;
afterEach(() => {
  act(() => root?.unmount());
  document.body.innerHTML = '';
});

function mount() {
  const el = document.createElement('div');
  document.body.append(el);
  root = createRoot(el);
  act(() =>
    root!.render(
      <>
        <Quotable on onQuote={() => {}}>
          <p id="a">alpha words</p>
        </Quotable>
        <Quotable on onQuote={() => {}}>
          <p id="b">beta words</p>
        </Quotable>
        <input id="c" />
      </>,
    ),
  );
}
const buttons = () => document.querySelectorAll('[data-quote]').length;
const pick = (id: string) => {
  const node = document.getElementById(id)!;
  const range = document.createRange();
  range.selectNodeContents(node);
  range.getBoundingClientRect = () => new DOMRect(0, 0, 10, 10);
  const s = window.getSelection()!;
  s.removeAllRanges();
  s.addRange(range);
  act(() => {
    node.dispatchEvent(new MouseEvent('mouseup', { bubbles: true }));
  });
};
const changed = () => act(() => void document.dispatchEvent(new Event('selectionchange')));
const press = (el: Element) => act(() => void el.dispatchEvent(new Event('pointerdown', { bubbles: true })));

it('selecting in another message moves the one button', () => {
  mount();
  pick('a');
  expect(buttons()).toBe(1);
  pick('b');
  changed();
  expect(buttons()).toBe(1);
});

it('an emptied selection removes it', () => {
  mount();
  pick('a');
  window.getSelection()!.removeAllRanges();
  changed();
  expect(buttons()).toBe(0);
});

it('a press elsewhere removes it, a press on the button keeps it', () => {
  mount();
  pick('a');
  press(document.querySelector('[data-quote]')!);
  expect(buttons()).toBe(1);
  press(document.getElementById('c')!);
  expect(buttons()).toBe(0);
});
