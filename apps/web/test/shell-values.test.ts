import { afterEach, expect, test, vi } from 'vitest';
import { answered, pushed } from '#src/shell-values.ts';

const fake = (api: object) => ((window as { handline?: unknown }).handline = { api: 1, ...api });
afterEach(() => delete (window as { handline?: unknown }).handline);

test('a pushed value is listened to once however many read it, and let go when the last stops', () => {
  let push: (v: number) => void = () => {};
  const stop = vi.fn();
  const listen = vi.fn((cb: (v: number) => void) => {
    cb(1);
    push = cb;
    return stop;
  });
  fake({ onCount: listen });
  const s = pushed<number>((sh) => (sh as { onCount?: typeof listen }).onCount);
  const a = vi.fn();
  const offA = s.subscribe(a);
  const offB = s.subscribe(() => {});
  expect(listen).toHaveBeenCalledTimes(1);
  expect(s.get()).toBe(1);
  push(2);
  expect(s.get()).toBe(2);
  expect(a).toHaveBeenCalled();
  offA();
  expect(stop).not.toHaveBeenCalled();
  offB();
  expect(stop).toHaveBeenCalledTimes(1);
  expect(s.get()).toBe(2);
});

test('an answered value is asked once, shown at once by a guess, and asked again on demand; no shell is null', async () => {
  const ask = vi.fn(() => Promise.resolve(7));
  fake({ ask });
  const s = answered<number>((sh) => (sh as { ask?: () => Promise<number> }).ask?.());
  s.subscribe(() => {});
  s.subscribe(() => {});
  expect(s.get()).toBeUndefined();
  await Promise.resolve();
  expect(s.get()).toBe(7);
  expect(ask).toHaveBeenCalledTimes(1);
  s.guess(9);
  expect(s.get()).toBe(9);
  s.again();
  await Promise.resolve();
  expect(s.get()).toBe(7);
  expect(ask).toHaveBeenCalledTimes(2);

  delete (window as { handline?: unknown }).handline;
  const none = answered<number>(() => Promise.resolve(1));
  none.subscribe(() => {});
  expect(none.get()).toBeNull();
});
