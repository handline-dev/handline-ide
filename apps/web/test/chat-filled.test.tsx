import { act, useRef } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, test, vi } from 'vitest';
import { useFilled } from '#src/chat/useFilled.ts';

function open(agent: string, size: { scrollHeight: number; clientHeight: number }) {
  const chat = { hasOlder: true, loadingOlder: false, olderFailed: false, loadOlder: vi.fn() };
  let shown = false;
  function Probe() {
    const stream = useRef<HTMLDivElement | null>(null);
    shown = useFilled({ agent, chat, stream, drawn: true });
    return (
      <div
        ref={(el) => {
          if (el) Object.defineProperties(el, { scrollHeight: { value: size.scrollHeight }, clientHeight: { value: size.clientHeight } });
          stream.current = el;
        }}
      />
    );
  }
  const root = createRoot(document.createElement('div'));
  act(() => root.render(<Probe />));
  act(() => root.render(<Probe />));
  return { chat, shown: () => shown };
}

test('a chat taller than its view at scrollTop 0 shows without asking for an older page', () => {
  const { chat, shown } = open('long', { scrollHeight: 2400, clientHeight: 600 });
  expect(chat.loadOlder).not.toHaveBeenCalled();
  expect(shown()).toBe(true);
});

test('a chat as tall as its view, with older lines left, asks for an older page first', () => {
  const { chat, shown } = open('short', { scrollHeight: 600, clientHeight: 600 });
  expect(chat.loadOlder).toHaveBeenCalled();
  expect(shown()).toBe(false);
});
