import { describe, expect, it } from 'vitest';
import { followOf } from '#src/town/pan.ts';
import { zoomBy } from '#src/town/officeView.tsx';

describe('followOf', () => {
  it('always puts the founder in the middle, at a room edge too, and the room in the middle before the founder is in it', () => {
    expect(followOf({ spot: [300, 200], size: [600, 400], pane: [200, 100], scale: 1 })).toEqual([-200, -150]);
    expect(followOf({ spot: [10, 10], size: [600, 400], pane: [200, 100], scale: 1 })).toEqual([90, 40]);
    expect(followOf({ spot: [590, 390], size: [600, 400], pane: [200, 100], scale: 1 })).toEqual([-490, -340]);
    expect(followOf({ spot: [300, 200], size: [600, 400], pane: [200, 100], scale: 2 })).toEqual([-500, -350]);
    expect(followOf({ spot: [10, 10], size: [100, 50], pane: [200, 100], scale: 1 })).toEqual([90, 40]);
    expect(followOf({ spot: null, size: [600, 400], pane: [200, 100], scale: 1 })).toEqual([-200, -150]);
  });
});

describe('zoomBy', () => {
  it('zooms by any amount between the ends, and starts at 100% from a stored value that is not a size', () => {
    expect(zoomBy(1, 1.5)).toBe(1.5);
    expect(zoomBy(2, 0.5)).toBe(1);
    expect(zoomBy(2.8, 2)).toBe(3);
    expect(zoomBy(0.6, 0.5)).toBe(0.5);
    expect(zoomBy(Number.NaN, 1)).toBe(1);
  });
});
