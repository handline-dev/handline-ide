import { invalidParams } from '#src/errors.ts';

/** Orders two RFC 3339 times to the nanosecond, as the live daemon does: Date.parse alone keeps only milliseconds. */
function compareTimes(a: string, b: string): number {
  const split = (t: string) => {
    const m = /^(?<clock>.*?)(?:\.(?<fraction>\d+))?(?<zone>Z|[+-]\d\d:\d\d)$/.exec(t)?.groups;
    return { whole: Date.parse(`${m?.clock}${m?.zone}`), fraction: (m?.fraction ?? '').padEnd(9, '0') };
  };
  const [x, y] = [split(a), split(b)];
  return x.whole - y.whole || (x.fraction < y.fraction ? -1 : x.fraction > y.fraction ? 1 : 0);
}

/** The chats a chats.list page may hold, newest first: those before `before`, and with `beforeId` the equal-time ones after it by id. */
export function chatsBefore<C extends { last: string; id: string }>(chats: C[], before: unknown, beforeId: unknown): C[] {
  const cursor = typeof before === 'string' ? before : null;
  if (cursor !== null && Number.isNaN(Date.parse(cursor))) throw invalidParams("before is a time, as a chat's last gives it", 'before');
  const tie = typeof beforeId === 'string' ? beforeId : '';
  const listed = (c: C) => {
    const order = compareTimes(c.last, cursor ?? '');
    return order < 0 || (tie !== '' && order === 0 && c.id < tie);
  };
  return chats.filter((c) => cursor === null || listed(c)).sort((a, b) => compareTimes(b.last, a.last) || (a.id < b.id ? 1 : -1));
}
