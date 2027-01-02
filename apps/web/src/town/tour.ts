// The town's look around: a tour of a demo office, made of example people that are never a real team.
import type { Activity } from '@handline/app-core/shared';
import { PEOPLE } from '@handline/app-core/look';
import type { House, Person } from '#src/town/model.ts';
import { atWork, motionOf } from '#src/town/motion.ts';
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

const lead = person({ key: 'coordinator', look: 12, activity: 'working', doing: 'Edit plan.md', queue: 2 });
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
  working: people.filter((p) => atWork(p.activity)).length,
  turn: 2,
};

/** What a stop of the tour lights: a person's key or several, `mine` for the founder's desk, nothing for the whole office. Its text
 *  is a line, or several. */
export type Stop = { title: string; text: string | readonly string[]; spot: SpotKeys | null };

/* eslint-disable handline/copy -- the tour explains in sentences by the founder's word */
export const STOPS: Stop[] = [
  { title: 'Each person is an AI agent with a job', text: 'An example, not your team', spot: null },
  { title: 'builder is on a task', text: 'The bar shows its steps: 2 of 5', spot: `${DEMO}:builder` },
  { title: 'writer waits for your answer', text: 'Click a person with a hand to answer', spot: `${DEMO}:writer` },
  {
    title: 'Resting',
    text: ['On the sofa: idle, a slower first reply', 'At the desk, chair turned: idle, answers at once'],
    spot: [`${DEMO}:scout`, `${DEMO}:tester`],
  },
  { title: 'Questions from your team land here', text: 'And on the bell at the bottom right', spot: 'mine' },
];
