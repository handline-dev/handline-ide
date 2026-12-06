// The list of steps Back and Forward walk, and where on it the person is: plain data, so each change is a new value.

export const MAX_STEPS = 100;
export type Steps<T> = { list: T[]; at: number };

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

export const start = <T>(first: T): Steps<T> => ({ list: [first], at: 0 });

/** A move: the steps past `at` go, as a browser drops its forward pages. A step equal to where it is rewrites it. */
export function push<T>(s: Steps<T>, step: T): Steps<T> {
  if (same(s.list[s.at], step)) return rewrite(s, step);
  const list = [...s.list.slice(0, s.at + 1), step].slice(-MAX_STEPS);
  return { list, at: list.length - 1 };
}

export const rewrite = <T>(s: Steps<T>, step: T): Steps<T> => ({ list: s.list.map((x, i) => (i === s.at ? step : x)), at: s.at });

export const canMove = <T>(s: Steps<T>, by: -1 | 1) => s.at + by >= 0 && s.at + by < s.list.length;

export const move = <T>(s: Steps<T>, by: -1 | 1): Steps<T> => (canMove(s, by) ? { ...s, at: s.at + by } : s);

/** Each step mapped (a closed tab taken out of all), then neighbours `alike` by it merged, `at` kept on its own step. */
export function remap<T>(s: Steps<T>, fn: (step: T) => T, alike: (a: T, b: T) => boolean = same): Steps<T> {
  const list: T[] = [];
  let at = 0;
  s.list.forEach((old, i) => {
    const step = fn(old);
    if (!list.length || !alike(list[list.length - 1], step)) list.push(step);
    if (i === s.at) at = list.length - 1;
  });
  return { list, at };
}
