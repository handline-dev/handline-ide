import { describe, expect, it } from 'vitest';
import { coversToShow, fitAround, followedOf, followOf, leaned, litFrame, placementOf, roomFit } from '#src/town/pan.ts';
import { aimOf, xAt } from '#src/town/aim.ts';
import type { House, Person } from '#src/town/model.ts';
import { fittedRoom } from '#src/town/fit.ts';
import { viewOf } from '#src/town/view.ts';
import { highestOn, roomShape } from '#src/town/officeShape.ts';
import type { Shape } from '#src/town/zoom.ts';
import { leantOf, overview, pressed, zoomBy } from '#src/town/officeView.tsx';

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

describe('fitAround', () => {
  it('shows the whole room with the founder held in the middle: its farthest edge on each side in most of the half pane', () => {
    const shape: Shape = { top: 50, bottom: 350, side: (y) => (y < 200 ? [200, 400] : [100, 500]) };
    // In the room's middle the room is 400 wide and 300 high round it; at its front door, all 300 rows are above.
    expect(fitAround(shape, [300, 200], [800, 600])).toBeCloseTo(1.8);
    expect(fitAround(shape, [300, 350], [800, 600])).toBeCloseTo(0.9);
  });
});

describe('litFrame', () => {
  // A room 200 wide at its back (y 50), 400 at its front (y 350): every row is inside the walls only between x 200 and 400.
  const shape: Shape = { top: 50, bottom: 350, side: (y) => (y < 200 ? [200, 400] : [100, 500]) };
  const frame = (lit: { x: number; y: number; w: number; h: number }, fit = 1) => litFrame({ shape, lit, pane: [300, 300], fit, pad: 10 });
  const edges = ({ scale, mid }: { scale: number; mid: readonly [number, number] }) => {
    const half = 150 / scale;
    return { left: mid[0] - half, right: mid[0] + half, top: mid[1] - half, bottom: mid[1] + half };
  };

  it('comes 1.7 times closer, the view inside the walls where it fits there', () => {
    const corner = frame({ x: 240, y: 90, w: 20, h: 20 });
    expect(corner.scale).toBeCloseTo(1.7);
    // Its view, 176 wide, stops at the back wall and the inner wall rather than show the lawn past them.
    expect(edges(corner).left).toBeCloseTo(200);
    expect(edges(corner).top).toBeCloseTo(50);
  });

  it('comes less close for a lit box too big for that, and keeps the whole lit box clear of the edge', () => {
    const tall = frame({ x: 290, y: 60, w: 20, h: 280 }, 0.5);
    expect(tall.scale).toBeCloseTo((300 - 48) / 300);
    // Near the bottom-left corner, outside the inner walls: the lit box wins.
    const low = edges(frame({ x: 110, y: 320, w: 20, h: 20 }));
    expect(low.left).toBeLessThan(110 - 10);
    expect(low.bottom).toBeGreaterThan(340 + 10);
  });
});

describe('followOf with the room', () => {
  // The room takes x 100..500 and y 50..350 of a 600 by 400 picture.
  const shape: Shape = { top: 50, bottom: 350, side: () => [100, 500] };
  const at = (spot: [number, number] | null, scale = 1, pane: [number, number] = [200, 100]) =>
    followOf({ spot, size: [600, 400], pane, scale, shape });

  it('keeps the founder in the middle, at the walls too', () => {
    expect(at([300, 200])).toEqual([-200, -150]);
    expect(at([300, 340])).toEqual([-200, -290]);
    expect(at([120, 60])).toEqual([-20, -10]);
    expect(at([300, 340], 2)).toEqual([-500, -630]);
    expect(at([300, 340], 1, [1000, 800])).toEqual([200, 60]);
  });

  it('puts the room in the middle of a bigger pane before the founder is in it', () => {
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

describe('overview', () => {
  const steps = (z: number) => Math.max(1, Math.round(z * 2)) / 2;
  it('goes all the way out, and from what is shown as that back to the default', () => {
    expect(overview(1, steps)).toBe(0.3);
    expect(overview(2, steps)).toBe(0.3);
    expect(overview(0.3, steps)).toBe(1);
    expect(overview(0.6, steps)).toBe(1);
  });
});

describe('pressed', () => {
  const steps = (z: number) => Math.round(z * 4) / 4;
  it('goes on till what is shown changes, and stops at the end', () => {
    expect(steps(pressed(1, 1, steps))).toBe(1.25);
    expect(steps(pressed(1, -1, steps))).toBe(0.75);
    expect(pressed(2, 1, steps)).toBe(2);
    expect(pressed(0.3, -1, steps)).toBe(0.3);
  });
});

describe('leantOf: the canvas over a walked room covers the pane', () => {
  it('lands each canvas pixel on the same pixel of the pane, at the screen own pixels', () => {
    const lean = { skew: 0.01, shift: 3 };
    const at: [number, number] = [-200, -150];
    const { origin, ratio, canvas, style } = leantOf({ at, eye: 0, lean, pane: [800, 600] }, 3000, 2000);
    expect(origin).toEqual([200, 150]);
    expect(canvas).toEqual([800 * ratio, 600 * ratio]);
    const [a, b, c, d, e, f] = /matrix\((.*)\)/.exec(style.transform)![1].split(',').map(Number);
    // The canvas's own transform, then where it sits in the room's box, then the box's placing and lean.
    const onPane = ([u, v]: [number, number]) => {
      const [bx, by] = [origin[0] + a * u + c * v + e, origin[1] + b * u + d * v + f];
      return [at[0] + bx + lean.skew * by + lean.shift, at[1] + by];
    };
    for (const p of [
      [0, 0],
      [800, 0],
      [0, 600],
      [800, 600],
    ] as [number, number][]) {
      const [x, y] = onPane(p);
      expect(x).toBeCloseTo(p[0]);
      expect(y).toBeCloseTo(p[1]);
    }
  });
});

describe('followedOf: one camera for where the room sits and the angle', () => {
  const person = (key: string): Person => ({ key, name: key, activity: 'working', doing: null, queue: 0, cached: false });
  /** A team's office of `n`, drawn from its middle, as the page shows it. */
  const office = (n: number) => {
    const people = Array.from({ length: n }, (_, i) => person(`p${i}`));
    const house: House = { key: 'w', name: 'w', lead: people[0], people, working: 0, turn: 0 };
    const room = { ...fittedRoom({ house, dark: new Set(), density: 'roomy' }), eyes: [0, 0] as [number, number] };
    room.eyes = [0, room.w];
    const view = viewOf({ ...room, eye: room.w / 2 });
    const lean = { eye: room.w / 2, w: room.w, side: view.side, middle: view.middle };
    const shape = roomShape(view.toPixel, room, highestOn(view.toPixel, room));
    const at = (x: number, pane: [number, number], z = room.d / 2) =>
      followedOf({ x, spot: view.toPixel(x, 0, z), size: [view.w, view.h], pane, scale: 1, lean, shape });
    return { room, view, at, placed: { w: view.w, h: view.h, toPixel: view.toPixel, lean, shape } };
  };

  it('places the room as followedOf does, what was placed leaning as far as the camera moved on, and holds a still room upright', () => {
    const { room, view, at, placed } = office(4);
    const [x, z, pane, scale] = [0.5, room.d / 2, [900, 700] as [number, number], 1.5];
    const got = placementOf({ me: [x, z], room: placed, pane, scale });
    const want = followedOf({
      x,
      spot: view.toPixel(x, 0, z),
      size: [view.w, view.h],
      pane,
      scale,
      lean: placed.lean,
      shape: placed.shape,
    });
    expect(got.at).toEqual(want.o);
    const d = want.eye - room.w / 2;
    expect(d).not.toBe(0);
    expect(got.lean).toEqual({ skew: d * view.side[1], shift: d * view.side[0] * scale });
    expect(at(x, pane, z).eye).toBe(got.eye);
    const still = placementOf({ me: [x, z], room: placed, pane, scale, still: { focus: [10, 20] } });
    expect(still).toEqual({
      at: followOf({ spot: [10, 20], size: [view.w, view.h], pane, scale }),
      eye: room.w / 2,
      lean: { skew: 0, shift: 0 },
    });
  });

  it('holds the founder at the door in the pane middle, the lawn showing below the room', () => {
    const { room, placed } = office(35);
    const pane: [number, number] = [900, 700];
    const door: [number, number] = [room.w / 2, room.d];
    const at = placementOf({ me: door, room: placed, pane, scale: 1 }).at;
    expect(at[1] + placed.toPixel(door[0], 0, door[1])[1]).toBeCloseTo(pane[1] / 2, 0);
    expect(at[1] + placed.shape.bottom).toBeLessThan(pane[1] - 1);
  });

  it('keeps the founder in the middle wherever it walks, the camera standing across from it', () => {
    for (const [n, pane] of [
      [4, [4000, 3000]],
      [35, [900, 700]],
    ] as const) {
      const { room, view, at } = office(n);
      for (const [x, z] of [0.3, room.w / 2, room.w - 0.3].flatMap((x) => [0.3, room.d / 2, room.d - 0.3].map((z) => [x, z]))) {
        const got = at(x, [...pane], z);
        const spot = view.toPixel(x, 0, z);
        const seen = spot[0] + (got.eye - room.w / 2) * (view.side[0] + view.side[1] * spot[1]);
        expect(got.o[0] + seen).toBeCloseTo(pane[0] / 2, -0.5);
        expect(got.o[1] + spot[1]).toBeCloseTo(pane[1] / 2, -0.5);
        expect(xAt({ middle: view.middle, o: got.o[0], px: pane[0] / 2, scale: 1 })).toBeCloseTo(got.eye, 1);
      }
    }
  });
});

describe('aimOf', () => {
  it('finds the camera that stands across from the pane middle where the picture sits, held to its span', () => {
    // The picture sits so a point at 10 + 0.1 eye metres is in the middle: the camera there is at 10 / 0.9.
    const middle: [number, number] = [0, 100];
    const place = (eye: number): [number, number] => [500 - (10 + 0.1 * eye) * 100, 0];
    const { eye } = aimOf({ place, middle, pane: 1000, scale: 1, span: [0, 20], from: 0 });
    expect(eye).toBeCloseTo(10 / 0.9, 3);
    expect(aimOf({ place, middle, pane: 1000, scale: 1, span: [0, 5], from: 0 }).eye).toBe(5);
  });

  it('stays in its span starting next to its end, and keeps the nearer camera when the picture does not move with it', () => {
    const middle: [number, number] = [0, 100];
    const place = (eye: number): [number, number] => [500 - (10 + 0.1 * eye) * 100, 0];
    expect(aimOf({ place, middle, pane: 1000, scale: 1, span: [0, 5], from: 4.5 }).eye).toBe(5);
    const still = (): [number, number] => [500 - 3 * 100, 0];
    expect(aimOf({ place: still, middle, pane: 1000, scale: 1, span: [0, 20], from: 0 }).eye).toBe(3);
    expect(aimOf({ place: still, middle, pane: 1000, scale: 1, span: [0, 0], from: 0 }).eye).toBe(0);
  });
});

describe('coversToShow', () => {
  it('leaves the view still while the middle is clear of both windows', () => {
    expect(coversToShow([0, 600], 1920)).toEqual([0, 0]);
    expect(coversToShow([600, 600], 1920)).toEqual([0, 0]);
  });
  it('gives the covers a window takes past the middle', () => {
    expect(coversToShow([0, 600], 1280)).toEqual([0, 600]);
  });
});
