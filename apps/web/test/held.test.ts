import { afterEach, beforeEach, expect, it, vi } from 'vitest';

const toasts: { action?: { run: () => void } }[] = [];
vi.mock('#src/ui/toast.tsx', () => ({
  toast: (_: unknown, o: { action?: { run: () => void } } = {}) => {
    toasts.push({ action: o.action });
    return () => {};
  },
}));
const { undoable, sendHeld, undoSeconds } = await import('#src/ui/held.ts');

const press = () => {
  const ended = vi.fn();
  void undoable('Approved').then(ended);
  return ended;
};
beforeEach(() => {
  vi.useFakeTimers();
  toasts.length = 0;
  undoSeconds.set(5);
});
afterEach(() => vi.useRealTimers());

it('goes when the time is over', async () => {
  const p = press();
  await vi.advanceTimersByTimeAsync(4999);
  expect(p).not.toHaveBeenCalled();
  await vi.advanceTimersByTimeAsync(1);
  expect(p).toHaveBeenCalledExactlyOnceWith(true);
});

it('Undo takes it back, for a page that closes after too', async () => {
  const p = press();
  toasts[0].action!.run();
  sendHeld();
  await vi.advanceTimersByTimeAsync(9000);
  expect(p).toHaveBeenCalledExactlyOnceWith(false);
});

it('a closing page sends all of it, with no timer waited for', async () => {
  const [a, b] = [press(), press()];
  sendHeld();
  await Promise.resolve();
  expect(a).toHaveBeenCalledExactlyOnceWith(true);
  expect(b).toHaveBeenCalledExactlyOnceWith(true);
});

it('off goes at once with no toast', async () => {
  undoSeconds.set(0);
  const p = press();
  await vi.advanceTimersByTimeAsync(0);
  expect(p).toHaveBeenCalledExactlyOnceWith(true);
  expect(toasts).toEqual([]);
});
