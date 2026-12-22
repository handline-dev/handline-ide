import { expect, it } from 'vitest';
import { terminalKey } from '#src/terminal/keys.ts';

it('keeps typed text intact and translates the terminal accessory keys', () => {
  expect(terminalKey({ text: '한글 Enter' })).toBe('한글 Enter');
  expect(
    (['Enter', 'Escape', 'Tab', 'Backspace', 'ArrowUp', 'ArrowDown', 'ArrowRight', 'ArrowLeft'] as const).map((key) =>
      terminalKey({ key }),
    ),
  ).toEqual(['\r', '\x1b', '\t', '\x7f', '\x1b[A', '\x1b[B', '\x1b[C', '\x1b[D']);
});

it('encodes control characters and rejects a key that has no control code', () => {
  expect(['c', 'D', 'z', '[', '?'].map((control) => terminalKey({ control }))).toEqual(['\x03', '\x04', '\x1a', '\x1b', '\x7f']);
  expect(() => terminalKey({ control: 'ArrowUp' })).toThrow(RangeError);
});
