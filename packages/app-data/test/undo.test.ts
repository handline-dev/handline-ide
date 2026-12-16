import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { undoable } from '#src/undo.ts';
import { leave, offers } from '#test/port.ts';

const press = () => {
  const ended = vi.fn();
  void undoable('Approved').then(ended);
  return ended;
};
beforeEach(() => void vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

it('goes when the time is over', async () => {
  const p = press();
  expect(offers).toMatchObject([{ label: 'Approved', ms: 5000 }]);
  await vi.advanceTimersByTimeAsync(4999);
  expect(p).not.toHaveBeenCalled();
  await vi.advanceTimersByTimeAsync(1);
  expect(p).toHaveBeenCalledExactlyOnceWith(true);
});

it('Undo takes it back, for an app that goes after too', async () => {
  const p = press();
  offers[0].undo();
  leave();
  await vi.advanceTimersByTimeAsync(9000);
  expect(p).toHaveBeenCalledExactlyOnceWith(false);
});

it('an app about to go sends all of it, with no timer waited for, and its offers go', async () => {
  const [a, b] = [press(), press()];
  leave();
  await Promise.resolve();
  expect(a).toHaveBeenCalledExactlyOnceWith(true);
  expect(b).toHaveBeenCalledExactlyOnceWith(true);
  expect(offers.map((o) => o.taken)).toEqual([true, true]);
});
