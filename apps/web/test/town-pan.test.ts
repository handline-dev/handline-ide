import { describe, expect, it } from 'vitest';
import { followOf, leaned, roomFit } from '#src/town/pan.ts';
import type { Shape } from '#src/town/zoom.ts';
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

describe('roomFit', () => {
  it("fits the room's widest row and its height to most of the pane, the grounds left out, and names its middle", () => {
    // A room seen in perspective: 200 wide at its back (y 50), 400 at its front (y 350).
    const shape: Shape = { top: 50, bottom: 350, side: (y) => (y < 200 ? [200, 400] : [100, 500]) };
    const wide = roomFit(shape, [1000, 300]);
    expect(wide.scale).toBeCloseTo(0.9);
    expect(wide.mid).toEqual([300, 200]);
    expect(roomFit(shape, [400, 3000]).scale).toBeCloseTo(0.9);
  });
});

describe('followOf with the room', () => {
  // The room takes x 100..500 and y 50..350 of a 600 by 400 picture: the lawn round it never shows.
  const shape: Shape = { top: 50, bottom: 350, side: () => [100, 500] };
  const at = (spot: [number, number] | null, scale = 1, pane: [number, number] = [200, 100]) =>
    followOf({ spot, size: [600, 400], pane, scale, shape });

  it('keeps the founder in the middle away from the walls, and the room filling the pane at them', () => {
    expect(at([300, 200])).toEqual([-200, -150]);
    // At the door at the front, the room's front edge sits on the pane's bottom, not the lawn below it.
    expect(at([300, 340])).toEqual([-200, -250]);
    expect(at([120, 60])).toEqual([-100, -50]);
    expect(at([300, 200], 2)).toEqual([-500, -350]);
    expect(at([300, 340], 2)).toEqual([-500, -600]);
  });

  it('puts a room smaller than the pane in its middle, and the room in the middle before the founder is in it', () => {
    expect(at([300, 340], 1, [1000, 800])).toEqual([200, 200]);
    expect(at(null, 1, [1000, 800])).toEqual([200, 200]);
  });

  it('moves the sides with the lean', () => {
    const s = leaned(shape, [2, 0.01], 1.5);
    expect(s.side(100)).toEqual([104.5, 504.5]);
    expect(s.top).toBe(50);
  });
});

describe('zoomBy', () => {
  it('zooms by any amount between the ends, and starts at 100% from a stored value that is not a size', () => {
    expect(zoomBy(1, 1.5)).toBe(1.5);
    expect(zoomBy(2, 0.5)).toBe(1);
    expect(zoomBy(1.8, 2)).toBe(2);
    expect(zoomBy(0.4, 0.5)).toBe(0.3);
    expect(zoomBy(Number.NaN, 1)).toBe(1);
  });
});
