import { describe, expect, it, vi } from 'vitest';
import type { Activity } from '@handline/app-core/shared';
import type { Person } from '#src/town/model.ts';
import { placeOf, SETTLE_MS, steadied, steadyOf, type Held } from '#src/town/steady.ts';

const person = (key: string, activity: Activity, { cached = false } = {}): Person => ({
  key,
  name: key,
  activity,
  doing: null,
  queue: 0,
  cached,
});
const shown = (held: ReadonlyMap<string, Held>, key: string) => {
  const h = held.get(key);
  return h && placeOf(h);
};

describe('steadied', () => {
  it('shows one seen first where its state puts it', () => {
    const { held, next } = steadied(new Map(), [person('a', 'resting', { cached: false })], 0);
    expect(shown(held, 'a')).toBe('sofa');
    expect(next).toBeNull();
  });

  it('keeps one at its desk through an idle blink between two turns', () => {
    let { held } = steadied(new Map(), [person('a', 'working', { cached: true })], 0);
    ({ held } = steadied(held, [person('a', 'resting', { cached: true })], 1000));
    expect(shown(held, 'a')).toBe('desk');
    ({ held } = steadied(held, [person('a', 'working', { cached: true })], 1200));
    expect(shown(held, 'a')).toBe('desk');
    expect(held.get('a')?.since).toBeUndefined();
  });

  it('keeps one in its place through a start of a second', () => {
    let { held } = steadied(new Map(), [person('a', 'resting', { cached: true })], 0);
    ({ held } = steadied(held, [person('a', 'waking', { cached: true })], 100));
    expect(shown(held, 'a')).toBe('turned');
    ({ held } = steadied(held, [person('a', 'resting', { cached: true })], 1100));
    expect(shown(held, 'a')).toBe('turned');
    expect(held.get('a')?.since).toBeUndefined();
  });

  it('takes one starting from its sofa to its desk in one move, its start and the work after it one wait', () => {
    let { held } = steadied(new Map(), [person('a', 'resting')], 0);
    ({ held } = steadied(held, [person('a', 'waking')], 100));
    ({ held } = steadied(held, [person('a', 'working')], 2000));
    expect(shown(held, 'a')).toBe('sofa');
    ({ held } = steadied(held, [person('a', 'working')], 100 + SETTLE_MS));
    expect(shown(held, 'a')).toBe('desk');
  });

  it('moves one once its new state has lasted, and says when that is due', () => {
    let { held } = steadied(new Map(), [person('a', 'working', { cached: true })], 0);
    let next: number | null;
    ({ held, next } = steadied(held, [person('a', 'resting', { cached: false })], 500));
    expect(next).toBe(500 + SETTLE_MS);
    ({ held } = steadied(held, [person('a', 'resting', { cached: false })], 500 + SETTLE_MS - 1));
    expect(shown(held, 'a')).toBe('desk');
    ({ held, next } = steadied(held, [person('a', 'resting', { cached: false })], 500 + SETTLE_MS));
    expect(shown(held, 'a')).toBe('sofa');
    expect(next).toBeNull();
  });

  it('restarts the wait when the state it waits for moves it elsewhere', () => {
    let { held } = steadied(new Map(), [person('a', 'resting', { cached: true })], 0);
    ({ held } = steadied(held, [person('a', 'waking', { cached: false })], 0));
    const r = steadied(held, [person('a', 'resting', { cached: false })], 2000);
    expect(r.next).toBe(2000 + SETTLE_MS);
  });

  it('shows a change that keeps the place at once', () => {
    let { held } = steadied(new Map(), [person('a', 'working')], 0);
    ({ held } = steadied(held, [person('a', 'you')], 10));
    expect(held.get('a')?.activity).toBe('you');
  });

  it('gives back the same map when nothing changed, and drops one gone', () => {
    const { held } = steadied(new Map(), [person('a', 'working'), person('b', 'resting')], 0);
    expect(steadied(held, [person('a', 'working'), person('b', 'resting')], 50).held).toBe(held);
    expect([...steadied(held, [person('a', 'working')], 50).held.keys()]).toEqual(['a']);
  });
});

describe('steadyOf', () => {
  it('moves a held person by itself once its wait is over, and stops on unmount', () => {
    vi.useFakeTimers();
    try {
      const s = steadyOf();
      const told = vi.fn();
      s.subscribe(told);
      s.see([person('a', 'working', { cached: true })]);
      s.see([person('a', 'resting', { cached: true })]);
      vi.advanceTimersByTime(SETTLE_MS - 10);
      expect(shown(s.get(), 'a')).toBe('desk');
      vi.advanceTimersByTime(20);
      expect(shown(s.get(), 'a')).toBe('turned');
      expect(told).toHaveBeenCalledTimes(3); // seen first, the wait marked, the move
      s.see([person('a', 'resting', { cached: false })]);
      s.stop();
      vi.advanceTimersByTime(2 * SETTLE_MS);
      expect(shown(s.get(), 'a')).toBe('turned');
    } finally {
      vi.useRealTimers();
    }
  });
});
