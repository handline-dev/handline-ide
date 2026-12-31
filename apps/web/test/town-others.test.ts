import type { Person as BoardPerson } from '@handline/client';
import { describe, expect, it } from 'vitest';
import { cityOf, HQ } from '#src/town/city.ts';
import { onSquares } from '#src/town/ground.ts';
import type { House, Person } from '#src/town/model.ts';
import { officeOf } from '#src/town/officeWork.ts';
import { othersByHq, othersIn, spotsByHq, standingByHq } from '#src/town/others.ts';
import { planOf } from '#src/town/plan.ts';
import { SQUARE } from '#src/town/room.ts';
import { footprints } from '#src/town/scene3d.ts';
import { cityRoom, U } from '#src/town/street.ts';
import { withOthers } from '#src/town/visitors.ts';

const person = (key: string, more: Partial<BoardPerson> = {}): BoardPerson => ({
  key,
  display_name: key.toUpperCase(),
  handle: key,
  role: 'member',
  removed: false,
  invited_until: null,
  invited_at: null,
  here: true,
  office: null,
  ...more,
});
const people = [
  person('me', { office: 'search' }),
  person('mina', { office: 'search' }),
  person('sora', { office: 'phone' }),
  person('noor', { office: 'elsewhere' }),
  person('idle'),
  person('away', { here: false, office: null }),
  person('gone', { removed: true, office: 'search' }),
];
const team = (key: string): House => {
  const lead: Person = { key: `${key}1`, name: 'lead', activity: 'working', doing: null, queue: 0, cached: false };
  return { key, name: key, lead, people: [lead], working: 1, turn: 0 };
};

describe('the other people of the board', () => {
  it('stand in the office they have open, while here, and never the viewer', () => {
    expect(othersIn(people, 'me', 'search').map((p) => [p.key, p.name, p.other])).toEqual([['mina', 'MINA', true]]);
    expect(othersIn(people, 'me', 'site')).toEqual([]);
  });

  it('stand by the HQ on the phone, or with none of the offices open, only the first with the phone', () => {
    expect(othersByHq(people, 'me', ['search', 'site']).map((o) => [o.person.key, o.phone])).toEqual([
      ['sora', true],
      ['noor', false],
      ['idle', false],
    ]);
  });

  it('stand each on a square of its own inside the door, and open no chat', () => {
    const others = othersIn([...people, person('ada', { office: 'search' })], 'me', 'search');
    const plan = withOthers(planOf({ house: team('search') }), others);
    const { places } = onSquares(plan, footprints(plan.blocks), SQUARE).room;
    const spots = places.filter((p) => p.person.other).map((p) => `${p.x} ${p.z}`);
    expect(new Set(spots).size).toBe(2);
    const work = officeOf({ house: { ...team('search'), others }, dark: '', density: 'wide', layout: 0, arranged: null });
    const { cast } = work.shot(work.plan.start);
    expect(cast.others.map((o) => o.person.key)).toEqual(['mina', 'ada']);
    expect(cast.spots.some((s) => s.person.other)).toBe(false);
  });

  it('stand apart on the pavement of the HQ, two on each side of its door, the first telling those with no room', () => {
    const city = cityOf([team('search')]);
    const { doors } = cityRoom(city);
    const hq = doors.find((d) => d.key === HQ)!;
    const spots = spotsByHq(doors);
    expect(spots).toHaveLength(4);
    const lot = city.lots.find((l) => l.key === HQ)!;
    for (const [x, z] of spots) {
      expect(x > lot.x * U && x < (lot.x + lot.w) * U && (x < hq.x0 || x > hq.x1)).toBe(true);
      expect(z).toBeGreaterThan(hq.front);
    }
    expect(spots.filter(([x]) => x < hq.x0)).toHaveLength(2);
    const by = othersByHq(
      Array.from({ length: 6 }, (_, i) => person(`p${i}`)),
      'me',
      [],
    );
    expect(standingByHq(by, spots).map((o) => o.name)).toEqual(['P0 +2 more', 'P1', 'P2', 'P3']);
  });
});
