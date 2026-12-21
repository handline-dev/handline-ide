import { afterEach, expect, it, vi } from 'vitest';
import { askFocus, takesFocus } from '#src/chat/focusAsked.ts';

const boxFor = (agent: string) => {
  const el = document.createElement('textarea');
  document.body.append(el);
  return { el, stop: takesFocus(agent, el) };
};
afterEach(() => document.body.replaceChildren());

it("puts the cursor in the agent's newest box that can take it", () => {
  const older = boxFor('a');
  const newer = boxFor('a');
  const other = boxFor('b');
  askFocus('a');
  expect(document.activeElement).toBe(newer.el);
  other.el.focus();
  newer.el.disabled = true;
  askFocus('a');
  expect(document.activeElement).toBe(older.el);
  [older, newer, other].forEach((b) => b.stop());
});

it('waits for the next box drawn when none is there, once', () => {
  const gone = boxFor('c');
  gone.stop();
  askFocus('c');
  expect(document.activeElement).not.toBe(gone.el);
  const next = boxFor('c');
  expect(document.activeElement).toBe(next.el);
  next.el.blur();
  boxFor('c');
  expect(document.activeElement).toBe(document.body);
});

it('keeps the cursor in the box in use, or gives it to the one where the files were let go', () => {
  const older = boxFor('d');
  const newer = boxFor('d');
  older.el.focus();
  askFocus('d');
  expect(document.activeElement).toBe(older.el);
  askFocus('d', newer.el);
  expect(document.activeElement).toBe(newer.el);
  [older, newer].forEach((b) => b.stop());
});

it('drops an ask no box took in time', () => {
  vi.useFakeTimers();
  askFocus('e');
  vi.advanceTimersByTime(11_000);
  boxFor('e');
  expect(document.activeElement).toBe(document.body);
  vi.useRealTimers();
});
