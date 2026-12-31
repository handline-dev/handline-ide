// N: the founder walks to the next one in this office with the Your turn hand, and round again, one stop a person, and faces them.
import { useMe } from '@handline/app-react';
import { useRef, type RefObject } from 'react';
import type { Founder } from '#src/town/founder.tsx';
import { markOf } from '#src/town/marks.ts';
import { facingTo, type Near } from '#src/town/near.ts';
import { useWalkKey } from '#src/town/nearKeys.ts';

/** Of `things`, the one to walk to after the person `last`: each person waiting for the viewer `me` once, in the order listed. */
export function nextWaiting(things: Near[], me: string, last: string): Near | null {
  const waiting = new Map<string, Near>();
  for (const t of things) if (t.person && !waiting.has(t.person.key) && markOf(t.person, me) === 'you') waiting.set(t.person.key, t);
  // From `last`'s place among everyone, so one answered meanwhile does not send it back to the start.
  const everyone = [...new Set(things.flatMap((t) => (t.person ? [t.person.key] : [])))];
  const from = everyone.indexOf(last) + 1;
  const next = [...everyone.slice(from), ...everyone.slice(0, from)].find((key) => waiting.has(key));
  return waiting.get(next ?? '') ?? null;
}

export function useNextWaiting({ founder, things, on }: { founder: Founder; things: RefObject<Near[]>; on: boolean }) {
  const me = useMe();
  const last = useRef('');
  useWalkKey(
    'town.next',
    () => {
      const to = nextWaiting(things.current, me, last.current);
      if (!to?.person) return;
      last.current = to.person.key;
      founder.go(to.at, () => {
        const here = founder.get();
        if (here && to.where) founder.turn(facingTo(here.at, to.where));
      });
    },
    on,
  );
}
