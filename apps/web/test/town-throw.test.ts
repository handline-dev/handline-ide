import { describe, expect, it } from 'vitest';
import { speedOf } from '#src/layout/paneGrip.tsx';
import { aimOf } from '#src/town/windowGrip.tsx';
import type { Side, Windows } from '#src/town/windows.ts';

const town = new DOMRect(0, 0, 1000, 600);
const halfOf = (x: number): Side => (x < 500 ? 'left' : 'right');
const w = { right: { root: {} } } as unknown as Windows;

describe('a window thrown by its grip', () => {
  it('is let go at the speed of its last moves, none when it stood still before it was let go', () => {
    const trail = [
      { x: 0, y: 0, t: 0 },
      { x: 100, y: 10, t: 50 },
      { x: 200, y: 20, t: 100 },
    ];
    expect(speedOf(trail, 120)).toEqual({ x: 2, y: 0.2 });
    expect(speedOf(trail, 160)).toEqual({ x: 0, y: 0 });
    expect(speedOf([], 0)).toEqual({ x: 0, y: 0 });
  });

  it('hides at its own side thrown out past it, wherever let go; thrown across to the other side, or slower, or mostly up and down, as let go there', () => {
    const at = { x: 500, y: 300 };
    const aim = (speed: { x: number; y: number }) => aimOf({ w, side: 'right', at, drop: null, town, halfOf, speed });
    expect(aim({ x: -2, y: 0.2 })).toBeNull();
    expect(aim({ x: 2, y: 0 })).toEqual({ hide: 'right' });
    expect(aim({ x: 1, y: 0 })).toBeNull();
    expect(aim({ x: 2, y: 2 })).toBeNull();
  });

  it('fills the room thrown up, wherever let go; slower, mostly sideways or down, as let go there', () => {
    const at = { x: 500, y: 300 };
    const aim = (speed: { x: number; y: number }) => aimOf({ w, side: 'right', at, drop: null, town, halfOf, speed });
    expect(aim({ x: 0.2, y: -2 })).toEqual({ fill: true });
    expect(aim({ x: 0, y: -0.5 })).toBeNull();
    expect(aim({ x: 0, y: 2 })).toBeNull();
    // A flick up drifts sideways: still up while it goes more up than across, not once it goes more across.
    expect(aim({ x: 1.5, y: -2 })).toEqual({ fill: true });
    expect(aim({ x: -0.9, y: -1 })).toEqual({ fill: true });
    expect(aim({ x: 3, y: -1 })).toEqual({ hide: 'right' });
    expect(aim({ x: 1.6, y: -1.2 })).toBeNull();
    const onPane = { pane: 'p', zone: 'center', bar: false } as const;
    expect(aimOf({ w, side: 'right', at, drop: onPane, town, halfOf, speed: { x: 0, y: -2 } })).toBeNull();
  });

  it("fills the room let go at the town's top, above the tab bars and clear of the sides' hide zones", () => {
    const aim = (x: number, y: number) => aimOf({ w, side: 'right', at: { x, y }, drop: null, town, halfOf });
    expect(aim(500, 2)).toEqual({ fill: true });
    expect(aim(500, -20)).toEqual({ fill: true });
    expect(aim(500, 30)).toBeNull();
    expect(aim(20, 2)).toEqual({ hide: 'left' });
    expect(aim(980, 2)).toEqual({ hide: 'right' });
  });

  it('swaps no window that fills the room: let go on the other half, it is back at its width', () => {
    const both = { left: { root: {} }, right: { root: {} }, fill: 'right', folded: 'left' } as unknown as Windows;
    const drop = { place: 'town', half: 'left' } as const;
    expect(aimOf({ w: both, side: 'right', at: { x: 200, y: 300 }, drop, town, halfOf })).toBeNull();
    expect(aimOf({ w: { ...both, fill: null }, side: 'right', at: { x: 200, y: 300 }, drop, town, halfOf })).toEqual({ swap: true });
  });
});
