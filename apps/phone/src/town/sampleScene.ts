// A made-up office for the screen shown before any computer is joined: the owner and a few agents who act out the company's work, over and
// over, so the Town there runs as it does once joined. Nothing in it is read from a computer.
import { useEffect, useMemo, useState } from 'react';
import type { Scene } from '#src/town/bridge.ts';

// The keys pick what each looks like.
const NAMES = { a1: 'coordinator', a2: 'ui', a3: 'server', a4: 'design' };
const [LEAD, UI, SERVER, DESIGN] = Object.keys(NAMES);
const [YOU, YOUR_DESK] = ['you', 'desk:you'];

/** What happens `at` seconds into a round: who `starts` work or `rests`, who `talks` till the next beat, and who `gives` a paper to whom. */
type Beat = { at: number; starts?: string; rests?: string; talks?: string; gives?: [from: string, to: string] };

/** One round: the owner and the lead talk while the others rest; they go to their desks one by one, the lead brings them work, they hand it
 *  on to each other, and what is done comes to the owner's desk. Then they go to rest one by one, never all at once. A person gets up
 *  about three seconds after their beat, when the Town takes the change as lasting. */
const ROUND: Beat[] = [
  { at: 0 },
  { at: 0.5, talks: YOU },
  { at: 1.7, talks: LEAD },
  { at: 3, talks: YOU },
  { at: 4 },
  { at: 4.5, starts: UI },
  { at: 6.5, starts: SERVER },
  { at: 9, gives: [LEAD, UI] },
  { at: 9.1, gives: [LEAD, SERVER] },
  { at: 13, starts: DESIGN },
  { at: 16, gives: [UI, SERVER] },
  { at: 19, gives: [DESIGN, UI] },
  { at: 24, gives: [SERVER, YOUR_DESK] },
  { at: 28, rests: UI },
  { at: 29, gives: [LEAD, DESIGN] },
  { at: 31, rests: SERVER },
  { at: 34, rests: DESIGN },
];
/** How many seconds a round lasts. */
const ROUND_S = 40;

const NO_TASKS = { since: '', until: null, tasks: [] };
const OFFICE = {
  workspace: 'w1',
  version: 0,
  arranged: false,
  layout: null,
  aside: false,
  settings: {},
  may: { arrange: false, hang: false },
};

/** The office at beat `n`, counted on through the rounds. */
function sceneAt(n: number): Scene {
  const past = ROUND.slice(0, (n % ROUND.length) + 1);
  const { talks = null, gives } = past[past.length - 1];
  const agents = Object.entries(NAMES).map(([key, name]) => {
    const last = past.findLast((b) => b.starts === key || b.rests === key);
    const works = key === LEAD || last?.starts === key;
    const state = works ? 'running' : 'idle';
    const status = { state, reason: '', text: '', ...NO_TASKS };
    return { key, name, workspace: 'w1', state, status, task: null, doing: works ? { text: 'Edit', at: '' } : null };
  });
  const sample = { lead: LEAD, talks, gives: gives ? { n, from: gives[0], to: gives[1] } : null };
  return { workspace: 'w1', me: '', office: OFFICE, agents, people: [], sample } as unknown as Scene;
}

/** The sample office, played while `running`. */
export function useSampleScene(running: boolean): Scene {
  const [beat, setBeat] = useState(0);
  useEffect(() => {
    if (!running) return;
    const [now, next] = [ROUND[beat % ROUND.length].at, ROUND[(beat + 1) % ROUND.length].at];
    const timer = setTimeout(() => setBeat(beat + 1), (next > now ? next - now : ROUND_S - now) * 1000);
    return () => clearTimeout(timer);
  }, [running, beat]);
  return useMemo(() => sceneAt(beat), [beat]);
}
