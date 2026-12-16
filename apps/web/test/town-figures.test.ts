import { LOOKS } from '@handline/client';
import { describe, expect, it } from 'vitest';
import { stageLooks } from '#src/town/crowd.ts';
import { BOTTOMS, KINDS, PEOPLE, SKINS, TOPS, lookOf, looksOf } from '@handline/app-core/look';
import type { Person } from '#src/town/model.ts';

describe('what an agent is drawn as', () => {
  it("is its daemon's look, whoever else is there, and nothing for an unknown key, so it falls back to its letter", () => {
    const look = { head: 'hood', top: 'red', bottom: 'tan' };
    const looks = looksOf([
      { key: 'a', look },
      { key: 'b', look },
    ]);
    expect([looks.get('a'), looks.get('b'), looks.get('human')]).toEqual([look, look, undefined]);
  });

  it('is a whole person by its key while it has none, or one of a head not known here', () => {
    const none = lookOf({ key: 'a1' });
    expect(PEOPLE).toContain(none);
    expect(lookOf({ key: 'a1', look: { head: 'nobody', top: 'red', bottom: 'tan' } })).toBe(none);
  });

  it('draws a temp as its agent: the card and the figure read one look', () => {
    const person = (key: string, look: number): Person => ({
      key,
      name: key,
      look: PEOPLE[look],
      activity: 'resting',
      doing: null,
      queue: 0,
      cached: false,
    });
    const looks = stageLooks({ people: [person('a1', 3), person('a1-2', 5)], looks: new Map([['a1-2', 'a1']]) });
    expect([looks.get('a1'), looks.get('a1-2')]).toEqual([PEOPLE[3], PEOPLE[3]]);
  });

  it("has a picture for every look the daemon gives: the same people in the same clothes, in the contract's order", () => {
    expect(PEOPLE.map(({ head, top, bottom }) => ({ head, top, bottom }))).toEqual(LOOKS.people);
    expect(LOOKS.people.every((p) => p.top in TOPS && p.bottom in BOTTOMS)).toBe(true);
    expect(new Set(Object.keys(TOPS))).toEqual(new Set([...LOOKS.people.map((p) => p.top), ...LOOKS.tops]));
    expect([KINDS, Object.keys(SKINS)]).toEqual([LOOKS.kinds, LOOKS.skins]);
  });
});
