// The list of steps Back and Forward walk, and where on it the person is: plain data, so each change is a new value.

export const MAX_STEPS = 100;
export type Steps<T> = { list: T[]; at: number };

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

export const start = <T>(first: T): Steps<T> => ({ list: [first], at: 0 });

/** A move: the steps past `at` go, as a browser drops its forward pages. A step equal to where it is adds nothing. */
export function push<T>(s: Steps<T>, step: T): Steps<T> {
  if (same(s.list[s.at], step)) return s;
  const list = [...s.list.slice(0, s.at + 1), step].slice(-MAX_STEPS);
  return { list, at: list.length - 1 };
}

export const canMove = <T>(s: Steps<T>, by: -1 | 1) => s.at + by >= 0 && s.at + by < s.list.length;

export const move = <T>(s: Steps<T>, by: -1 | 1): Steps<T> => (canMove(s, by) ? { ...s, at: s.at + by } : s);
