// The town's look around: a tour of a demo office, made of example people that are never a real team.
import type { Activity } from '@handline/app-core/shared';
import { PEOPLE } from '@handline/app-core/look';
import type { House, Person } from '#src/town/model.ts';
import { motionOf } from '#src/town/motion.ts';
import type { SpotKeys } from '#src/town/lit.ts';

/** The demo office's key, kept apart from every workspace's. */
export const DEMO = 'tour:demo';

const person = ({
  key,
  look,
  activity,
  doing,
  queue = 0,
  steps = null,
  cached = false,
}: {
  key: string;
  /** Which of PEOPLE it is drawn as. */
  look: number;
  activity: Activity;
  doing: string | null;
  queue?: number;
  steps?: Person['steps'];
  /** At rest with its prompt cache warm: at its desk, chair turned, not on the sofa. */
  cached?: boolean;
}): Person => ({
  key: `${DEMO}:${key}`,
  name: key,
  look: PEOPLE[look],
  activity,
  doing,
  queue,
  cached,
  steps,
  motion: motionOf(activity, doing),
});

const lead = person({ key: 'lead', look: 12, activity: 'working', doing: 'Edit plan.md', queue: 2 });
const people = [
  lead,
  person({ key: 'builder', look: 7, activity: 'working', doing: 'Bash pnpm test', queue: 1, steps: { done: 2, total: 5 } }),
  person({ key: 'writer', look: 15, activity: 'you', doing: null }),
  person({ key: 'checker', look: 13, activity: 'working', doing: 'Read app.tsx' }),
  person({ key: 'scout', look: 0, activity: 'resting', doing: null }),
  person({ key: 'tester', look: 3, activity: 'resting', doing: null, cached: true }),
];

export const DEMO_HOUSE: House = {
  key: DEMO,
  name: 'Demo office',
  lead,
  people,
  working: people.filter((p) => p.activity === 'working').length,
  turn: 2,
};

/** What a stop of the tour lights: a person's key or several, `mine` for the founder's desk, nothing for the whole office. Its text
 *  is a line, or several. */
export type Stop = { title: string; text: string | readonly string[]; spot: SpotKeys | null };

export const STOPS: Stop[] = [
  { title: 'A demo office', text: 'Example people, not yours', spot: null },
  { title: 'Working', text: 'builder works · bar shows steps', spot: `${DEMO}:builder` },
  { title: 'Your turn', text: 'writer waits · click to answer', spot: `${DEMO}:writer` },
  {
    title: 'Asleep',
    text: ['Sofa: scout · slower first reply', 'Desk, chair turned: tester · ready'],
    spot: [`${DEMO}:scout`, `${DEMO}:tester`],
  },
  { title: 'Your desk', text: 'Your turn lands here', spot: 'mine' },
];
