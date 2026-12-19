import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useWalker, type Founder, type Walk } from '#src/town/founder.tsx';
import { pushesInto } from '#src/town/near.ts';
import { squaresOf, type Spot } from '#src/town/walk.ts';

// A room of squares with one desk chair across squares 1 and 2 of row 2; its sitter on their shared edge.
const T = 0.367;
const floor = squaresOf({ w: 6 * T, d: 6 * T, solid: [{ x0: T, z0: 2 * T, x1: 3 * T, z1: 3 * T }], tile: T });
const seat: Spot = [2 * T, 2 * T + 0.2];
const mid = (c: number, r: number): Spot => [(c + 0.5) * T, (r + 0.5) * T];
const ground: Walk = { floor, entry: mid(3, 2), speed: 1.5, stride: 0.3, tile: T };

let frames: FrameRequestCallback[] = [];
let now = 0;
const step = (n: number) => {
  for (let i = 0; i < n; i++) {
    now += 16;
    const run = frames;
    frames = [];
    run.forEach((f) => f(now));
  }
};
const key = (type: 'keydown' | 'keyup', code: string) => dispatchEvent(new KeyboardEvent(type, { code }));

const api = {} as { f: Founder };
function Probe({ walk, where = 'room', facing = 'up' }: { walk: Walk; where?: string; facing?: 'up' | 'down' }) {
  const f = useWalker(walk, where, (at, dir, me) => {
    if (pushesInto({ tile: T, at, dir, seat })) me.sit(seat, at, facing);
  });
  Object.assign(api, { f });
  return null;
}

beforeEach(() => {
  frames = [];
  vi.stubGlobal('requestAnimationFrame', (f: FrameRequestCallback) => frames.push(f));
  vi.stubGlobal('cancelAnimationFrame', () => undefined);
  vi.spyOn(performance, 'now').mockImplementation(() => now);
});
afterEach(() => {
  // The shared frame (frames.ts) asked for before the stub is cleared, so the next test's walk gets one.
  step(1);
  vi.unstubAllGlobals();
});

describe('the founder pushed into its chair by a key', () => {
  it('sits while the key is held, stays seated through a redraw of the same floor, and gets up on a new press', () => {
    const root = createRoot(document.createElement('div'));
    act(() => root.render(<Probe walk={ground} />));
    key('keydown', 'ArrowLeft');
    // The office is drawn again as the camera moves: a new ground of the same floor, here just as the founder reaches the seat.
    for (let i = 0; i < 100 && api.f.get()?.at.join() !== seat.join(); i++) step(1);
    act(() => root.render(<Probe walk={{ ...ground }} />));
    step(10);
    expect(api.f.get()).toMatchObject({ at: seat, seated: true });
    key('keyup', 'ArrowLeft');
    step(10);
    expect(api.f.get()?.seated).toBe(true);
    key('keydown', 'ArrowDown');
    step(60);
    key('keyup', 'ArrowDown');
    expect(api.f.get()?.seated).toBeFalsy();
    expect(api.f.get()?.at).not.toEqual(seat);
    act(() => root.unmount());
  });

  it('gets up the way the key says: in from the right and out to the left, in from the left and out behind it', () => {
    const root = createRoot(document.createElement('div'));
    act(() => root.render(<Probe walk={ground} where="sides" />));
    const press = (code: string) => {
      key('keydown', code);
      step(2);
      key('keyup', code);
      step(60);
    };
    press('ArrowLeft');
    expect(api.f.get()).toMatchObject({ at: seat, seated: true });
    press('ArrowLeft');
    expect(api.f.get()).toMatchObject({ at: mid(0, 2), facing: 'left' });
    press('ArrowRight');
    expect(api.f.get()).toMatchObject({ at: seat, seated: true });
    press('ArrowDown');
    expect([mid(1, 3), mid(2, 3)]).toContainEqual(api.f.get()?.at);
    act(() => root.unmount());
  });

  it('facing the camera across its desk, gets up behind it, and the side it came in by toward the desk', () => {
    const root = createRoot(document.createElement('div'));
    act(() => root.render(<Probe walk={ground} where="across" facing="down" />));
    const press = (code: string) => {
      key('keydown', code);
      step(2);
      key('keyup', code);
      step(60);
    };
    press('ArrowLeft');
    expect(api.f.get()).toMatchObject({ at: seat, seated: true, facing: 'down' });
    press('ArrowDown');
    expect(api.f.get()?.at).toEqual(mid(3, 2));
    press('ArrowLeft');
    press('ArrowUp');
    expect([mid(1, 1), mid(2, 1)]).toContainEqual(api.f.get()?.at);
    act(() => root.unmount());
  });

  it('gets up the side it came in by when the square the key points to is taken', () => {
    const taken = squaresOf({ w: 6 * T, d: 6 * T, solid: [{ x0: 0, z0: 2 * T, x1: 3 * T, z1: 3 * T }], tile: T });
    const root = createRoot(document.createElement('div'));
    act(() => root.render(<Probe walk={{ ...ground, floor: taken }} where="taken" />));
    key('keydown', 'ArrowLeft');
    step(2);
    key('keyup', 'ArrowLeft');
    step(60);
    expect(api.f.get()).toMatchObject({ at: seat, seated: true });
    key('keydown', 'ArrowLeft');
    step(2);
    key('keyup', 'ArrowLeft');
    step(60);
    expect(api.f.get()?.at).toEqual(mid(3, 2));
    act(() => root.unmount());
  });
});

describe('the founder walking into a wall', () => {
  it('stands while the key stays held, and walks on when a key leads away', () => {
    // Free walking (no squares) below a wall across the top row.
    const wall = [{ x0: 0, z0: 0, x1: 6 * T, z1: T }];
    const open: Walk = { floor: squaresOf({ w: 6 * T, d: 6 * T, solid: wall, tile: T }), entry: mid(3, 3), speed: 1.5, stride: 0.3 };
    const root = createRoot(document.createElement('div'));
    act(() => root.render(<Probe walk={open} />));
    key('keydown', 'ArrowUp');
    step(120);
    expect(api.f.get()).toMatchObject({ facing: 'up', moving: false });
    key('keydown', 'ArrowRight');
    step(2);
    expect(api.f.get()?.moving).toBe(true);
    key('keyup', 'ArrowUp');
    key('keyup', 'ArrowRight');
    step(2);
    act(() => root.unmount());
  });
});

describe('a rush', () => {
  it('races along the way, not a jump, and is there within 0.8 s however far, then does what comes after', () => {
    const wide: Walk = {
      floor: squaresOf({ w: 60 * T, d: 2 * T, solid: [], tile: T }),
      entry: mid(0, 0),
      speed: 1.5,
      stride: 0.3,
      tile: T,
    };
    const root = createRoot(document.createElement('div'));
    act(() => root.render(<Probe walk={wide} />));
    const then = vi.fn();
    const to = mid(59, 0);
    api.f.rush(to, then);
    step(2);
    const x = api.f.get()?.at[0] ?? 0;
    expect(x).toBeGreaterThan(mid(0, 0)[0] + 1.5 * 0.032);
    expect(x).toBeLessThan(to[0]);
    step(50);
    expect(api.f.get()?.at).toEqual(to);
    expect(then).toHaveBeenCalledOnce();
    act(() => root.unmount());
  });
});

describe('the founder in a doorway', () => {
  it('starts in a doorway off free floor, and walks through it all the way, neither a click nor the room laid out again cutting it short', () => {
    const wall = [{ x0: 0, z0: 0, x1: 6 * T, z1: T }];
    const doorway: Walk = { floor: squaresOf({ w: 6 * T, d: 6 * T, solid: wall, tile: T }), entry: mid(2, 0), speed: 1.5, stride: 0.3 };
    const root = createRoot(document.createElement('div'));
    act(() => root.render(<Probe walk={doorway} />));
    expect(api.f.get()?.at).toEqual(mid(2, 0));
    const then = vi.fn();
    api.f.through([mid(2, 2)], then);
    api.f.go(mid(5, 5));
    step(5);
    // The room laid out again on the way, with another floor.
    const moved = squaresOf({ w: 6 * T, d: 6 * T, solid: [...wall, { x0: 5 * T, z0: 5 * T, x1: 6 * T, z1: 6 * T }], tile: T });
    act(() => root.render(<Probe walk={{ ...doorway, floor: moved }} />));
    step(120);
    expect(api.f.get()).toMatchObject({ at: mid(2, 2), moving: false });
    expect(then).toHaveBeenCalledOnce();
    act(() => root.unmount());
  });

  it('walks through to the end of the doorway with a key held on a floor of squares, what comes after still follows, and the key walks it no further', () => {
    const wall = [{ x0: 0, z0: 0, x1: 6 * T, z1: T }];
    const doorway: Walk = {
      floor: squaresOf({ w: 6 * T, d: 6 * T, solid: wall, tile: T }),
      entry: mid(2, 0),
      speed: 1.5,
      stride: 0.3,
      tile: T,
    };
    const root = createRoot(document.createElement('div'));
    act(() => root.render(<Probe walk={doorway} />));
    const then = vi.fn();
    api.f.through([mid(2, 2)], then);
    key('keydown', 'ArrowRight');
    step(120);
    expect(api.f.get()).toMatchObject({ at: mid(2, 2), moving: false });
    key('keyup', 'ArrowRight');
    expect(then).toHaveBeenCalledOnce();
    // A click, or a new press, walks it again.
    api.f.go(mid(2, 4));
    step(120);
    expect(api.f.get()?.at).toEqual(mid(2, 4));
    key('keydown', 'ArrowRight');
    step(30);
    key('keyup', 'ArrowRight');
    expect(api.f.get()?.at[0]).toBeGreaterThan(mid(2, 4)[0]);
    act(() => root.unmount());
  });

  it('back in after going out through the doorway, starts at the door, not past the front wall where it went', () => {
    const root = createRoot(document.createElement('div'));
    act(() => root.render(<Probe walk={ground} />));
    api.f.go(mid(4, 4));
    step(120);
    act(() => root.unmount());
    const again = createRoot(document.createElement('div'));
    act(() => again.render(<Probe walk={ground} />));
    expect(api.f.get()?.at).toEqual(mid(4, 4));
    const then = vi.fn();
    api.f.through([mid(4, 5), [mid(4, 5)[0], 6 * T + T]], then);
    step(120);
    expect(then).toHaveBeenCalledOnce();
    act(() => again.unmount());
    const back = createRoot(document.createElement('div'));
    act(() => back.render(<Probe walk={ground} />));
    expect(api.f.get()?.at).toEqual(ground.entry);
    act(() => back.unmount());
  });

  it('hops facing us when clicked standing, and not while seated', () => {
    const root = createRoot(document.createElement('div'));
    act(() => root.render(<Probe walk={ground} />));
    api.f.turn('up');
    api.f.hop();
    expect(api.f.get()).toMatchObject({ facing: 'down', hop: expect.any(Number) });
    api.f.sit(seat, mid(3, 2), 'up');
    step(120);
    const seated = api.f.get();
    expect(seated?.seated).toBe(true);
    api.f.hop();
    expect(api.f.get()).toBe(seated);
    act(() => root.unmount());
  });
});
