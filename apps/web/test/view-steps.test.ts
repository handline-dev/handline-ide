import { expect, it, vi } from 'vitest';
import { landed, onView, pushed, restoreViews, stepView } from '#src/persist/viewSteps.ts';

it('a view step keeps the value it left on the entry below, for Back to bring', () => {
  stepView('v/chosen', 'a', 'b');
  const top = history.state as { nav: { views: Record<string, string>; seq: number } };
  expect(top.nav.views['v/chosen']).toBe('b');
  expect(top.nav.seq).toBe(1);
  expect(pushed({}).nav?.seq).toBe(2);
});

it('restores only what differs, and counts a change only for a view on screen', () => {
  const held = new Map<string, unknown>([
    ['on', 1],
    ['off', 1],
  ]);
  const seen: unknown[] = [];
  const stop = onView('on', (v) => seen.push(v));
  const keep = (k: string, v: unknown) => held.set(k, v);
  expect(restoreViews({ views: { off: 2 } }, (k) => held.get(k), keep)).toBe(false);
  expect(held.get('off')).toBe(2);
  expect(restoreViews({ views: { on: 1 } }, (k) => held.get(k), keep)).toBe(false);
  expect(restoreViews({ views: { on: 3 } }, (k) => held.get(k), keep)).toBe(true);
  expect(seen).toEqual([3]);
  stop();
});

it('passes over a step that changed nothing, the way it was going, but never a modal entry of the same step', () => {
  const back = vi.spyOn(history, 'back').mockImplementation(() => {});
  const forward = vi.spyOn(history, 'forward').mockImplementation(() => {});
  landed(5, { changed: true });
  landed(4, { changed: false });
  expect(back).toHaveBeenCalledTimes(1);
  landed(6, { changed: false });
  expect(forward).toHaveBeenCalledTimes(1);
  landed(6, { changed: false });
  landed(5, { changed: true });
  expect(back).toHaveBeenCalledTimes(1);
});
