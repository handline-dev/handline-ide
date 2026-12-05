// The town's first run: a tour of a demo office, made of example people that are never a real team, then making the founder's own team.
import type { Activity } from '#src/layout/agentList.ts';
import type { House, Person } from '#src/town/model.ts';
import { motionOf } from '#src/town/motion.ts';

/** The demo office's key, kept apart from every workspace's. */
export const DEMO = 'tour:demo';
/** The key of the office shown while the founder picks a kind of team. */
export const PREVIEW = 'tour:preview';

const person = ({
  key,
  activity,
  doing,
  queue = 0,
  steps = null,
}: {
  key: string;
  activity: Activity;
  doing: string | null;
  queue?: number;
  steps?: Person['steps'];
}): Person => ({
  key: `${DEMO}:${key}`,
  name: key,
  activity,
  doing,
  queue,
  cached: false,
  steps,
  motion: motionOf(activity, doing),
});

const lead = person({ key: 'lead', activity: 'working', doing: 'Edit plan.md', queue: 2 });
const people = [
  lead,
  person({ key: 'builder', activity: 'working', doing: 'Bash pnpm test', queue: 1, steps: { done: 2, total: 5 } }),
  person({ key: 'writer', activity: 'you', doing: null }),
  person({ key: 'checker', activity: 'working', doing: 'Read app.tsx' }),
  person({ key: 'scout', activity: 'resting', doing: null }),
  person({ key: 'tester', activity: 'resting', doing: null }),
];

export const DEMO_HOUSE: House = {
  key: DEMO,
  name: 'Demo office',
  lead,
  people,
  working: people.filter((p) => p.activity === 'working').length,
  decisions: [
    { id: 'd1', task: null, title: 'Pick a name for the app', agent: 'writer', house: DEMO },
    { id: 'd2', task: null, title: 'Approve the launch post', agent: 'lead', house: DEMO },
  ],
};

/** What a stop of the tour lights: a person's key, `mine` for the founder's desk, nothing for the whole office. */
export type Stop = { title: string; text: string; spot: string | null };

export const STOPS: Stop[] = [
  { title: 'Welcome to your town', text: 'Take a tour of a demo office.', spot: null },
  { title: 'Working', text: 'builder is on a task. The bar shows its steps done.', spot: `${DEMO}:builder` },
  { title: 'Waiting for you', text: 'writer needs your answer. Click it to open its chat.', spot: `${DEMO}:writer` },
  { title: 'Idle', text: 'With nothing to do, scout rests on the sofa.', spot: `${DEMO}:scout` },
  { title: 'Your desk', text: 'Decisions waiting on you land here.', spot: 'mine' },
];

/** The office a new team starts as: its lead alone at its desk. */
export function previewOf(): House {
  const first: Person = { key: `${PREVIEW}:lead`, name: 'lead', activity: 'resting', doing: null, queue: 0, cached: true };
  return { key: PREVIEW, name: 'New workspace', lead: first, people: [first], working: 0, decisions: [] };
}
