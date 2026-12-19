import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { givePort } from '@handline/app-data/port';
import type { Facing, Founder, Walk } from '#src/town/founder.tsx';
import type { Stood, Whereabouts } from '#src/town/whereabouts.ts';
import { webPort } from '#src/port.ts';
import { squaresOf, type Spot } from '#src/town/walk.ts';

const T = 0.367;
const mid = (c: number, r: number): Spot => [(c + 0.5) * T, (r + 0.5) * T];
const floorOf = (w: number, solid: { x0: number; z0: number; x1: number; z1: number }[] = []) =>
  squaresOf({ w: w * T, d: 6 * T, solid, tile: T });
const ground: Walk = { floor: floorOf(6), entry: mid(3, 5), speed: 1.5, stride: 0.3, tile: T };
const KEY = 'web:town-whereabouts';

/** The app started again: every module afresh, only what the device kept left. */
async function restart() {
  vi.resetModules();
  (await import('@handline/app-data/port')).givePort(webPort);
  return { ...(await import('#src/town/whereabouts.ts')), ...(await import('#src/town/founder.tsx')) };
}
/** The founder in `where`, put on each ground given in turn. */
async function inTown(where = 'room') {
  const { useWalker, whereabouts } = await restart();
  const api = {} as { f: Founder };
  function Probe({ walk }: { walk: Walk }) {
    Object.assign(api, { f: useWalker(walk, where) });
    return null;
  }
  const root = createRoot(document.createElement('div'));
  const on = (walk: Walk) => act(() => root.render(<Probe walk={walk} />));
  return {
    on,
    me: () => api.f.get(),
    turn: (to: Facing) => api.f.turn(to),
    through: (to: Spot) => api.f.through([to], () => {}),
    whereabouts,
  };
}
const keep = (stood: Partial<Stood>, where = 'room') =>
  localStorage.setItem(
    KEY,
    JSON.stringify({ stood: { [where]: { entry: ground.entry, at: mid(1, 1), facing: 'left', seated: false, ...stood } } }),
  );

beforeEach(() => {
  localStorage.clear();
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'requestAnimationFrame', 'cancelAnimationFrame', 'performance'] });
});
afterEach(() => {
  vi.useRealTimers();
  givePort(webPort);
});

describe('what is kept of where the founder is', () => {
  it('is there after a restart, saved as the page goes', async () => {
    const { whereabouts } = await restart();
    const at: Stood = { entry: mid(3, 5), at: mid(1, 1), facing: 'left', seated: true };
    whereabouts.went('w1');
    whereabouts.stood('w1', at);
    whereabouts.looked({ level: 0.4, o: [3, 4], eye: 7 });
    dispatchEvent(new Event('beforeunload'));
    const again = await restart();
    expect(again.whereabouts.get()).toEqual({ house: 'w1', stood: { w1: at }, sight: { level: 0.4, o: [3, 4], eye: 7 } });
  });

  it('is saved once for the many changes of a second, and never by a window that changed nothing', async () => {
    const { whereabouts } = await restart();
    const savedAt = () => (JSON.parse(localStorage.getItem(KEY) ?? 'null') as Whereabouts | null)?.sight.o[0];
    for (let i = 0; i < 60; i++) whereabouts.looked({ level: 1, o: [i, 0], eye: null });
    expect(savedAt()).toBeUndefined();
    vi.advanceTimersByTime(1000);
    expect(savedAt()).toBe(59);
    // Another window saved since.
    localStorage.setItem(KEY, 'null');
    dispatchEvent(new Event('beforeunload'));
    expect(savedAt()).toBeUndefined();
  });

  it('leaves out what it cannot read and keeps the rest', async () => {
    localStorage.setItem(KEY, JSON.stringify({ house: 'w1', from: 3, stood: { a: { at: [1] }, b: null }, sight: { level: 'x' } }));
    expect((await restart()).whereabouts.get()).toEqual({ house: 'w1', stood: {}, sight: { level: 1, o: [0, 0], eye: null } });
    localStorage.setItem(KEY, '7');
    expect((await restart()).whereabouts.get()).toMatchObject({ house: null, stood: {} });
  });

  it('takes a workspace picked in the IDE out to the city, its building sought till Town has found it', async () => {
    const { whereabouts, seekInTown } = await restart();
    whereabouts.went('w1');
    seekInTown('w2');
    expect(whereabouts.get().house).toBeNull();
    expect(whereabouts.sought()).toBe('w2');
    whereabouts.found();
    expect(whereabouts.sought()).toBeNull();
  });
});

describe('the founder put back in a place', () => {
  it('stands where it stood, facing the same way', async () => {
    keep({});
    const t = await inTown();
    t.on(ground);
    expect(t.me()).toMatchObject({ at: mid(1, 1), facing: 'left', moving: false });
  });

  it('starts at the entry when that has moved, and out of the door it comes out of', async () => {
    keep({ entry: mid(0, 5) });
    const t = await inTown();
    t.on(ground);
    expect(t.me()?.at).toEqual(ground.entry);
    keep({});
    const out = await inTown();
    out.on({ ...ground, outOf: mid(5, 0) });
    expect(out.me()?.at).toEqual(mid(5, 0));
  });

  it('sits in its chair again while the chair is there, else stands on the nearest free square', async () => {
    const seat: Spot = [2 * T, 2.5 * T];
    const chair = floorOf(6, [{ x0: T, z0: 2 * T, x1: 3 * T, z1: 3 * T }]);
    keep({ at: seat, facing: 'up', seated: true });
    const t = await inTown();
    t.on({ ...ground, floor: chair, seat });
    expect(t.me()).toMatchObject({ at: seat, facing: 'up', seated: true });
    const gone = await inTown();
    gone.on({ ...ground, floor: chair });
    expect(gone.me()?.seated).toBe(false);
    expect(gone.me()?.at).not.toEqual(seat);
  });

  it('goes to its spot once the place has it: a city laid out before another cluster was read had not', async () => {
    keep({ at: mid(9, 1) });
    const t = await inTown();
    t.on(ground);
    expect(t.me()?.at).not.toEqual(mid(9, 1));
    t.on({ ...ground, floor: floorOf(12) });
    expect(t.me()?.at).toEqual(mid(9, 1));
  });

  it('once it has moved, stays where it is now, and that is what is kept', async () => {
    keep({ at: mid(9, 1) });
    const t = await inTown();
    t.on(ground);
    t.turn('right');
    const at = t.me()?.at;
    t.on({ ...ground, floor: floorOf(12) });
    expect(t.me()).toMatchObject({ at, facing: 'right' });
    expect(t.whereabouts.get().stood.room).toMatchObject({ at, facing: 'right' });
  });

  it('stays at its spot when the room is laid out again with its door elsewhere before it moves', async () => {
    keep({});
    const t = await inTown();
    t.on(ground);
    t.on({ ...ground, floor: floorOf(8), entry: mid(4, 5) });
    expect(t.me()?.at).toEqual(mid(1, 1));
    expect(t.whereabouts.get().stood.room).toMatchObject({ entry: mid(4, 5), at: mid(1, 1) });
  });

  it('on its way through a doorway, is kept where it stood before', async () => {
    keep({});
    const t = await inTown();
    t.on(ground);
    t.through(mid(1, 4));
    vi.advanceTimersByTime(200);
    expect(t.me()?.moving).toBe(true);
    expect(t.whereabouts.get().stood.room.at).toEqual(mid(1, 1));
  });
});
