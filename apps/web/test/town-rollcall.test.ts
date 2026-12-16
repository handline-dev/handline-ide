import { describe, expect, it } from 'vitest';
import type { Activity } from '@handline/app-core/shared';
import type { House, Person } from '#src/town/model.ts';
import { countsOf, groupWords, rollCallOf, teamLine } from '#src/town/rollcall.ts';

const person = (key: string, activity: Activity): Person => ({ key, name: key, activity, doing: null, queue: 0, cached: false });
const house = (key: string, ...people: Person[]): House => ({ key, name: key, lead: null, people, working: 0, turn: 0 });

describe('the town roll call', () => {
  it('groups everyone by what they are doing, house by house, and leaves out the resting and the asleep', () => {
    const shop = house('shop', person('web', 'working'), person('copy', 'you'), person('design', 'resting'));
    const data = house('data', person('etl', 'error'), person('ml', 'waking'), person('ops', 'held'), person('old', 'asleep'));
    const call = rollCallOf([shop, data]);
    expect(call.working.map((c) => `${c.house.key}/${c.person.key}`)).toEqual(['shop/web', 'data/ml']);
    expect(call.you.map((c) => c.person.key)).toEqual(['copy']);
    expect(call.error.map((c) => c.person.key)).toEqual(['etl']);
    expect(call.held.map((c) => c.person.key)).toEqual(['ops']);
  });
  it("counts one team's groups in order, leaving out a group with nobody; its turn is the founder's there, not who waits", () => {
    const shop = {
      ...house('shop', person('a', 'you'), person('b', 'working'), person('c', 'waking'), person('d', 'held'), person('e', 'asleep')),
      turn: 4,
    };
    expect(countsOf(shop)).toEqual([
      ['working', 2],
      ['you', 4],
      ['held', 1],
    ]);
    const quiet = house('quiet', person('f', 'resting'), person('g', 'you'));
    expect(countsOf(quiet)).toEqual([]);
  });
  it("says a team's counts in words, or that nobody is at work", () => {
    const shop = { ...house('shop', person('a', 'working'), person('b', 'you'), person('c', 'error')), turn: 1 };
    expect(teamLine(shop)).toBe('1 working · 1 your turn · 1 stopped');
    const asleep = house('quiet', person('f', 'asleep'));
    expect(teamLine(asleep)).toBe('Nobody at work');
  });
  it('says a count in words', () => {
    expect(groupWords('working', 0)).toBe('0 working');
    expect(groupWords('you', 2)).toBe('2 your turn');
    expect(groupWords('error', 1)).toBe('1 stopped');
    expect(groupWords('held', 3)).toBe('3 paused');
  });
});
