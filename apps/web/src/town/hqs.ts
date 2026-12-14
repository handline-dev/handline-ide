// The HQ of every other person on the board (city.ts hqOf): a glass building each, its person in its desk's chair (people.ts owner), and in
// line by its door the agents that wait on them, the oldest first, as the founder's own line forms (visitors.ts).
import type { Person as Member, Task } from '@handline/client';
import { hqOf } from '#src/town/city.ts';
import { lookIn } from '#src/town/look.ts';
import type { House, Person } from '#src/town/model.ts';
import { lineOf, waitingOf } from '#src/town/visitors.ts';

type Open = Pick<Task, 'id' | 'to' | 'acting' | 'state' | 'created' | 'last_activity'>;

/** The HQ of each person who joined, but `me`: named for them, them at its desk, a paper for each task on their turn and its agent in
 *  line, found among `houses`' people. */
export function othersHqs({
  people,
  me,
  tasks,
  houses,
}: {
  people: readonly Member[];
  me: string | null;
  /** The open tasks. */
  tasks: readonly Open[];
  houses: readonly House[];
}): House[] {
  return people
    .filter((p) => !p.removed && p.invited_until === null && p.key !== me)
    .map((p) => {
      const at = (t: Open) => Date.parse(t.last_activity ?? t.created);
      const theirs = tasks.filter((t) => t.acting === p.key && t.state !== 'draft').sort((a, b) => at(a) - at(b));
      const asking = theirs.map((t) => ({ agent: t.to, at: t.last_activity ?? t.created }));
      const name = p.display_name || p.handle || p.key;
      const owner: Person = { key: p.key, name, look: lookIn(p.look), activity: 'resting', doing: null, queue: 0, cached: false };
      const first = name.split(/\s+/)[0];
      return {
        key: hqOf(p.key),
        name: `${first}'s HQ`,
        lead: null,
        people: [],
        working: 0,
        turn: theirs.length,
        hq: true,
        owner,
        // At rest waiting on this person, not on the founder: no "Your turn", and their card names the task and who holds it.
        visitors: lineOf(waitingOf(houses, asking)).map((v): Person => {
          const own = theirs.filter((t) => t.to === v.key);
          const waits = { task: own[0]?.id ?? 0, holder: p.key, more: own.length - 1 };
          return { ...v, activity: 'resting', waits };
        }),
      };
    });
}
