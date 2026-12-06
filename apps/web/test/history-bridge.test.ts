import { expect, it } from 'vitest';
import { bridge } from '#src/layout/historyBridge.ts';

/** A browser's history: entries, a place on them, and a popstate on each move, as one tick later. */
function fake() {
  const target = new EventTarget();
  const list: unknown[] = ['page before', null];
  let at = 1;
  const queue: (() => void)[] = [];
  const go = (by: number) => {
    if (!list[at + by] && at + by !== 0) return;
    at += by;
    const state = list[at];
    queue.push(() => target.dispatchEvent(Object.assign(new Event('popstate'), { state })));
  };
  const h = {
    get state() {
      return list[at];
    },
    pushState: (s: unknown) => {
      list.splice(at + 1, Infinity, s);
      at++;
    },
    replaceState: (s: unknown) => void (list[at] = s),
    back: () => go(-1),
    forward: () => go(1),
  };
  const flush = () => {
    while (queue.length) queue.shift()!();
  };
  return { h, target, flush, at: () => at };
}

it("runs the app's Back and Forward from the browser's and returns to its mark; leaves the page at the first step", () => {
  const { h, target, flush, at } = fake();
  const seen: string[] = [];
  let steps = 1;
  bridge(h, target, {
    back: () => {
      if (steps === 0) return false;
      steps--;
      seen.push('back');
      return true;
    },
    forward: () => seen.push('forward'),
  });
  flush();
  const here = at();
  h.back();
  flush();
  expect(seen).toEqual(['back']);
  expect(at()).toBe(here);
  h.forward();
  flush();
  expect(seen).toEqual(['back', 'forward']);
  expect(at()).toBe(here);
  h.back();
  flush();
  expect(at()).toBe(0);
  h.forward();
  flush();
  expect(at()).toBe(here);
  expect(seen).toEqual(['back', 'forward']);
});
