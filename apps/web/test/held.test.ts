import { afterEach, beforeEach, expect, it, vi } from 'vitest';

const toasts: { message: unknown; action?: { run: () => void } }[] = [];
vi.mock('#src/ui/toast.tsx', () => ({
  toast: (message: unknown, o: { action?: { run: () => void } } = {}) => {
    toasts.push({ message, action: o.action });
    return () => {};
  },
}));
const { hold, sendHeld, undoSeconds } = await import('#src/ui/held.ts');
const setUndoSeconds = (n: number) => undoSeconds.set(n);

let n = 0;
const press = (over: Partial<Parameters<typeof hold>[0]> = {}) => ({
  key: `k${++n}`,
  value: 'ok',
  label: 'Approved',
  send: vi.fn(() => Promise.resolve()),
  refresh: vi.fn(() => Promise.resolve()),
  stale: () => null as string | null,
  failed: vi.fn(),
  ...over,
});
beforeEach(() => {
  vi.useFakeTimers();
  toasts.length = 0;
  setUndoSeconds(5);
});
afterEach(() => vi.useRealTimers());

it('sends when the time is over, once, and a second press of the same thing meanwhile does nothing', async () => {
  const p = press();
  hold(p);
  hold(p);
  await vi.advanceTimersByTimeAsync(4999);
  expect(p.send).not.toHaveBeenCalled();
  await vi.advanceTimersByTimeAsync(1);
  expect(p.refresh).toHaveBeenCalledTimes(1);
  expect(p.send).toHaveBeenCalledTimes(1);
});

it('Undo sends nothing, and the same can be pressed again', async () => {
  const p = press();
  hold(p);
  toasts[0].action!.run();
  await vi.advanceTimersByTimeAsync(9000);
  expect(p.send).not.toHaveBeenCalled();
  hold(p);
  await vi.advanceTimersByTimeAsync(5000);
  expect(p.send).toHaveBeenCalledTimes(1);
});

it('what changed meanwhile is not sent, and says so', async () => {
  const p = press({ stale: () => 'changed' });
  hold(p);
  await vi.advanceTimersByTimeAsync(5000);
  expect(p.send).not.toHaveBeenCalled();
  expect(toasts.at(-1)!.message).toBe('changed');
});

it('a closing page sends all of it in the same turn, and no timer sends it again', async () => {
  const [a, b] = [press(), press()];
  hold(a);
  hold(b);
  sendHeld();
  expect(a.send).toHaveBeenCalledTimes(1);
  expect(b.send).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(9000);
  expect(a.send).toHaveBeenCalledTimes(1);
});

it('a refusal is told, and off sends at once with no toast', async () => {
  setUndoSeconds(0);
  const p = press({ send: vi.fn(() => Promise.reject(new Error('no'))) });
  hold(p);
  await vi.advanceTimersByTimeAsync(0);
  expect(p.failed).toHaveBeenCalledTimes(1);
  expect(toasts).toEqual([]);
});

it('a page that closes while the check is on its way sends, once', async () => {
  let answer = () => {};
  const p = press({ refresh: vi.fn(() => new Promise<void>((r) => (answer = r))) });
  hold(p);
  await vi.advanceTimersByTimeAsync(5000);
  sendHeld();
  expect(p.send).toHaveBeenCalledTimes(1);
  answer();
  await vi.advanceTimersByTimeAsync(0);
  expect(p.send).toHaveBeenCalledTimes(1);
});
