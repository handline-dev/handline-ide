import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Activity } from '@handline/app-core/shared';
import { crowdOf, holds, type Stage } from '#src/town/crowd.ts';
import { givenWork, handedUp, undelivered } from '#src/town/errands.ts';
import type { House, Person } from '#src/town/model.ts';
import { desksOf, doorOf, seatsOf } from '#src/town/moves.ts';
import { planOf } from '#src/town/plan.ts';
import { walking } from '#src/town/poses.ts';
import { crew, MY_DESK, SQUARE } from '#src/town/room.ts';
import { footprints } from '#src/town/scene3d.ts';
import { freeAt, squaresOf, type Spot } from '#src/town/walk.ts';

const person = (key: string, activity: Activity, queue = 0): Person => ({ key, name: key, activity, doing: null, queue, cached: false });
const houseOf = (people: Person[]): House => ({ key: 'w', name: 'w', lead: people[0], people, working: 0, turn: 0 });
const stageOf = (people: Person[]): Stage => {
  const room = planOf({ house: houseOf(people) });
  const floor = squaresOf({ w: room.w, d: room.d, solid: footprints(room.blocks), tile: SQUARE });
  const placed = { seats: seatsOf(room, floor), desks: desksOf(room, floor), door: doorOf(room) };
  return { ...placed, floor, people: room.people, layout: `${room.w}` };
};

const steps: FrameRequestCallback[] = [];
let now = 0;
beforeEach(() => {
  now = performance.now();
  vi.stubGlobal('requestAnimationFrame', (step: FrameRequestCallback) => steps.push(step));
});
afterEach(() => vi.unstubAllGlobals());
/** One frame, a sixtieth of a second on. */
const frame = () => {
  now += 1000 / 60;
  for (const step of steps.splice(0)) step(now);
};

/** Where `key` stands, the paper in hand, at each desk till it sits again. */
function stops(crowd: ReturnType<typeof crowdOf>, key: string, each: () => void = () => {}) {
  const stood: Spot[] = [];
  for (let i = 0; i < 6000 && crowd.get().has(key); i++) {
    const m = crowd.get().get(key)!;
    const last = stood.at(-1);
    if (m.errand && !m.path.length && (last?.[0] !== m.at[0] || last[1] !== m.at[1])) stood.push(m.at);
    each();
    frame();
  }
  expect(crowd.get().has(key)).toBe(false);
  return stood;
}
const beside = (s: Stage, key: string, at: Spot) => s.desks.get(key)!.sides.some((p) => p[0] === at[0] && p[1] === at[1]);

describe('one giving teammates work', () => {
  it('takes a paper to each desk in turn, on free floor beside it, and comes back empty-handed', () => {
    const [crowd, s] = [crowdOf(), stageOf(['a', 'b', 'c', 'd'].map((k) => person(k, 'working')))];
    crowd.place(s);
    crowd.errand('a', 'c');
    crowd.errand('a', 'd');
    crowd.errand('a', 'c');
    let home = 0;
    const stood = stops(crowd, 'a', () => {
      if (!crowd.get().get('a')?.errand) home++;
    });
    expect(stood.map((at) => [beside(s, 'c', at), beside(s, 'd', at), freeAt(s.floor, at)])).toEqual([
      [true, expect.any(Boolean), true],
      [expect.any(Boolean), true, true],
    ]);
    expect(home).toBeGreaterThan(0);
  });

  it('goes to the desk of one who is away, and nowhere for one of another office or itself', () => {
    const [crowd, s] = [crowdOf(), stageOf([person('a', 'working'), person('b', 'asleep')])];
    crowd.place(s);
    crowd.errand('a', 'a');
    crowd.errand('a', 'elsewhere');
    crowd.errand('elsewhere', 'a');
    expect(crowd.get().size).toBe(0);
    crowd.errand('a', 'b');
    expect(beside(s, 'b', stops(crowd, 'a')[0])).toBe(true);
  });

  it('stays put for work to or from one come from another office, or in the HQ', () => {
    const [crowd, s] = [crowdOf(), stageOf([person('a', 'working'), person('b', 'working'), person('v', 'you')])];
    crowd.place({ ...s, desks: new Map([...s.desks].filter(([k]) => k !== 'v')) });
    crowd.errand('a', 'v');
    crowd.errand('v', 'a');
    crowd.place({ ...s, desks: new Map() });
    crowd.errand('a', 'b');
    expect(crowd.get().size).toBe(0);
  });

  it('goes on when a teammate changes place meanwhile, and home when that teammate leaves', () => {
    const [a, b, c] = [person('a', 'working'), person('b', 'working'), person('c', 'resting')];
    const crowd = crowdOf();
    crowd.place(stageOf([a, b, c]));
    crowd.errand('a', 'c');
    frame();
    crowd.place(stageOf([a, b, { ...c, activity: 'working' }]));
    expect(
      crowd
        .get()
        .get('a')
        ?.errand?.papers.map((p) => p.to),
    ).toEqual(['c']);
    crowd.place({ ...stageOf([a, b]), layout: crowd.stage()!.layout });
    expect(crowd.get().get('a')).toMatchObject({ errand: undefined, leaving: false });
    crowd.place(null);
  });

  it("keeps the paper off the teammate's desk till it gets there", () => {
    const [crowd, people] = [crowdOf(), [person('a', 'working'), person('b', 'working', 2)]];
    crowd.place(stageOf(people));
    crowd.errand('a', 'b');
    const now = houseOf([people[0], person('b', 'working', 3)]);
    const pile = () => undelivered(now, crowd.get()).people[1].queue;
    expect(crew(undelivered(now, crowd.get())).map((p) => p.key)).toEqual(['a', 'b']);
    expect(pile()).toBe(2);
    let laid = 0; // the frames it stands there empty-handed, its paper on the pile
    stops(crowd, 'a', () => {
      const errand = crowd.get().get('a')?.errand;
      expect(pile()).toBe(errand && holds(errand) ? 2 : 3);
      if (errand && !holds(errand)) laid++;
    });
    expect(laid).toBeGreaterThan(10);
    expect(pile()).toBe(3);
  });
});

describe('one handing the founder work', () => {
  it("takes a paper to the founder's desk, kept off it till it gets there, and comes back", () => {
    const [crowd, s] = [crowdOf(), stageOf(['a', 'b'].map((k) => person(k, 'working')))];
    crowd.place(s);
    crowd.errand('b', MY_DESK, 2);
    const now = { ...houseOf(s.people), turn: 3 };
    const piles = new Set<number>();
    const stood = stops(crowd, 'b', () => piles.add(undelivered(now, crowd.get()).turn));
    expect(stood.map((at) => beside(s, MY_DESK, at))).toEqual([true]);
    expect([...piles]).toEqual([2, 3]);
  });
});

describe('two giving one teammate work', () => {
  it('lay their papers on the pile one at a time', () => {
    const [crowd, people] = [crowdOf(), ['a', 'b', 'c'].map((k) => person(k, 'working'))];
    crowd.place(stageOf(people));
    const now = houseOf([people[0], people[1], person('c', 'working', 2)]);
    const piles = new Set<number>();
    const see = () => piles.add(undelivered(now, crowd.get()).people[2].queue);
    crowd.errand('b', 'c');
    for (let i = 0; i < 30; i++) frame();
    crowd.errand('a', 'c');
    stops(crowd, 'a', see);
    expect([...piles]).toEqual([0, 1, 2]);
  });
});

describe('the paper in hand', () => {
  it('is drawn from the front and the side, hidden by the body from behind', () => {
    const sheets = (['down', 'left', 'right', 'up'] as const).map((f) => walking(f, 0, 'paper').name);
    expect(sheets).toEqual(['carry-front', 'carry-side', 'carry-side', 'walk-back']);
  });
});

describe('work just given', () => {
  const at = Date.parse('2026-12-17T10:00:00Z');
  const task = { from: 'a', to: 'b', state: 'queued' as const, created: '2026-12-17T10:00:00Z' };
  it('is a task one agent opened for another a moment ago, not a draft, an old one or its own', () => {
    expect(givenWork(task, at + 1000)).toBe(true);
    expect(givenWork({ ...task, state: 'draft' }, at + 1000)).toBe(false);
    expect(givenWork({ ...task, to: 'a' }, at + 1000)).toBe(false);
    expect(givenWork(task, at + 120_000)).toBe(false);
    expect(givenWork(task, at + 20_000, at + 10_000)).toBe(false);
  });
});

describe('work just handed the founder', () => {
  type Row = { id?: string; agent?: string | null; workspace?: string; last_at?: string };
  const row = ({ id = 'p1', agent = 'a', workspace = 'w', last_at = '2026-12-17T10:00:00Z' }: Row = {}) =>
    ({ source: 'prompt', id, task: null, agent, workspace, last_at }) as unknown as Parameters<typeof handedUp>[0][number];
  it('is what an agent of this office asks on their turn that was not there, a row new there or a newer item on one', () => {
    const known = new Set(['prompt p1 ', 'prompt p1  2026-12-17T10:00:00Z']);
    const later = row({ last_at: '2026-12-17T10:00:01Z' });
    const rows = [row(), later, row({ id: 'p2', agent: null }), row({ id: 'p3', workspace: 'x' }), row({ id: 'p4', agent: 'c' })];
    expect(handedUp(rows, 'w', known)).toEqual([
      { agent: 'a', row: false, at: '2026-12-17T10:00:01Z' },
      { agent: 'c', row: true, at: '2026-12-17T10:00:00Z' },
    ]);
  });
});
