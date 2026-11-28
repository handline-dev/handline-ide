import { describe, expect, it } from 'vitest';
import { followOf } from '#src/town/pan.ts';

describe('followOf', () => {
  it('puts the founder in the middle, never shows past the room, and centres a room that fits', () => {
    expect(followOf([300, 200], [600, 400], [200, 100], 1)).toEqual([-200, -150]);
    expect(followOf([10, 10], [600, 400], [200, 100], 1)).toEqual([0, 0]);
    expect(followOf([590, 390], [600, 400], [200, 100], 1)).toEqual([-400, -300]);
    expect(followOf([300, 200], [600, 400], [200, 100], 2)).toEqual([-500, -350]);
    expect(followOf([10, 10], [100, 50], [200, 100], 1)).toEqual([50, 25]);
    expect(followOf(null, [600, 400], [200, 100], 1)).toEqual([0, 0]);
  });
});
