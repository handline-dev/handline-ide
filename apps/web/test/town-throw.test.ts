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

  it('hides at the side it is thrown to, wherever let go; slower or mostly up and down, as let go there', () => {
    const at = { x: 500, y: 300 };
    const aim = (speed: { x: number; y: number }) => aimOf({ w, side: 'right', at, drop: null, town, halfOf, speed });
    expect(aim({ x: -2, y: 0.2 })).toEqual({ hide: 'left' });
    expect(aim({ x: 2, y: 0 })).toEqual({ hide: 'right' });
    expect(aim({ x: 1, y: 0 })).toBeNull();
    expect(aim({ x: 2, y: 2 })).toBeNull();
  });
});
